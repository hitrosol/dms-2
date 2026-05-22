package modulekit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Migration struct {
	Version  int
	Name     string
	SQL      []byte
	Checksum string
}

var migrationFilenameRE = regexp.MustCompile(`^(\d+)_([a-zA-Z0-9_]+)\.(up|down)\.sql$`)

func parseMigrationFilename(name string) (int, string, bool, error) {
	m := migrationFilenameRE.FindStringSubmatch(name)
	if m == nil {
		return 0, "", false, fmt.Errorf("invalid migration filename: %s", name)
	}
	v, _ := strconv.Atoi(m[1])
	return v, m[2], m[3] == "up", nil
}

func checksum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// listPendingMigrations reads `migrations/*.up.sql` from fsys, ignoring
// versions <= currentVersion, returning sorted by version ascending.
func listPendingMigrations(fsys fs.FS, currentVersion int) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read migrations dir: %w", err)
	}
	var out []Migration
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		v, name, isUp, err := parseMigrationFilename(e.Name())
		if err != nil || !isUp {
			continue
		}
		if v <= currentVersion {
			continue
		}
		data, err := fs.ReadFile(fsys, "migrations/"+e.Name())
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		out = append(out, Migration{
			Version:  v,
			Name:     name,
			SQL:      data,
			Checksum: checksum(data),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// EnsureMigrationsTable creates the meta tables if they do not exist.
// Called once at the very start of boot (before any module migration).
func EnsureMigrationsTable(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS core_module_migrations (
			module_name VARCHAR(50) NOT NULL,
			version INT NOT NULL,
			name VARCHAR(255) NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			checksum VARCHAR(64) NOT NULL,
			PRIMARY KEY (module_name, version)
		);
		CREATE TABLE IF NOT EXISTS core_modules (
			name VARCHAR(50) PRIMARY KEY,
			state VARCHAR(20) NOT NULL,
			installed_version VARCHAR(20) NOT NULL,
			available_version VARCHAR(20) NOT NULL,
			installed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			upgraded_at TIMESTAMPTZ,
			CHECK (state IN ('installed','to_upgrade','disabled'))
		);
	`)
	return err
}

// RunMigrations applies pending up-migrations for the given module.
// It also verifies that previously-applied migrations have not been
// modified (checksum mismatch == abort).
func RunMigrations(ctx context.Context, pool *pgxpool.Pool, m Module) error {
	// Look up current version
	var maxV *int
	err := pool.QueryRow(ctx,
		`SELECT MAX(version) FROM core_module_migrations WHERE module_name=$1`,
		m.Name(),
	).Scan(&maxV)
	if err != nil {
		return fmt.Errorf("query current version: %w", err)
	}
	current := 0
	if maxV != nil {
		current = *maxV
	}

	// Verify checksums of applied migrations
	if err := verifyAppliedChecksums(ctx, pool, m); err != nil {
		return err
	}

	pending, err := listPendingMigrations(m.Migrations(), current)
	if err != nil {
		return err
	}

	for _, p := range pending {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(p.SQL)); err != nil {
				return fmt.Errorf("apply %s/%d_%s: %w", m.Name(), p.Version, p.Name, err)
			}
			_, err := tx.Exec(ctx,
				`INSERT INTO core_module_migrations (module_name, version, name, checksum) VALUES ($1,$2,$3,$4)`,
				m.Name(), p.Version, p.Name, p.Checksum,
			)
			return err
		})
		if err != nil {
			return err
		}
	}

	// Upsert core_modules row
	_, err = pool.Exec(ctx, `
		INSERT INTO core_modules (name, state, installed_version, available_version)
		VALUES ($1,'installed',$2,$2)
		ON CONFLICT (name) DO UPDATE
		SET installed_version = EXCLUDED.installed_version,
		    available_version = EXCLUDED.available_version,
		    state = 'installed',
		    upgraded_at = CASE WHEN core_modules.installed_version <> EXCLUDED.installed_version
		                       THEN NOW() ELSE core_modules.upgraded_at END
	`, m.Name(), m.Version())
	return err
}

func verifyAppliedChecksums(ctx context.Context, pool *pgxpool.Pool, m Module) error {
	rows, err := pool.Query(ctx,
		`SELECT version, checksum FROM core_module_migrations WHERE module_name=$1`,
		m.Name(),
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	applied := map[int]string{}
	for rows.Next() {
		var v int
		var cs string
		if err := rows.Scan(&v, &cs); err != nil {
			return err
		}
		applied[v] = cs
	}
	if err := rows.Err(); err != nil {
		return err
	}

	entries, err := fs.ReadDir(m.Migrations(), "migrations")
	if err != nil {
		// no migrations directory — nothing to verify
		return nil
	}
	for _, e := range entries {
		v, _, isUp, err := parseMigrationFilename(e.Name())
		if err != nil || !isUp {
			continue
		}
		recorded, ok := applied[v]
		if !ok {
			continue
		}
		data, _ := fs.ReadFile(m.Migrations(), "migrations/"+e.Name())
		if checksum(data) != recorded {
			return fmt.Errorf("modulekit: migration checksum mismatch for %s/%d (file modified after apply)", m.Name(), v)
		}
	}
	return nil
}

// RunMigrationsDown applies all down-migrations for the given registry's modules
// in reverse order (last module first, then migrations in reverse version order).
// Used primarily in testing to verify idempotency of up → down → up migrations.
func RunMigrationsDown(ctx context.Context, pool *pgxpool.Pool, reg *Registry) error {
	mods := reg.All()
	for i := len(mods) - 1; i >= 0; i-- {
		mod := mods[i]
		entries, err := fs.ReadDir(mod.Migrations(), "migrations")
		if err != nil {
			continue // no migrations directory
		}
		var names []string
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".down.sql") {
				names = append(names, e.Name())
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(names)))
		for _, name := range names {
			content, err := fs.ReadFile(mod.Migrations(), "migrations/"+name)
			if err != nil {
				return err
			}
			if _, err := pool.Exec(ctx, string(content)); err != nil {
				return fmt.Errorf("down %s/%s: %w", mod.Name(), name, err)
			}
		}
	}
	return nil
}
