// Package main is the HTTP server binary for the DMS-2 platform.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core"
	"dms-2/internal/modules/sp3"
	"dms-2/internal/platform/config"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/httpserver"
	mw "dms-2/internal/platform/httpserver/middleware"
	"dms-2/internal/platform/log"
	"dms-2/internal/platform/modulekit"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}

	logger := log.New(cfg.Env)
	slog.SetDefault(logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	// First-pass Boot deps: DB + Logger + Registry. Auth/Perm/Audit/Setting filled
	// after core booted (because those interfaces come FROM core).
	deps := modulekit.Deps{DB: pool, Logger: logger, Registry: modulekit.Default}
	ordered, err := modulekit.Boot(ctx, modulekit.Default, pool, deps, logger)
	if err != nil {
		logger.Error("module boot", "err", err)
		os.Exit(1)
	}

	// Find the core module to extract APIs.
	var coreMod *core.Module
	for _, m := range ordered {
		if cm, ok := m.(*core.Module); ok {
			coreMod = cm
			break
		}
	}
	if coreMod == nil {
		logger.Error("core module not found")
		os.Exit(1)
	}

	// PostBootSync: register permissions/menus/settings from all modules.
	if err := coreMod.PostBootSync(ctx, ordered); err != nil {
		logger.Error("post-boot sync", "err", err)
		os.Exit(1)
	}

	// Second-pass Deps would re-Boot modules if needed, but for now core is
	// the only module so we don't need a second pass. (Phase 2+ modules
	// will receive Auth/Perm/Audit/Setting via Deps during their own Boot.)

	router := httpserver.BaseRouter(logger)
	router.Use(coreMod.SessionMiddleware())
	router.Use(mw.SetUserContextVar(pool))

	router.Route("/api/v1", func(r chi.Router) {
		modulekit.MountAll(r, ordered)
	})

	// Internal endpoints for the Hocuspocus collab sidecar. Sits OUTSIDE /api/v1
	// because it isn't part of the versioned public API surface — it's an
	// internal control plane that requires X-Internal-Token + private network.
	router.Route("/api/_internal/collab", func(r chi.Router) {
		r.Use(httpserver.InternalTokenMiddleware)
		for _, m := range ordered {
			if sp3Mod, ok := m.(*sp3.Module); ok {
				sp3Mod.MountInternalRoutes(r)
			}
		}
	})

	router.Handle("/*", httpserver.StaticHandler())

	// Start background workers for sp3 module (email outbox flusher, etc).
	var sp3Stops []func()
	for _, m := range ordered {
		if sp3Mod, ok := m.(*sp3.Module); ok {
			sp3Stops = append(sp3Stops, sp3Mod.StartBackground(ctx))
		}
	}
	defer func() {
		for _, stop := range sp3Stops {
			stop()
		}
	}()

	srv := httpserver.New(":"+cfg.Port, router, logger)

	// graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		logger.Info("shutdown signal")
		shutdownCtx, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = srv.Shutdown(shutdownCtx)
	}()

	if err := srv.Start(); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
