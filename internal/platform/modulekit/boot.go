package modulekit

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Boot performs the full module lifecycle: resolve order, ensure meta tables,
// run migrations, then call Module.Boot() on each.
// Permissions, menus, and settings sync are done separately by core after Boot.
func Boot(ctx context.Context, reg *Registry, pool *pgxpool.Pool, deps Deps, log *slog.Logger) ([]Module, error) {
	ordered, err := reg.Resolve()
	if err != nil {
		return nil, err
	}

	if err := EnsureMigrationsTable(ctx, pool); err != nil {
		return nil, fmt.Errorf("ensure migrations table: %w", err)
	}

	for _, m := range ordered {
		log.InfoContext(ctx, "module: migrate", "module", m.Name(), "version", m.Version())
		if err := RunMigrations(ctx, pool, m); err != nil {
			return nil, fmt.Errorf("migrate %s: %w", m.Name(), err)
		}
	}

	for _, m := range ordered {
		log.InfoContext(ctx, "module: boot", "module", m.Name())
		if err := m.Boot(ctx, deps); err != nil {
			return nil, fmt.Errorf("boot %s: %w", m.Name(), err)
		}
	}

	return ordered, nil
}

// MountAll mounts each module's routes under its module name prefix (except
// "core", which mounts at the root for convenience).
func MountAll(r chi.Router, ordered []Module) {
	for _, m := range ordered {
		mod := m
		if mod.Name() == "core" {
			mod.MountRoutes(r)
		} else {
			r.Route("/"+mod.Name(), func(sub chi.Router) {
				mod.MountRoutes(sub)
			})
		}
	}
}
