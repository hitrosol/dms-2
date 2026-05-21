# Platform Core MVP — Design Specification

| Field | Value |
|---|---|
| Status | Draft (pending user review) |
| Date | 2026-05-21 |
| Author | brainstorming session |
| Scope | Phase 1 of a multi-phase platform rollout |
| Phase target | Core foundation only — no domain modules yet |
| Next phases | Phase 2: `attachment`, Phase 3: `dms`, Phase 4: HRIS/ERP |

## 1. Purpose & Vision

Build the **foundation layer** of a modular monolith platform that will host many future domain applications (DMS, HRIS, ERP, RME). The Core MVP is **infrastructure only** — it has no business features of its own. Its job is to provide:

- A reliable **module system** so future domain apps can be added without breaking core.
- **Identity, authentication, and authorization** so any future module can require a logged-in user with specific permissions.
- **Operational primitives** (audit, settings, menu) so future modules contribute UI and configuration without rewriting these wheels.

The design is inspired by Odoo's `base` module (`ir_module`, `res_users`, `res_groups`, `ir_rule`, `ir_ui_menu`, `ir_config_parameter`) but adapted to Go's compile-time nature.

## 2. Goals & Non-Goals

### In scope (MVP)

| Capability | Description |
|---|---|
| Module system | `Module` interface, registry, dependency resolution, per-module migrations |
| Person | Identity entity separate from auth (name, email, phone, lang, tz, avatar) |
| User & Auth | Login (username + bcrypt), session cookie, Postgres session store, brute-force protection, admin-initiated password reset |
| RBAC | Groups with implication DAG, string-code permissions registered by modules, recursive permission resolution, superadmin bypass |
| Menu framework | Modules declare menu items, served as user-filtered tree to the React shell |
| Settings | Key/value store, module-scoped, registered by modules with defaults |
| Audit log | Append-only log of authenticatable actions, monthly partitioned, retention-controlled |
| Frontend shell | React app with login screen, three-zone layout, lazy-loaded module pages, typed API client |
| HTTP API | REST + standardized envelope + standardized errors |
| Deployment | Single Go binary embedding React static assets, single Postgres DB |

### Out of scope (MVP)

- File storage / attachments → **Phase 2** as `attachment` module
- Multi-tenancy of any flavor → only single-tenant per deployment
- Organization + Address entities → defer to Phase 4 when HRIS/ERP needs it
- Email sending, background jobs, scheduled tasks → defer
- Multi-company, multi-currency, i18n framework → defer (hardcode `id` locale, `Asia/Jakarta` tz)
- Workflow / state machine engine → defer
- Generic record-level permission framework (Odoo `ir.rule` equivalent) → modules implement their own ACL
- Portal/public user types → only `internal` user role exists
- SSO, MFA (TOTP), OAuth/OIDC, API keys → defer to Phase 2+
- Reporting / dashboard widgets, webhooks, external API gateway → defer

### Definition of Done (Phase 1)

1. `cmd/server` boots, connects to Postgres, runs core migrations idempotently.
2. Admin can log in via React UI; session cookie issued; logout works.
3. Admin can CRUD: User, Person, Group, assign user↔group, group↔permission, view audit log, edit settings.
4. A demo "fixture module" can be registered → its migrations run, its menus appear, its permissions register, its routes mount under `/api/v1/<name>`.
5. Permission enforcement is real: a user lacking `core.user.read` is rejected with HTTP 403 on `GET /api/v1/users`.
6. Sessions are server-side: logout sets `revoked_at`; subsequent requests with the same cookie fail.
7. `docker run` of the published image launches a working stack against an external Postgres.
8. CI passes: `go vet`, unit tests with race detector, integration tests via testcontainers, FE typecheck + lint + vitest, basic Playwright smoke test (login → dashboard).

## 3. High-Level Architecture

### Stack

| Layer | Choice | Rationale |
|---|---|---|
| Language (backend) | Go 1.22+ | Standard library strong, type-safe, simple deployment |
| HTTP router | `chi` | Idiomatic, middleware-first, `net/http` compatible |
| Postgres driver | `jackc/pgx` v5 | Best-in-class for Postgres in Go |
| Query layer | `sqlc` | Type-safe code generation from SQL files |
| Migration | Custom orchestrator + per-module folders | Module-aware; `golang-migrate` doesn't support per-module workflows out of the box |
| Logging | `log/slog` (stdlib) | Structured, context-aware |
| Validation | `go-playground/validator` v10 | De-facto standard |
| Password hashing | `golang.org/x/crypto/bcrypt` | Industry standard, cost=12 |
| Session ID | `crypto/rand` 32 bytes, base64url | Opaque, 256-bit entropy |
| Frontend | React 18 + TypeScript (strict) | Mainstream, well-known |
| Build tool | Vite | Fast dev server, modern bundling |
| Routing | React Router v6 | Standard |
| Data fetching | TanStack Query v5 | Cache + invalidation patterns |
| Forms | react-hook-form + zod | Type-safe form schemas |
| UI components | shadcn/ui + Tailwind | Copy-and-own (no lock-in) |
| Icons | lucide-react | Consistent set |
| E2E | Playwright | Browser automation standard |
| Unit (Go) | `testing` + `testify/assert` | Idiomatic |
| Integration (Go) | `testcontainers-go` for Postgres | Real DB without mocks |
| Unit (FE) | vitest + @testing-library/react + msw | Modern stack |

### Component map

```
┌─────────────────────────────────────────────────────────────┐
│                      Single Binary (Go)                      │
│                                                              │
│  ┌────────────────────────────────────────────────────────┐ │
│  │                     HTTP Server (chi)                   │ │
│  │  Middleware: Logger → Recoverer → Session → CORS-skip   │ │
│  │  Mount:                                                  │ │
│  │    /api/v1/auth, /users, /groups, /menus, ...           │ │
│  │    /api/v1/<module>/...  (registered by each module)    │ │
│  │    /*                    (serve embedded React)         │ │
│  └────────────────────────────────────────────────────────┘ │
│                              ↓                               │
│  ┌────────────────────────────────────────────────────────┐ │
│  │                       Modulekit                          │ │
│  │  Registry + Dependency Resolver + Lifecycle              │ │
│  └────────────────────────────────────────────────────────┘ │
│         ↓               ↓              ↓              ↓      │
│      core            attachment       dms           hris     │
│   (Phase 1)         (Phase 2)      (Phase 3)     (Phase 4+) │
│         ↓               ↓              ↓              ↓      │
│  ┌────────────────────────────────────────────────────────┐ │
│  │           Platform: db, log, config, crypto             │ │
│  └────────────────────────────────────────────────────────┘ │
│                              ↓                               │
│                       PostgreSQL                             │
└──────────────────────────────────────────────────────────────┘
```

