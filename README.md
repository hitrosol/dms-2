# DMS-2 Platform

Modular monolith platform foundation (Go + React + Postgres).

See `docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md` for design.

## Quickstart

```bash
make dev            # start postgres + go server + vite dev server
make test           # run all tests
make build          # build production binary with embedded frontend
```

## Layout

- `cmd/server`       — main HTTP server binary
- `cmd/migrate`      — migration CLI
- `cmd/seed`         — initial admin bootstrap
- `internal/platform/` — cross-cutting infrastructure (db, log, config, modulekit)
- `internal/modules/core/` — core module (auth, rbac, audit, etc.)
- `web/`             — React frontend
