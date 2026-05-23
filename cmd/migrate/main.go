// Package main runs module migrations without starting the HTTP server.
// Useful for CI/CD pipelines that want to run migrations as a separate step.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"dms-2/internal/platform/config"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/log"
	"dms-2/internal/platform/modulekit"

	_ "dms-2/internal/modules/core"
	_ "dms-2/internal/modules/sp3"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: migrate <up|status>")
		os.Exit(2)
	}
	cmd := os.Args[1]

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	logger := log.New(cfg.Env)
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	switch cmd {
	case "up":
		// Migration 0004 reads app.collab_password via current_setting() to create
		// the sp3_collab_writer Postgres role. We inject it cluster-wide on this
		// database via ALTER DATABASE SET, which persists across pool connections.
		// Skipped silently if the env var isn't set — earlier migrations (0001-0003)
		// don't reference this setting, so they apply regardless.
		if pw := os.Getenv("COLLAB_PG_PASSWORD"); pw != "" {
			// ALTER DATABASE doesn't accept query parameters — must inline. Sanitize
			// by rejecting any single-quote character to prevent SQL injection.
			if strings.ContainsAny(pw, "'\"\\") {
				logger.Error("COLLAB_PG_PASSWORD must not contain quotes or backslashes")
				os.Exit(1)
			}
			dbName := extractDBName(cfg.DatabaseURL)
			if dbName == "" {
				logger.Error("could not parse db name from DATABASE_URL for ALTER DATABASE SET")
				os.Exit(1)
			}
			stmt := fmt.Sprintf(`ALTER DATABASE %q SET app.collab_password TO '%s'`, dbName, pw)
			if _, err := pool.Exec(ctx, stmt); err != nil {
				logger.Error("set app.collab_password", "err", err)
				os.Exit(1)
			}
		}

		if err := modulekit.EnsureMigrationsTable(ctx, pool); err != nil {
			logger.Error("ensure migrations table", "err", err)
			os.Exit(1)
		}
		ordered, err := modulekit.Default.Resolve()
		if err != nil {
			logger.Error("resolve", "err", err)
			os.Exit(1)
		}
		for _, m := range ordered {
			logger.Info("migrate", "module", m.Name(), "version", m.Version())
			if err := modulekit.RunMigrations(ctx, pool, m); err != nil {
				logger.Error("migrate failed", "module", m.Name(), "err", err)
				os.Exit(1)
			}
		}
		logger.Info("all migrations applied")

	case "status":
		rows, err := pool.Query(ctx, `SELECT module_name, MAX(version) FROM core_module_migration GROUP BY module_name`)
		if err != nil {
			logger.Error("query", "err", err)
			os.Exit(1)
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			var version int
			_ = rows.Scan(&name, &version)
			fmt.Printf("%-20s applied version: %d\n", name, version)
		}

	default:
		fmt.Fprintln(os.Stderr, "unknown command:", cmd)
		os.Exit(2)
	}
}

// extractDBName parses the DB name from a postgres:// connection URL.
// Returns "" if it cannot determine the name. Conservative — only handles
// the standard postgres://user:pass@host:port/dbname?... form.
func extractDBName(dsn string) string {
	// Strip query string
	if i := strings.Index(dsn, "?"); i >= 0 {
		dsn = dsn[:i]
	}
	// Find last "/" — preceded by host:port
	if i := strings.LastIndex(dsn, "/"); i >= 0 && i < len(dsn)-1 {
		return dsn[i+1:]
	}
	return ""
}