### Project layout

```
dms-2/
├── cmd/
│   ├── server/main.go          # boot all modules, start HTTP
│   └── migrate/main.go         # CLI: apply migrations manually
├── internal/
│   ├── platform/               # cross-cutting infrastructure
│   │   ├── db/                 # pgx pool, tx helper
│   │   ├── httpserver/         # chi router + middleware
│   │   ├── log/                # slog setup, request-id correlation
│   │   ├── config/             # env loading
│   │   ├── crypto/             # bcrypt wrapper, random bytes
│   │   └── modulekit/          # Module interface, registry, lifecycle
│   ├── modules/
│   │   └── core/
│   │       ├── module.go       # implements modulekit.Module
│   │       ├── person/
│   │       ├── user/
│   │       ├── auth/
│   │       ├── session/
│   │       ├── group/
│   │       ├── permission/
│   │       ├── menu/
│   │       ├── setting/
│   │       ├── audit/
│   │       └── migrations/
│   │           ├── 0001_init.up.sql
│   │           └── 0001_init.down.sql
│   └── shared/                 # types shared across modules
│       ├── id/                 # ID type aliases
│       └── apierror/           # standardized API error type
├── web/                        # React (Vite + TS)
│   ├── src/
│   │   ├── app/                # shell (login, layout, router)
│   │   ├── modules/            # per-module lazy pages
│   │   ├── api/                # client, types
│   │   └── lib/                # ui primitives, hooks
│   └── package.json
├── docs/superpowers/specs/     # design docs (this file)
├── docker-compose.yml          # dev postgres
├── Dockerfile                  # multi-stage build
├── Makefile
└── README.md
```

### Boot sequence (`cmd/server`)

```
1.  Load config from env (DB_URL, PORT, SESSION_SECRET, ...)
2.  Connect Postgres via pgx pool
3.  Initialize slog (JSON in prod, pretty in dev)
4.  modulekit.Register(core.Module)
5.  modulekit.Register(<future modules>)
6.  modulekit.ResolveDependencies()       — topological sort, fail on cycle
7.  modulekit.RunMigrations(ctx, db)      — per module, idempotent, checksum-verified
8.  modulekit.Boot(ctx, deps)             — modules initialize their services
9.  router := chi.NewRouter()
    Apply middleware: RequestID → Logger → Recoverer → SessionReader
10. modulekit.MountRoutes(router, "/api/v1")
11. router.Handle("/*", reactStaticFS)    — embedded React SPA fallback
12. http.ListenAndServe(":8080", router)
```

## 4. Module System

### `Module` interface

```go
package modulekit

type Module interface {
    Name() string
    Version() string
    DependsOn() []string

    Migrations() fs.FS                    // embed.FS pointing to migrations/

    Permissions() []Permission            // declared permissions
    MenuItems() []MenuItem                // declared menu contributions
    Settings() []SettingDefault           // setting keys with defaults

    Boot(ctx context.Context, deps Deps) error
    MountRoutes(r chi.Router)
}

type Deps struct {
    DB      *pgxpool.Pool
    Logger  *slog.Logger
    Auth    AuthAPI        // ResolveSession, CurrentUser
    Perm    PermissionAPI  // HasPermission(ctx, code) bool
    Audit   AuditAPI       // Log(ctx, Entry)
    Setting SettingAPI     // GetInt, GetString, GetBool, GetJSON
}

type Permission struct {
    Code        string  // "core.user.read"
    Module      string  // derived from Code prefix
    Resource    string
    Action      string
    Description string
}

type MenuItem struct {
    Code               string   // "core.admin.users"
    Parent             string   // "" for root
    Label              string   // human label (id locale)
    Icon               string   // lucide icon name
    Route              string   // React route, "" for non-leaf
    Sequence           int
    IsApp              bool
    RequireGroups      []string // group codes; empty = visible to all logged-in
    RequirePermissions []string // perm codes; empty = no extra check
}

type SettingDefault struct {
    Key         string  // "core.session.idle_timeout_min"
    ValueType   string  // "string" | "int" | "bool" | "json"
    Default     string  // stringified
    Description string
    IsPublic    bool    // visible in /settings/me
}
```

### Registration

Modules register themselves via blank import in `cmd/server/main.go`:

```go
import (
    _ "dms-2/internal/modules/core"
    // future:
    // _ "dms-2/internal/modules/attachment"
    // _ "dms-2/internal/modules/dms"
)

// Inside each module:
func init() { modulekit.Register(&Module{}) }
```

### Dependency resolution

Topological sort on `DependsOn()` graph. Failures:

- Cycle detected → abort with a cycle path listed.
- Missing dependency declared → abort.
- Multiple modules with same `Name()` → abort.

Result: ordered list, used for migration order and boot order.

### Lifecycle states

`core_modules.state ∈ { installed, to_upgrade, disabled }`.

- **Fresh boot, module not in `core_modules`** → register row with `state='installed'` and current version, run all migrations.
- **Module in DB but installed_version < code version** → set `state='to_upgrade'`, run pending migrations, then `state='installed'`, bump `installed_version`.
- **Module in DB but missing from compiled binary** → log warning, leave as-is (data preserved, may be re-added by future build).
- **`state='disabled'`** → skip migration & route mount (MVP does not expose disable UI; only DB manipulation).

MVP does **not** implement uninstall (drop tables). Module data is preserved indefinitely.

## 5. Data Model

### Conventions

