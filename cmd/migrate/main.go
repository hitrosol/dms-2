// Package main runs module migrations without starting the HTTP server.
// Useful for CI/CD pipelines that want to run migrations as a separate step.
package main

import (
	"context"
	"fmt"
	"os"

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
