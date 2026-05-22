# DMS-2 Platform

Modular monolith platform foundation (Go + React + Postgres) for building DMS, HRIS, ERP, RME, and other domain applications on a shared core.

See [`docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md`](docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md) for the full design spec.

## Status

**Phase 1 — Core MVP complete.** Single-tenant deployment. The platform provides identity, auth, RBAC, audit, settings, and a module framework. No domain modules yet — those come in Phase 2+ (attachment, DMS, HRIS, ERP).

## Quickstart (development)

```powershell
# 1. Start Postgres
docker compose up -d postgres

# 2. Run migrations
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
$env:PORT = "8080"
$env:ENV = "development"
$env:SESSION_COOKIE_SECURE = "false"
go run ./cmd/migrate up

# 3. Seed initial admin
$env:SEED_ADMIN_USERNAME = "admin"
$env:SEED_ADMIN_EMAIL = "admin@dms.local"
$env:SEED_ADMIN_NAME = "Admin Demo"
$env:SEED_ADMIN_PASSWORD = "changeme123"
go run ./cmd/seed

# 4. Start Go server (terminal 1)
go run ./cmd/server

# 5. Start Vite dev server (terminal 2)
cd web
npm install
npm run dev
```

Open <http://localhost:5173> and log in as `admin` / `changeme123`. You'll be forced to change password on first login.

## Tests

```powershell
go test ./...                       # unit tests
go test -tags=integration ./...     # integration tests (requires Docker)
cd web && npm run test:e2e          # E2E (requires server running)
```

## Production build

```powershell
docker build -t dms-2:latest .
docker run -p 8080:8080 -e DATABASE_URL=postgres://... dms-2:latest
```

The Docker image builds React, embeds it into the Go binary, and ships a single binary alongside `migrate` and `seed` CLIs.

## Layout

| Path | Purpose |
|---|---|
| `cmd/server` | HTTP server entrypoint |
| `cmd/migrate` | Migration CLI (`up`, `status`) |
| `cmd/seed` | Initial admin bootstrap (idempotent) |
| `internal/platform/` | Cross-cutting: `db`, `log`, `config`, `crypto`, `httpserver`, **`modulekit`** |
| `internal/modules/core/` | Core module: `person`, `user`, `auth`, `session`, `group`, `permission`, `menu`, `setting`, `audit` |
| `internal/shared/` | Types shared across modules (`apierror`, `id`) |
| `web/` | React frontend (Vite + TS + Tailwind + TanStack Query) |
| `docs/superpowers/specs/` | Design specifications |
| `docs/superpowers/plans/` | Implementation plans |

## Adding a new module

A module implements `modulekit.Module`. Steps:

1. Create `internal/modules/<name>/` with `module.go` implementing the interface.
2. Add `migrations/0001_init.up.sql` + `.down.sql` for schema.
3. Declare `Permissions()`, `MenuItems()`, `Settings()`.
4. Add `import _ "dms-2/internal/modules/<name>"` to `cmd/server/main.go`.
5. Rebuild and redeploy. Migrations and registrations run on next boot.

See `internal/modules/core/` for a reference implementation.

## Key architectural decisions

- **Single-tenant per deployment** — no multi-tenancy in MVP
- **Compile-time modular monolith** — modules registered via blank import + `init()`, not runtime plugins
- **Shared schema, prefixed tables** — `core_users`, future `hris_employees`, etc. — FK across modules works naturally
- **Session-cookie auth** — Postgres-backed sessions, opaque 32-byte ID, HttpOnly + SameSite=Lax
- **String-coded permissions** — `<module>.<resource>.<action>`, registered by modules
- **Group DAG implication** — `admin implies user`, transitive closure resolved at session creation
- **Partner model** — `core_partner` is identity (person or organization), `core_users` adds login; a Partner can exist without a User

See the design spec for full rationale and trade-offs.