- All core tables prefixed `core_`.
- Postgres extensions: `citext` (case-insensitive text).
- IDs are `BIGSERIAL` for transactional tables; UUID for opaque identifiers (sessions use random bytes, not UUID).
- Timestamps are `TIMESTAMPTZ`, defaulting to `NOW()`.
- Soft deletes are NOT used in MVP — `active` flags where needed; rows are physically deleted when truly gone.
- Foreign keys always declared with `ON DELETE` policy (RESTRICT default; CASCADE for owned children; SET NULL for audit attribution).

### Full schema (Core MVP — Migration `0001_init.up.sql`)

```sql
CREATE EXTENSION IF NOT EXISTS citext;

-- ════════════════════════════════════════════════════════════
-- IDENTITY
-- ════════════════════════════════════════════════════════════

CREATE TABLE core_persons (
    id              BIGSERIAL PRIMARY KEY,
    full_name       VARCHAR(255) NOT NULL,
    email           CITEXT NOT NULL UNIQUE,
    phone           VARCHAR(50),
    avatar_url      TEXT,
    lang            VARCHAR(10) NOT NULL DEFAULT 'id',
    timezone        VARCHAR(50) NOT NULL DEFAULT 'Asia/Jakarta',
    active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_core_persons_active ON core_persons(active);

CREATE TABLE core_users (
    id                    BIGSERIAL PRIMARY KEY,
    person_id             BIGINT NOT NULL UNIQUE REFERENCES core_persons(id) ON DELETE RESTRICT,
    username              VARCHAR(64) NOT NULL UNIQUE,
    password_hash         VARCHAR(255) NOT NULL,           -- bcrypt
    active                BOOLEAN NOT NULL DEFAULT TRUE,
    must_change_password  BOOLEAN NOT NULL DEFAULT FALSE,  -- set after admin reset
    last_login_at         TIMESTAMPTZ,
    failed_attempts       INT NOT NULL DEFAULT 0,
    locked_until          TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_core_users_active ON core_users(active);

-- ════════════════════════════════════════════════════════════
-- SESSION
-- ════════════════════════════════════════════════════════════

CREATE TABLE core_sessions (
    id              BYTEA PRIMARY KEY,                    -- 32 random bytes
    user_id         BIGINT NOT NULL REFERENCES core_users(id) ON DELETE CASCADE,
    user_agent      TEXT,
    ip_address      INET,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ
);
CREATE INDEX idx_core_sessions_user ON core_sessions(user_id);
CREATE INDEX idx_core_sessions_active
    ON core_sessions(expires_at) WHERE revoked_at IS NULL;

-- ════════════════════════════════════════════════════════════
-- RBAC
-- ════════════════════════════════════════════════════════════

CREATE TABLE core_groups (
    id              BIGSERIAL PRIMARY KEY,
    code            VARCHAR(100) NOT NULL UNIQUE,
    name            VARCHAR(255) NOT NULL,
    description     TEXT,
    is_system       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE core_user_groups (
    user_id         BIGINT NOT NULL REFERENCES core_users(id) ON DELETE CASCADE,
    group_id        BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    granted_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    granted_by      BIGINT REFERENCES core_users(id) ON DELETE SET NULL,
    PRIMARY KEY (user_id, group_id)
);
CREATE INDEX idx_core_user_groups_group ON core_user_groups(group_id);

CREATE TABLE core_group_implications (
    group_id          BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    implied_group_id  BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, implied_group_id),
    CHECK (group_id <> implied_group_id)
);
CREATE INDEX idx_core_group_implications_implied
    ON core_group_implications(implied_group_id);

CREATE TABLE core_permissions (
    code            VARCHAR(200) PRIMARY KEY,
    module          VARCHAR(50) NOT NULL,
    resource        VARCHAR(100) NOT NULL,
    action          VARCHAR(100) NOT NULL,
    description     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_core_permissions_module ON core_permissions(module);

CREATE TABLE core_group_permissions (
    group_id        BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    permission_code VARCHAR(200) NOT NULL REFERENCES core_permissions(code) ON DELETE CASCADE,
    granted_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (group_id, permission_code)
);
CREATE INDEX idx_core_group_permissions_perm
    ON core_group_permissions(permission_code);

-- ════════════════════════════════════════════════════════════
-- MODULE REGISTRY
-- ════════════════════════════════════════════════════════════

CREATE TABLE core_modules (
    name                VARCHAR(50) PRIMARY KEY,
    state               VARCHAR(20) NOT NULL,
    installed_version   VARCHAR(20) NOT NULL,
    available_version   VARCHAR(20) NOT NULL,
    installed_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    upgraded_at         TIMESTAMPTZ,
    CHECK (state IN ('installed', 'to_upgrade', 'disabled'))
);

CREATE TABLE core_module_migrations (
    module_name     VARCHAR(50) NOT NULL,
    version         INT NOT NULL,
    name            VARCHAR(255) NOT NULL,
    applied_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    checksum        VARCHAR(64) NOT NULL,
    PRIMARY KEY (module_name, version)
);

-- ════════════════════════════════════════════════════════════
-- MENU
-- ════════════════════════════════════════════════════════════

CREATE TABLE core_menus (
    id              BIGSERIAL PRIMARY KEY,
    module          VARCHAR(50) NOT NULL REFERENCES core_modules(name) ON DELETE CASCADE,
    code            VARCHAR(200) NOT NULL,
    parent_id       BIGINT REFERENCES core_menus(id) ON DELETE CASCADE,
    label           VARCHAR(255) NOT NULL,
    icon            VARCHAR(100),
    route           VARCHAR(500),
    sequence        INT NOT NULL DEFAULT 100,
    is_app          BOOLEAN NOT NULL DEFAULT FALSE,
    active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (module, code)
);
CREATE INDEX idx_core_menus_parent ON core_menus(parent_id, sequence);

CREATE TABLE core_menu_groups (
    menu_id         BIGINT NOT NULL REFERENCES core_menus(id) ON DELETE CASCADE,
    group_id        BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (menu_id, group_id)
);

CREATE TABLE core_menu_permissions (
    menu_id         BIGINT NOT NULL REFERENCES core_menus(id) ON DELETE CASCADE,
    permission_code VARCHAR(200) NOT NULL REFERENCES core_permissions(code) ON DELETE CASCADE,
    PRIMARY KEY (menu_id, permission_code)
);

-- ════════════════════════════════════════════════════════════
-- SETTINGS
-- ════════════════════════════════════════════════════════════

CREATE TABLE core_settings (
    key             VARCHAR(200) PRIMARY KEY,
    module          VARCHAR(50) NOT NULL,
    value           TEXT NOT NULL,
    value_type      VARCHAR(20) NOT NULL DEFAULT 'string',
    description     TEXT,
    is_public       BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by      BIGINT REFERENCES core_users(id) ON DELETE SET NULL,
    CHECK (value_type IN ('string','int','bool','json'))
);
CREATE INDEX idx_core_settings_module ON core_settings(module);

-- ════════════════════════════════════════════════════════════
-- AUDIT LOG (partitioned by month)
-- ════════════════════════════════════════════════════════════

CREATE TABLE core_audit_log (
    id              BIGSERIAL,
    occurred_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    user_id         BIGINT REFERENCES core_users(id) ON DELETE SET NULL,
    module          VARCHAR(50) NOT NULL,
    action          VARCHAR(100) NOT NULL,
    resource_type   VARCHAR(100),
    resource_id     VARCHAR(100),
    ip_address      INET,
    user_agent      TEXT,
    metadata        JSONB,
    success         BOOLEAN NOT NULL DEFAULT TRUE,
    error_message   TEXT,
    PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);

-- Create rolling partitions: current month + next two months at install time.
-- A background routine (or weekly migration) creates future partitions and
-- detaches/drops partitions older than `core.audit.retention_months`.
-- Example partition (created by app boot helper):
-- CREATE TABLE core_audit_log_2026_05 PARTITION OF core_audit_log
--   FOR VALUES FROM ('2026-05-01') TO ('2026-06-01');

CREATE INDEX idx_core_audit_user_time
    ON core_audit_log(user_id, occurred_at DESC);
CREATE INDEX idx_core_audit_module_action
    ON core_audit_log(module, action, occurred_at DESC);
CREATE INDEX idx_core_audit_resource
    ON core_audit_log(resource_type, resource_id);
```

### Seed data (Migration `0002_seed.up.sql`)

Only static SQL-only rows belong in the seed migration. Module registration (`core_modules`), permission catalog (`core_permissions`), menu items (`core_menus`), and setting defaults (`core_settings`) are NOT seeded via SQL — they are written by `modulekit` at boot from each module's declarations. This keeps the same path that every future module will follow.

```sql
-- System groups: truly static, foundational for boot logic
INSERT INTO core_groups (code, name, description, is_system) VALUES
('core.superadmin', 'Super Administrator', 'Bypass semua permission check', TRUE),
('core.admin',      'Administrator',       'Akses penuh ke core management', TRUE),
('core.user',       'Authenticated User',  'Pengguna terotentikasi (default)', TRUE);

INSERT INTO core_group_implications (group_id, implied_group_id)
SELECT a.id, u.id FROM core_groups a, core_groups u
WHERE a.code = 'core.admin' AND u.code = 'core.user';
```

The following rows are written at boot by `modulekit` (not via SQL seed):

- `core_modules` — modulekit upserts a row for every registered module after migrations succeed.
- `core_permissions` — populated from `Module.Permissions()` of every registered module.
- `core_menus` and `core_menu_groups` / `core_menu_permissions` — populated from `Module.MenuItems()`.
- `core_settings` — modulekit inserts defaults from `Module.Settings()` ONLY where the key does not already exist (admin changes preserved).

### Initial settings defaults (declared by `core.Module.Settings()`)

| Key | Type | Default | Public |
|---|---|---|---|
| `core.session.idle_timeout_min` | int | `30` | no |
| `core.session.absolute_timeout_min` | int | `720` | no |
| `core.session.max_per_user` | int | `10` | no |
| `core.password.min_length` | int | `10` | no |
| `core.password.bcrypt_cost` | int | `12` | no |
| `core.login.max_failed_attempts` | int | `5` | no |
| `core.login.lockout_minutes` | int | `15` | no |
| `core.system.timezone` | string | `Asia/Jakarta` | yes |
| `core.system.default_lang` | string | `id` | yes |
| `core.system.app_name` | string | `DMS Platform` | yes |
| `core.audit.retention_months` | int | `24` | no |

### Initial admin bootstrap

A dedicated `cmd/seed` binary (or first-boot helper in `cmd/server`) checks whether any user exists. If none, it creates:

1. A `core_persons` row from env vars `SEED_ADMIN_NAME`, `SEED_ADMIN_EMAIL`.
2. A `core_users` row with `username = SEED_ADMIN_USERNAME`, `password_hash = bcrypt(SEED_ADMIN_PASSWORD)`, `must_change_password = TRUE`.
3. Assigns it to group `core.superadmin` (and `core.admin`, `core.user` via implication).
4. Logs an audit entry `user.create` attributed to a synthetic system user id `0` (or NULL).

If `SEED_ADMIN_PASSWORD` is absent, the helper generates a random 16-char password and prints it to stderr at startup — admin captures from container logs, then logs in and changes immediately.

### Initial permission catalog (registered at boot)

```
core.person.read         core.person.write       core.person.delete
core.user.read           core.user.write         core.user.delete
core.user.reset_password
core.group.read          core.group.write        core.group.delete
core.group.assign
core.permission.read     core.permission.grant
core.audit.read
core.setting.read        core.setting.write
core.module.read         core.module.install     core.module.upgrade
core.session.read        core.session.revoke
```

## 6. Auth & Session

### Login flow

```
1. POST /api/v1/auth/login  body: { username, password }
2. Handler validates body shape; rate-limit per-IP (default 10/min).
3. Service queries: SELECT user + person by username (active=true).
4. If locked_until > NOW(): return 423 LOCKED, audit failure.
5. bcrypt.CompareHashAndPassword:
   • Mismatch: increment failed_attempts; if >= max, set locked_until.
     Audit failure; return 401 with generic "invalid credential".
   • Match: continue.
6. Generate session_id = base64url(crypto/rand 32 bytes).
   Insert into core_sessions with expires_at = NOW() + absolute_timeout.
7. UPDATE core_users SET last_login_at = NOW(), failed_attempts = 0.
8. Audit success (action='auth.login', success=true, ip, ua).
9. Set-Cookie: sid=<id>; HttpOnly; Secure (prod); SameSite=Lax; Path=/; Max-Age=<ttl>
10. Response 200:
   { data: { user: { id, username, full_name }, must_change_password,
             permissions: [...], menus: [...] } }
```

### Request authorization middleware

```
1. Read `sid` cookie. If absent → ctx.user = nil.
2. SELECT user_id FROM core_sessions
   WHERE id = ? AND revoked_at IS NULL AND expires_at > NOW()
3. If not found → 401 (for protected routes) or anon (for public routes).
4. UPDATE core_sessions SET last_seen_at = NOW()   (throttled: max 1×/60s).
5. Load user, person, effective permissions (cached in session in-memory).
6. Attach to context via WithUser(ctx, user).
7. If route requires permission: check; 403 on miss with code FORBIDDEN.
```

### Logout

```
POST /api/v1/auth/logout
1. Read sid cookie; if absent → 200 noop.
2. UPDATE core_sessions SET revoked_at = NOW() WHERE id = ?
3. Audit (action='auth.logout').
4. Response Set-Cookie: sid=; Max-Age=0  (clear).
5. React redirects to /login.
```

### Password reset (MVP scope = admin-initiated only)

```
POST /api/v1/users/:id/reset-password
- Requires permission: core.user.reset_password
- Generates 12-char random password
- bcrypt hashes; sets password_hash; must_change_password=TRUE
- Revokes all sessions of the user
- Returns the temporary password ONCE in response (not stored, not emailed)
- Audit: 'auth.password_reset' with target user_id

Client (admin UI) displays temp password with a copy-to-clipboard, warns
that it cannot be retrieved again, expects admin to convey it OOB.

When the affected user next logs in:
- Login succeeds, but the response indicates must_change_password=true.
- Frontend force-routes to /change-password before allowing access.
- POST /api/v1/auth/change-password body: { current, new, confirm }
- Validates current, sets new hash, clears must_change_password.
- Audit: 'auth.password_changed' with self user_id.
```

### Security defaults

| Property | Value |
|---|---|
| Cookie name | `sid` |
| Cookie attrs | `HttpOnly; Secure (prod only); SameSite=Lax; Path=/` |
| Session ID | 32 random bytes, base64url-encoded |
| Idle timeout | 30 min (default; in `core_settings`) |
| Absolute timeout | 12 hours |
| Max sessions/user | 10 |
| Password min length | 10 |
| Password hashing | bcrypt cost=12 |
| Max failed attempts | 5 |
| Lockout duration | 15 min |
| Rate limit (login) | 10/min per IP |
| Generic auth error message | `"invalid credential"` (no user enumeration) |
| Constant-time compare | bcrypt does this naturally |

### Session cleanup

A periodic task (initially run via `cmd/maintenance` invoked manually or via host cron):

```sql
DELETE FROM core_sessions WHERE expires_at < NOW() - INTERVAL '7 days';
DELETE FROM core_sessions WHERE revoked_at < NOW() - INTERVAL '7 days';
```

A scheduler module added in Phase 2+ may take over this responsibility.

## 7. RBAC & Permissions

### Permission codes

Format: `<module>.<resource>.<action>`.

Examples:
- `core.user.read`, `core.user.write`, `core.user.delete`, `core.user.reset_password`
- `dms.document.read`, `dms.document.share`, `dms.folder.create` (future)
- `hris.payroll.approve` (future)

### Registration

Each module returns its declared permissions from `Module.Permissions()`. On boot, modulekit upserts these rows into `core_permissions`. Permissions that no module declares anymore are flagged in logs (orphaned) but not auto-deleted (preserve `core_group_permissions` rows).

### Group implication (DAG)

`core_group_implications` is a directed acyclic graph. `A → B` means "members of A inherit all rights of B."

Cycle prevention: when admin tries to add an implication that would create a cycle, the operation is rejected. Implementation uses recursive CTE before INSERT.

### Effective permissions resolution

Run once at session creation; cache in session in-memory.

```sql
WITH RECURSIVE direct_groups AS (
    SELECT group_id FROM core_user_groups WHERE user_id = $1
),
all_groups AS (
    SELECT group_id FROM direct_groups
    UNION
    SELECT i.implied_group_id
    FROM core_group_implications i
    JOIN all_groups ag ON ag.group_id = i.group_id
)
SELECT DISTINCT gp.permission_code
FROM core_group_permissions gp
JOIN all_groups ag ON ag.group_id = gp.group_id;
```

Result is loaded into the user's session context as a `Set[string]`. `HasPermission(code)` is O(1) lookup. Invalidation: when admin modifies group/permission assignments, all affected sessions get a "perm version" bump; next request reloads.

### Superadmin bypass

Members of group `core.superadmin` short-circuit `HasPermission()` to always return true. Implemented in the permission checker, NOT by granting every permission to the group (would be brittle). All superadmin actions are still audited.

A CHECK constraint at the application level (not DB) ensures at least one user remains in `core.superadmin`; the last superadmin cannot be removed from the group.

### Permission check middleware

```go
func RequirePermission(code string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            user := UserFromContext(r.Context())
            if user == nil {
                apierror.Write(w, r, apierror.Unauthenticated())
                return
            }
            if !user.HasPermission(code) {
                apierror.Write(w, r, apierror.Forbidden(code))
                return
            }
            next.ServeHTTP(w, r)
        })
    }
}

// Usage in module's MountRoutes:
r.Route("/users", func(r chi.Router) {
    r.With(RequirePermission("core.user.read")).Get("/", h.list)
    r.With(RequirePermission("core.user.write")).Post("/", h.create)
    r.With(RequirePermission("core.user.delete")).Delete("/{id}", h.delete)
})
```

### What is explicitly NOT in MVP

- **Record-level permissions** (e.g. "user X can only edit document Y") — modules implement their own ACL tables.
- **Field-level access** (e.g. "user can see employee but not salary") — modules implement.
- **Domain expressions** (Odoo `ir.rule` equivalent) — defer until 3+ modules need it.
- **Permission delegation / grant chain** (users granting to other users) — only admin manages.
- **Time-windowed permissions** (e.g. "access from 1 Jan – 31 Mar") — defer.

## 8. Menu Framework

### Module contributions

```go
// in core's module.go
func (m *Module) MenuItems() []modulekit.MenuItem {
    return []modulekit.MenuItem{
        {Code: "core.admin", Label: "Administration", Icon: "settings",
         IsApp: true, Sequence: 100,
         RequireGroups: []string{"core.admin"}},
        {Code: "core.admin.users", Parent: "core.admin",
         Label: "Users", Route: "/admin/users", Sequence: 10,
         RequirePermissions: []string{"core.user.read"}},
        // ...
    }
}
```

Modulekit upserts these into `core_menus`. Idempotent by `(module, code)` unique constraint. `RequireGroups` and `RequirePermissions` are written to `core_menu_groups` and `core_menu_permissions`.

### Initial core menu tree

```
[App] Administration  (core.admin, is_app, RequireGroups: [core.admin])
├── User Management
│   ├── Users         (→ /admin/users,    perm: core.user.read)
│   ├── Persons       (→ /admin/persons,  perm: core.person.read)
│   └── Sessions      (→ /admin/sessions, perm: core.session.read)
├── Access Control
│   ├── Groups        (→ /admin/groups,        perm: core.group.read)
│   └── Permissions   (→ /admin/permissions,   perm: core.permission.read)
└── System
    ├── Modules       (→ /admin/modules,  perm: core.module.read)
    ├── Settings      (→ /admin/settings, perm: core.setting.read)
    └── Audit Log     (→ /admin/audit,    perm: core.audit.read)
```

### Visibility rules

A menu node is visible to a user iff:
- (`RequireGroups` is empty OR user belongs to at least one) AND
- (`RequirePermissions` is empty OR user has ALL of them) AND
- (`active = TRUE`).

Defense in depth: menu visibility is for UX; backend handlers still enforce permission independently.

### API

```
GET  /api/v1/menus/me     → user-filtered menu tree, used by React shell after login
GET  /api/v1/menus        → full menu tree, requires core.module.read (debugging)
```

## 9. Settings

### Storage

Single `core_settings` table (key/value/type/module). Module declares defaults via `Module.Settings()`. On boot, modulekit inserts default rows where key does not yet exist (does NOT overwrite admin changes).

### Access pattern

```go
// Read
v := deps.Setting.GetInt(ctx, "core.session.idle_timeout_min", 30)

// Write (requires perm)
deps.Setting.Set(ctx, "core.session.idle_timeout_min", "20", "int", currentUserID)
```

Internally, settings are cached in-memory; cache invalidation via Postgres `LISTEN/NOTIFY` on a `settings_changed` channel (single-server initially; ready for horizontal scale).

### API

```
GET   /api/v1/settings              perm: core.setting.read
GET   /api/v1/settings?module=core  perm: core.setting.read
GET   /api/v1/settings/me           returns only is_public=true (no perm needed)
PATCH /api/v1/settings/{key}        perm: core.setting.write
```

## 10. Audit Log

### What gets logged in MVP

| Module | Action | Trigger |
|---|---|---|
| core | `auth.login` | Login success and failure |
| core | `auth.logout` | Logout or session revoked |
| core | `auth.password_changed` | Self or admin-initiated |
| core | `auth.password_reset` | Admin triggers reset |
| core | `auth.account_locked` | Brute-force lockout |
| core | `user.create` / `.update` / `.delete` | CRUD user |
| core | `user.activate` / `.deactivate` | Set active flag |
| core | `user.group_grant` / `.group_revoke` | Modify user groups |
| core | `person.create` / `.update` / `.delete` | CRUD person |
| core | `group.create` / `.update` / `.delete` | CRUD group |
| core | `group.permission_grant` / `.permission_revoke` | Modify group perms |
| core | `group.implication_add` / `.implication_remove` | Modify implication DAG |
| core | `setting.update` | Setting value changed |
| core | `module.install` / `.upgrade` / `.disable` | Module lifecycle |
| core | `session.revoke` | Admin revokes user's session |

### Helper

```go
deps.Audit.Log(ctx, audit.Entry{
    Action:       "user.create",
    ResourceType: "user",
    ResourceID:   fmt.Sprint(newUser.ID),
    Metadata: map[string]any{
        "username": newUser.Username,
        "groups":   assignedGroupCodes,
    },
    Success: true,
})
// user_id, ip_address, user_agent auto-extracted from ctx
```

### Partition lifecycle

- On boot, app ensures current + next two months' partitions exist.
- Weekly background routine creates `current + 2` and detaches partitions older than `core.audit.retention_months` (default 24).
- Detached partitions are `DROP`ped (no archival in MVP — can be added by setting hook later).

### API

```
GET /api/v1/audit?user_id=&module=&action=&from=&to=&cursor=&limit=
    perm: core.audit.read
    cursor-based pagination (opaque encoded id + occurred_at)
```

## 11. Frontend Shell

### Folder structure

```
web/src/
├── app/
│   ├── App.tsx
│   ├── routes.tsx
│   ├── shell/
│   │   ├── Layout.tsx, AppSwitcher.tsx, Sidebar.tsx, Topbar.tsx
│   ├── auth/
│   │   ├── LoginPage.tsx, ChangePasswordPage.tsx, AuthContext.tsx
│   └── providers/
├── modules/
│   └── core/
│       ├── index.tsx
│       ├── users/, groups/, permissions/, persons/, sessions/,
│       │   modules/, settings/, audit/
├── api/
│   ├── client.ts, types.ts, queryClient.ts
├── lib/
│   ├── ui/ (shadcn), format.ts, hooks/
└── main.tsx
```

### Layout zones

```
┌──────┬────────────────────────────────────────────────────────┐
│      │ Topbar: breadcrumb, version, user dropdown              │
│ App  ├───────────────┬────────────────────────────────────────┤
│ Swc  │               │                                         │
│      │   Sidebar     │           Main content                  │
│ ▣    │   menu items  │   (lazy-loaded module route)            │
│ ▣    │   under app   │                                         │
│ ▢    │               │                                         │
└──────┴───────────────┴─────────────────────────────────────────┘
```

- **App switcher (56px)** lists root menus where `is_app=true`. Highlighted = current app.
- **Sidebar (~220px)** shows descendants of current app, filtered by user perms.
- **Topbar (44px)** breadcrumb + user menu (profile, change password, logout).
- **Main** is `<Outlet />` with `<Suspense fallback={<Loading/>}>` wrapping lazy modules.

### Routing

```tsx
const Admin = lazy(() => import('./modules/core'));
// Future:
// const DMS = lazy(() => import('./modules/dms'));

<BrowserRouter>
  <Routes>
    <Route path="/login" element={<LoginPage />} />
    <Route element={<RequireAuth />}>
      <Route element={<Layout />}>
        <Route path="/" element={<Navigate to="/admin/users" />} />
        <Route path="/admin/*" element={<Admin />} />
        {/* <Route path="/dms/*" element={<DMS />} /> */}
        <Route path="/change-password" element={<ChangePasswordPage />} />
      </Route>
    </Route>
  </Routes>
</BrowserRouter>
```

### Auth context

```tsx
type AuthCtx = {
  user: User | null;
  permissions: Set<string>;
  menus: MenuNode[];
  hasPermission(code: string): boolean;
  login(creds: LoginRequest): Promise<void>;
  logout(): Promise<void>;
};
```

`RequireAuth` reads context; if `user === null`, redirects to `/login`. On `must_change_password === true`, forces route to `/change-password`.

### API client

```tsx
// web/src/api/client.ts
export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/api/v1${path}`, {
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', ...init?.headers },
    ...init,
  });
  if (res.status === 401) { redirectToLogin(); throw new UnauthError(); }
  if (!res.ok) throw await ApiError.fromResponse(res);
  return (await res.json()).data;
}
```

TanStack Query wraps this for caching:

```tsx
export function useUsers(params: ListParams) {
  return useQuery({
    queryKey: ['users', params],
    queryFn: () => api<Page<User>>(`/users?${qs(params)}`),
  });
}
```

### Dev mode

Vite dev server proxies `/api/*` → `http://localhost:8080`. Cookie is same-origin from React's view (`localhost`). Production builds embed React output into the Go binary via `embed.FS`.

## 12. API Conventions

### URL structure

```
GET    /api/v1/<resource>           (core resources omit /core/ prefix)
GET    /api/v1/<resource>/:id
POST   /api/v1/<resource>
PATCH  /api/v1/<resource>/:id
DELETE /api/v1/<resource>/:id

# Action endpoints (non-CRUD):
POST   /api/v1/users/:id/reset-password
POST   /api/v1/sessions/:id/revoke
POST   /api/v1/auth/login
POST   /api/v1/auth/logout

# Modules other than core:
GET    /api/v1/dms/documents
GET    /api/v1/hris/employees
```

### Success envelope

```json
{
  "data": { "id": 123, "username": "andi", ... },
  "meta": { "page": 1, "page_size": 20, "total": 158, "total_pages": 8 }
}
```

`meta` only present for list endpoints with pagination.

### Error envelope

```json
{
  "error": {
    "code": "VALIDATION_FAILED",
    "message": "Input tidak valid",
    "fields": { "username": ["sudah digunakan"] },
    "trace_id": "01HXYZ123ABC456"
  }
}
```

| HTTP | `error.code` | When |
|---|---|---|
| 400 | `BAD_REQUEST` | Malformed body/query |
| 401 | `UNAUTHENTICATED` | No/expired session |
| 403 | `FORBIDDEN` | No permission |
| 404 | `NOT_FOUND` | Resource missing |
| 409 | `CONFLICT` | Unique/FK constraint |
| 422 | `VALIDATION_FAILED` | Field-level validation |
| 423 | `LOCKED` | Account locked |
| 429 | `RATE_LIMITED` | Too many requests |
| 500 | `INTERNAL_ERROR` | Server bug — include `trace_id`, never stack |

### Pagination

```
?page=N&page_size=N&sort=field[,field2]&search=q&filter[field]=value
```

Defaults: `page=1`, `page_size=20`, max `page_size=100`.

`sort` accepts `-` prefix for descending, comma-separated multi-key.

Audit log endpoint uses cursor-based pagination (opaque encoded `id + occurred_at`) for performance on large datasets.

### Filter syntax

```
?filter[active]=true
?filter[status]=pending,approved
?filter[created_at][gte]=2026-01-01&filter[created_at][lte]=2026-05-31
```

Supported operators: `eq` (default), `gt`, `gte`, `lt`, `lte`, `in` (comma-separated value).

### Request ID

Each response carries `X-Request-Id` header (ULID). Clients may send their own; if absent the server generates one. `trace_id` in error responses equals the request ID. Logs include `request_id` on every line via slog context.

## 13. Migration Strategy

### Per-module folders

```
internal/modules/<mod>/migrations/
├── 0001_init.up.sql
├── 0001_init.down.sql
├── 0002_<name>.up.sql
└── 0002_<name>.down.sql
```

Files embedded into the binary via `//go:embed migrations/*.sql` in each module.

### Orchestration

```
for each module in topological order:
    current_version := SELECT max(version) FROM core_module_migrations WHERE module_name=?
    for each pending file (version > current):
        compute sha256 checksum
        if any previously-applied migration's stored checksum disagrees with file → ABORT
        begin tx
            execute SQL
            INSERT INTO core_module_migrations (module_name, version, name, checksum)
        commit
```

### Anti-patterns explicitly disallowed

- **Auto-rollback of `.down` on failure.** Transaction rolls back; developer fixes `.up`; re-run.
- **Editing applied migrations.** Checksum mismatch aborts boot; only new migrations may be added.
- **Large data migrations inline.** Schema migrations are sync; bulk data transforms go to a one-off script or job.
- **Concurrent dev migrations with same version.** Resolve at merge by renumbering.

### CLI

```
./bin/migrate up                       # apply all pending
./bin/migrate up --module=core         # filter
./bin/migrate status                   # report
./bin/migrate verify                   # recompute checksums
./bin/migrate down --module=core --steps=1   # dev-only, batch rollback
```

In production, migrations run at server boot before HTTP starts. Container entrypoint may run `migrate up` explicitly for staged deployment.

## 14. Error Handling

### Layered taxonomy

| Layer | Type | Contents |
|---|---|---|
| Repository | `repo.ErrNotFound`, `repo.ErrConflict` | Wraps pgx errors |
| Service | `service.ErrValidation`, `service.ErrNotAllowed` | Business rules |
| Handler | `apierror.APIError` | HTTP code + message + fields |

Errors flow up via `fmt.Errorf("...: %w", inner)` wrapping. The handler's `apierror.Write(w, r, err)` introspects with `errors.As` to find the appropriate `APIError`; if none, it returns 500 with the original logged but not exposed.

### `APIError` struct

```go
type APIError struct {
    Status  int
    Code    string
    Message string
    Fields  map[string][]string
    Cause   error  // logged, not exposed
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }
func (e *APIError) Unwrap() error { return e.Cause }

// Constructors
func NotFound(msg string) *APIError                    { ... }
func Forbidden(code string) *APIError                   { ... }
func Unauthenticated() *APIError                        { ... }
func Validation(msg string, fields ValidationFields) *APIError { ... }
func Conflict(msg string) *APIError                     { ... }
func Internal(cause error) *APIError                    { ... }
func FromValidator(err error) *APIError                 { /* translate validator.ValidationErrors */ }
```

### Panic recovery

`chi/middleware.Recoverer` is replaced with a custom recoverer that logs with stack + request_id and writes `INTERNAL_ERROR` 500 without exposing internals.

### Logging conventions

Use `slog` with context. Request middleware injects `request_id` and `user_id` into context; `slog.InfoContext` / `slog.ErrorContext` automatically include them.

```go
slog.InfoContext(ctx, "user created",
    "user_id", newUser.ID,
    "username", newUser.Username,
)

slog.ErrorContext(ctx, "create user failed",
    "err", err,
    "input_username", req.Username,
)
```

In production, slog emits JSON. In dev, a `tint` handler prints colored.

## 15. Testing Strategy

### Pyramid

- ~60% unit tests on service layer with fakes/stubs.
- ~30% integration tests with real Postgres via testcontainers.
- ~10% E2E with Playwright through the Go binary.

### Unit tests

- Table-driven via `for _, tt := range tests`.
- Service layer takes interfaces as dependencies; test injects fake structs (NOT gomock — preference for hand-written fakes to keep test code readable).
- No DB access; no HTTP.

### Integration tests

- Build tag `integration` to keep them out of fast suite.
- `testcontainers-go` spins Postgres once per package.
- App built and exercised via `httptest`-equivalent or full http server.
- Each test runs in a transaction that rolls back at teardown, OR in a fresh schema (faster for parallelism).

### E2E tests

- Single binary built and started against test Postgres.
- Playwright tests:
  - Login flow (success, lock-out, password reset)
  - User CRUD (admin can; non-admin cannot)
  - Logout invalidates session
  - Menu visibility matches permissions

### Coverage targets

| Layer | Target |
|---|---|
| Service | ≥ 80% |
| Handler | ≥ 70% |
| Repository | ~50% (covered transitively by integration) |
| `modulekit`, `platform/*` | ≥ 85% |

### CI

GitHub Actions (or equivalent):

```
test-go:
  - go vet ./...
  - go test -race ./...
  - go test -tags=integration ./...
test-fe:
  - npm ci
  - npm run typecheck
  - npm run lint
  - npm run test
e2e:
  - build binary, start container, run playwright
build:
  - go build -o bin/server ./cmd/server
  - docker build
```

## 16. Open Questions for Implementation Phase

These are non-blocking for spec approval but will need small decisions during implementation:

1. **Initial group ↔ permission grants beyond the bypass.** The `core.superadmin` group bypasses all permission checks. The `core.admin` group needs some explicit grants (e.g., `core.user.*`, `core.group.*`). The implementation plan will populate `core_group_permissions` for `core.admin` at boot — exact list will be finalized then.
2. **Partition creation cadence.** MVP runs an on-boot helper that ensures `current + next two months` partitions exist for `core_audit_log`. The implementation plan will decide whether a weekly background routine is also needed or boot-time is sufficient.
3. **Settings cache invalidation mechanism.** Spec leans `LISTEN/NOTIFY`, but the implementation plan may opt for a simpler TTL-based refresh if pubsub overhead is undesirable for MVP.
4. **i18n stub.** Hardcoded `id` labels are in scope. Whether to wrap them in a thin `t()` no-op function from day one (cheap insurance for future i18n) is decided at implementation time.
5. **Frontend visual polish.** Layout zones and component selection are in scope; visual styling (color palette, spacing scale) is iterable post-MVP and not fixed by this spec.

## 17. Risks & Mitigations

| Risk | Mitigation |
|---|---|
| Permission resolution N+1 at request time | Cache in session in-memory; invalidate only on group/perm/user changes |
| Audit log growth uncontrolled | Monthly partitions + retention setting + drop-old job |
| Migration history corruption | Checksum verification at boot; abort on mismatch |
| Concurrent migration runs | DB advisory lock during migrate phase |
| Module name collision | Unique constraint on `core_modules.name`; registry rejects duplicates |
| Session cookie theft (XSS) | HttpOnly cookie; no token visible to JS |
| CSRF | SameSite=Lax + state-changing endpoints require POST/PATCH/DELETE; consider explicit token if extending to cross-site flows |
| Cycle in group implications | Recursive CTE pre-check before insert |
| Loss of last superadmin | Application-level check before removing last member of `core.superadmin` |

## 18. Appendix: References Studied

- Odoo 19.0 `addons/base/models/ir_module.py` — module manifest, state machine, dependency resolution
- Odoo 19.0 `addons/base/models/res_users.py` — User ↔ Partner pattern, password hashing, session derivation
- Odoo 19.0 `addons/base/models/res_groups.py` — group implication graph
- Odoo 19.0 `addons/base/models/ir_ui_menu.py` — menu tree, action linking
- Odoo 19.0 `addons/base/models/ir_rule.py` — record-level rules (explicitly NOT adopted in MVP)
- Odoo 19.0 `addons/base/models/ir_config_parameter.py` — key/value settings
