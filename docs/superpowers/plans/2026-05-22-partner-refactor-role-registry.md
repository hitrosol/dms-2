# Phase 1 v2 — Partner Refactor + Role Registry Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Clean-slate redesign Phase 1 schema. Rename `core_persons` → `core_partner` (umbrella with `kind` ENUM person/organization), add `core_partner_bank_account` (1:N), add Role Registry to modulekit, retrofit 4-column audit (`created_at/by`, `updated_at/by`) to all entity tables via Postgres trigger reading `app.current_user_id` session var, rename all tables to singular.

**Architecture:** Single migration `0001_init.up.sql` rewrite (no transition — DB is dropped & re-init; data is 1 seed admin auto-regenerated). Partner package replaces person. Role Registry = optional interface `modulekit.PartnerRoleProvider`; core `partner.RoleService` enumerates via type assertion + parallel goroutines. Middleware acquires conn, sets session var, stores conn in request context for repos.

**Tech Stack:** Go 1.22+, chi v5, pgx v5, slog, bcrypt, go-playground/validator, testify, testcontainers-go; React 18 + TS + Vite + Tailwind + TanStack Query + react-hook-form + zod.

**Reference:** spec at `docs/superpowers/specs/2026-05-22-partner-refactor-role-registry-design.md` — Section 4 has complete final schema, Section 6 has role registry interface, Section 7 has API surface.

---

## File Structure

### Created
```
internal/platform/modulekit/role.go                          # RoleSpec + PartnerRoleProvider interface
internal/platform/modulekit/role_test.go
internal/modules/core/partner/model.go                       # Partner + BankAccount + inputs
internal/modules/core/partner/repository.go                  # Partner + Bank CRUD
internal/modules/core/partner/repository_int_test.go
internal/modules/core/partner/service.go                     # Kind validation
internal/modules/core/partner/service_test.go
internal/modules/core/partner/role_service.go                # Enumerate roles paralel
internal/modules/core/partner/role_service_test.go
internal/modules/core/partner/handler.go                     # REST endpoints
internal/platform/httpserver/middleware/user_context.go      # SetUserContextVar
internal/platform/httpserver/middleware/user_context_int_test.go
web/src/features/core/partners/{List,Detail,Form,BankAccountList,BankAccountForm,RolePanel,types,api,route}.tsx/ts
web/src/api/partners.ts
web/tests/e2e/partner.spec.ts
```

### Modified
```
internal/modules/core/migrations/0001_init.{up,down}.sql     # Full rewrite to final schema
internal/modules/core/module.go                              # person → partner
internal/modules/core/{permission,menu}_catalog.go           # core.person.* → core.partner.*
internal/modules/core/{user,session,group,permission,menu,setting,audit}/*.go
                                                              # Plural → singular table refs
cmd/server/main.go                                           # Wire SetUserContextVar
cmd/seed/main.go                                             # person → partner
internal/platform/modulekit/{registry,deps}.go               # CollectRoleProviders helper
```

### Deleted
```
internal/modules/core/person/                                # Replaced by partner/
web/src/features/core/persons/                               # → renamed to partners/
web/src/api/persons.ts                                       # → renamed to partners.ts
```

---

## Phase A — Database Schema (Tasks 1-3)

### Task 1: Rewrite `0001_init.up.sql` to final schema

**Files:**
- Modify (full rewrite): `internal/modules/core/migrations/0001_init.up.sql`

The complete schema is specified in **spec Section 4**. Copy that SQL verbatim into the migration file, with sections in this order (FK ordering matters):

1. Extensions: `CREATE EXTENSION IF NOT EXISTS citext`
2. ENUM: `CREATE TYPE partner_kind AS ENUM ('person', 'organization')`
3. Trigger function: `CREATE FUNCTION set_audit_columns() ...`
4. `core_partner` (audit columns created without FK; FKs added after `core_user` exists)
5. `core_partner_bank_account` (same — FK added later)
6. `core_user` (FK to `core_partner`)
7. `ALTER TABLE core_partner ADD CONSTRAINT ... FOREIGN KEY (created_by/updated_by) REFERENCES core_user(id)`
8. `ALTER TABLE core_partner_bank_account ADD CONSTRAINT ... ` (same)
9. Trigger `core_user_partner_must_be_person()` + attach
10. `core_session`
11. `core_group`, `core_user_group`, `core_group_implication`
12. `core_module`
13. `core_permission`, `core_group_permission`
14. `core_menu`, `core_menu_group`, `core_menu_permission`
15. `core_setting`
16. `core_audit_log` (partitioned by month)
17. Attach `set_audit_columns()` trigger to 8 entity tables (partner, partner_bank_account, user, group, permission, menu, setting, module)

- [ ] **Step 1: Backup current file**

```bash
git mv internal/modules/core/migrations/0001_init.up.sql internal/modules/core/migrations/0001_init.up.sql.v1.bak
```

- [ ] **Step 2: Write new `0001_init.up.sql`** copying SQL from spec Section 4. Important details:

- `core_partner.email` use `CITEXT` (matches v1 pattern for case-insensitive)
- `core_partner.lang` & `core_partner.timezone` use `NOT NULL DEFAULT 'id'` and `NOT NULL DEFAULT 'Asia/Jakarta'` (matches v1 behavior)
- `core_partner.country_code` default `'ID'`
- Audit indexes match v1: `idx_core_audit_user_time` on `(user_id, occurred_at DESC)`, `idx_core_audit_module_action` on `(module, action, occurred_at DESC)`, `idx_core_audit_resource` on `(resource_type, resource_id)`
- Setting table keeps v1 shape: `value_type VARCHAR(20)` with CHECK, `is_public BOOLEAN`

- [ ] **Step 3: Rewrite `0001_init.down.sql`** — drop in reverse order with CASCADE for tables that have inbound FKs (`core_partner`, `core_user`, `core_group`, `core_module`, `core_permission`, `core_menu`, `core_audit_log`). Drop ENUM type `partner_kind` and functions `set_audit_columns`, `core_user_partner_must_be_person` at the end.

- [ ] **Step 4: Delete the backup**

```bash
git rm internal/modules/core/migrations/0001_init.up.sql.v1.bak
```

- [ ] **Step 5: Compile (Go embed picks up new SQL)**

```bash
go build ./internal/modules/core/migrations/...
```
Expected: PASS (SQL is embedded as string; no Go ref to old table names yet — those break in Phase D).

- [ ] **Step 6: Commit**

```bash
git add internal/modules/core/migrations/
git commit -m "feat(db): rewrite 0001_init to v2 schema (singular, partner umbrella, audit trigger)"
```

---

### Task 2: Integration test — migration up/down/up idempotent

**Files:**
- Create: `internal/modules/core/migrations/migrations_int_test.go`
- Modify (if `RunMigrationsDown` not yet exists): `internal/platform/modulekit/migrate.go`

- [ ] **Step 1: Write the test**

```go
//go:build integration

package migrations_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	coremod "dms-2/internal/modules/core"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/modulekit"
)

func TestMigrationUpDownUp(t *testing.T) {
	ctx := context.Background()
	pool := db.StartTestcontainer(t, ctx)

	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(coremod.New()))

	require.NoError(t, modulekit.RunMigrations(ctx, pool, reg))

	expectedTables := []string{
		"core_partner", "core_partner_bank_account",
		"core_user", "core_session",
		"core_group", "core_user_group", "core_group_implication",
		"core_permission", "core_group_permission",
		"core_menu", "core_menu_group", "core_menu_permission",
		"core_setting", "core_module", "core_audit_log",
	}
	for _, table := range expectedTables {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT FROM pg_tables WHERE tablename=$1)`, table,
		).Scan(&exists))
		require.True(t, exists, "table %s missing", table)
	}

	require.NoError(t, modulekit.RunMigrationsDown(ctx, pool, reg))
	var count int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM pg_tables WHERE tablename LIKE 'core\_%' ESCAPE '\'`,
	).Scan(&count))
	require.Equal(t, 0, count)

	require.NoError(t, modulekit.RunMigrations(ctx, pool, reg))
}
```

- [ ] **Step 2: Add `RunMigrationsDown` helper if missing**

Check existence first: `grep -n "RunMigrationsDown" internal/platform/modulekit/`. If not present, add to `migrate.go`:

```go
func RunMigrationsDown(ctx context.Context, pool *pgxpool.Pool, reg *Registry) error {
	mods := reg.All()
	for i := len(mods) - 1; i >= 0; i-- {
		mod := mods[i]
		entries, err := fs.ReadDir(mod.Migrations(), "migrations")
		if err != nil { return err }
		// Sort descending
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".down.sql") { names = append(names, e.Name()) }
		}
		sort.Sort(sort.Reverse(sort.StringSlice(names)))
		for _, name := range names {
			content, err := fs.ReadFile(mod.Migrations(), "migrations/"+name)
			if err != nil { return err }
			if _, err := pool.Exec(ctx, string(content)); err != nil {
				return fmt.Errorf("down %s/%s: %w", mod.Name(), name, err)
			}
		}
	}
	return nil
}
```

- [ ] **Step 3: Run test**

```bash
go test -tags=integration -run TestMigrationUpDownUp ./internal/modules/core/migrations/...
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/core/migrations/migrations_int_test.go internal/platform/modulekit/migrate.go
git commit -m "test(db): migration up/down/up idempotent + RunMigrationsDown helper"
```

---

### Task 3: Integration tests — CHECK constraints, triggers, audit fill

**Files:**
- Create: `internal/modules/core/migrations/constraints_int_test.go`

- [ ] **Step 1: Write 4 tests covering:**

  1. **`TestPartnerKindConstraints`** — INSERT person with `legal_form` set → error contains `partner_kind_person_fields`. INSERT org with `gender` set → error contains `partner_kind_org_fields`. Valid person + valid org INSERT succeed.
  2. **`TestUserPartnerMustBePersonTrigger`** — INSERT user with org partner_id → error contains "kind=person". INSERT user with person partner_id → success.
  3. **`TestAuditColumnsAutoFillViaSessionVar`** — Acquire conn, `SET LOCAL app.current_user_id = <userID>`, INSERT partner in same tx, assert `created_by` and `updated_by` equal `userID`. Without setting var, assert `created_by` IS NULL.
  4. **`TestBankAccountUniqueDefault`** — Two `is_default=true` rows for same partner → second INSERT errors with `uq_core_partner_bank_account_default`.

Use a shared `setupSchema(t)` helper that boots a testcontainer + runs migrations.

```go
//go:build integration

package migrations_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coremod "dms-2/internal/modules/core"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/modulekit"
)

func setupSchema(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	pool := db.StartTestcontainer(t, ctx)
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(coremod.New()))
	require.NoError(t, modulekit.RunMigrations(ctx, pool, reg))
	return pool
}

func TestPartnerKindConstraints(t *testing.T) {
	ctx := context.Background()
	pool := setupSchema(t, ctx)

	_, err := pool.Exec(ctx,
		`INSERT INTO core_partner (kind, name, legal_form) VALUES ('person', 'Budi', 'PT')`)
	require.Error(t, err); assert.Contains(t, err.Error(), "partner_kind_person_fields")

	_, err = pool.Exec(ctx,
		`INSERT INTO core_partner (kind, name, gender) VALUES ('organization', 'PT', 'male')`)
	require.Error(t, err); assert.Contains(t, err.Error(), "partner_kind_org_fields")

	_, err = pool.Exec(ctx, `INSERT INTO core_partner (kind, name, gender, birth_date) VALUES ('person', 'Budi', 'male', '1985-03-15')`)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `INSERT INTO core_partner (kind, name, legal_form) VALUES ('organization', 'PT Maju', 'PT')`)
	require.NoError(t, err)
}

func TestUserPartnerMustBePersonTrigger(t *testing.T) {
	ctx := context.Background()
	pool := setupSchema(t, ctx)

	var orgID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name, legal_form) VALUES ('organization', 'PT Maju', 'PT') RETURNING id`,
	).Scan(&orgID))

	_, err := pool.Exec(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash) VALUES ($1, 'u', 'h')`, orgID)
	require.Error(t, err); assert.Contains(t, err.Error(), "kind=person")

	var personID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Budi') RETURNING id`).Scan(&personID))
	_, err = pool.Exec(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash) VALUES ($1, 'budi', 'h')`, personID)
	require.NoError(t, err)
}

func TestAuditColumnsAutoFillViaSessionVar(t *testing.T) {
	ctx := context.Background()
	pool := setupSchema(t, ctx)

	var pid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Anon') RETURNING id`).Scan(&pid))
	var uid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash) VALUES ($1, 'actor', 'h') RETURNING id`, pid).Scan(&uid))

	conn, err := pool.Acquire(ctx); require.NoError(t, err); defer conn.Release()
	tx, err := conn.Begin(ctx); require.NoError(t, err); defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `SET LOCAL app.current_user_id = '`+strconv.FormatInt(uid, 10)+`'`)
	require.NoError(t, err)

	var newID int64
	require.NoError(t, tx.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'New') RETURNING id`).Scan(&newID))

	var cb, ub *int64
	require.NoError(t, tx.QueryRow(ctx,
		`SELECT created_by, updated_by FROM core_partner WHERE id=$1`, newID).Scan(&cb, &ub))
	require.NotNil(t, cb); assert.Equal(t, uid, *cb)
	require.NotNil(t, ub); assert.Equal(t, uid, *ub)
}

func TestBankAccountUniqueDefault(t *testing.T) {
	ctx := context.Background()
	pool := setupSchema(t, ctx)

	var pid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Budi') RETURNING id`).Scan(&pid))

	_, err := pool.Exec(ctx,
		`INSERT INTO core_partner_bank_account (partner_id, bank_name, account_no, holder_name, is_default)
		 VALUES ($1, 'BCA', '111', 'Budi', true)`, pid)
	require.NoError(t, err)

	_, err = pool.Exec(ctx,
		`INSERT INTO core_partner_bank_account (partner_id, bank_name, account_no, holder_name, is_default)
		 VALUES ($1, 'Mandiri', '222', 'Budi', true)`, pid)
	require.Error(t, err); assert.Contains(t, err.Error(), "uq_core_partner_bank_account_default")
}
```

- [ ] **Step 2: Run**

```bash
go test -tags=integration ./internal/modules/core/migrations/...
```
Expected: 5 tests PASS (4 new + 1 from Task 2).

- [ ] **Step 3: Commit**

```bash
git add internal/modules/core/migrations/constraints_int_test.go
git commit -m "test(db): CHECK constraints, kind=person trigger, audit auto-fill, bank unique default"
```

---

## Phase B — Modulekit Role Registry (Tasks 4-5)

### Task 4: Add `RoleSpec` + `PartnerRoleProvider` + `CollectRoleProviders`

**Files:**
- Create: `internal/platform/modulekit/role.go`
- Modify: `internal/platform/modulekit/registry.go`

- [ ] **Step 1: Write `role.go`**

```go
package modulekit

import "context"

type RoleSpec struct {
	Code        string
	Label       string
	Description string
	PartnerKind string // "person", "organization", or "" for either
	ProfileURL  string // pattern with {partner_id}
	Icon        string
}

// PartnerRoleProvider is OPTIONAL — modules with roles implement, others skip.
// Type-asserted at use (not added to Module interface).
type PartnerRoleProvider interface {
	Roles() []RoleSpec
	RolesForPartner(ctx context.Context, partnerID int64) ([]string, error)
}
```

- [ ] **Step 2: Append `CollectRoleProviders` helper to `registry.go`**

```go
type RoleProviderEntry struct {
	Module   Module
	Provider PartnerRoleProvider
	Specs    map[string]RoleSpec // keyed by spec.Code for O(1) lookup
}

func (r *Registry) CollectRoleProviders() []RoleProviderEntry {
	var out []RoleProviderEntry
	for _, mod := range r.All() {
		prov, ok := mod.(PartnerRoleProvider)
		if !ok { continue }
		specs := map[string]RoleSpec{}
		for _, s := range prov.Roles() { specs[s.Code] = s }
		out = append(out, RoleProviderEntry{Module: mod, Provider: prov, Specs: specs})
	}
	return out
}
```

- [ ] **Step 3: Compile**

```bash
go build ./internal/platform/modulekit/
```

- [ ] **Step 4: Commit**

```bash
git add internal/platform/modulekit/role.go internal/platform/modulekit/registry.go
git commit -m "feat(modulekit): RoleSpec + PartnerRoleProvider + Registry.CollectRoleProviders"
```

---

### Task 5: Test role registry with fake modules

**Files:**
- Create: `internal/platform/modulekit/role_test.go`

- [ ] **Step 1: Write tests with fake modules implementing both `Module` and `PartnerRoleProvider`**

```go
package modulekit_test

import (
	"context"
	"io/fs"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/platform/modulekit"
)

type fakeMod struct{ name string }
func (f *fakeMod) Name() string                           { return f.name }
func (f *fakeMod) Version() string                        { return "1.0.0" }
func (f *fakeMod) DependsOn() []string                    { return nil }
func (f *fakeMod) Migrations() fs.FS                      { return nil }
func (f *fakeMod) Permissions() []modulekit.Permission    { return nil }
func (f *fakeMod) MenuItems() []modulekit.MenuItem        { return nil }
func (f *fakeMod) Settings() []modulekit.SettingDefault   { return nil }
func (f *fakeMod) Boot(ctx context.Context, _ modulekit.Deps) error { return nil }
func (f *fakeMod) MountRoutes(_ chi.Router)               {}

type fakeRoleMod struct {
	*fakeMod
	roles    []modulekit.RoleSpec
	attached map[int64][]string
}
func (f *fakeRoleMod) Roles() []modulekit.RoleSpec { return f.roles }
func (f *fakeRoleMod) RolesForPartner(_ context.Context, id int64) ([]string, error) {
	return f.attached[id], nil
}

func TestCollectRoleProviders_FiltersByInterface(t *testing.T) {
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(&fakeMod{name: "plain"}))
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "hris"},
		roles:   []modulekit.RoleSpec{{Code: "hris.employee", Label: "Karyawan"}},
	}))

	entries := reg.CollectRoleProviders()
	require.Len(t, entries, 1)
	assert.Equal(t, "hris", entries[0].Module.Name())
	assert.Contains(t, entries[0].Specs, "hris.employee")
}

func TestCollectRoleProviders_Empty(t *testing.T) {
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(&fakeMod{name: "plain"}))
	assert.Empty(t, reg.CollectRoleProviders())
}
```

- [ ] **Step 2: Run**

```bash
go test ./internal/platform/modulekit/...
```
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add internal/platform/modulekit/role_test.go
git commit -m "test(modulekit): CollectRoleProviders filters by interface"
```

---

## Phase C — Partner Go Package (Tasks 6-10)

### Task 6: Delete `person/` & scaffold `partner/` with model

**Files:**
- Delete: `internal/modules/core/person/`
- Create: `internal/modules/core/partner/model.go`

- [ ] **Step 1: Remove person package**

```bash
git rm -r internal/modules/core/person/
```
Project will not compile until Phase F (Task 14). That's expected.

- [ ] **Step 2: Create `partner/model.go`**

```go
package partner

import "time"

type Kind string

const (
	KindPerson       Kind = "person"
	KindOrganization Kind = "organization"
)

type Partner struct {
	ID             int64
	Kind           Kind
	Name           string
	DisplayName    *string
	Email          *string
	Phone          *string
	TaxID          *string
	Website        *string
	Notes          *string
	Active         bool
	AddressLine    *string
	City           *string
	Province       *string
	PostalCode     *string
	CountryCode    *string
	Gender         *string
	BirthDate      *time.Time
	BirthPlace     *string
	NationalID     *string
	LegalForm      *string
	RegistrationNo *string
	EstablishedAt  *time.Time
	ParentID       *int64
	Lang           string
	Timezone       string
	CreatedAt      time.Time
	CreatedBy      *int64
	UpdatedAt      time.Time
	UpdatedBy      *int64
}

type BankAccount struct {
	ID         int64
	PartnerID  int64
	BankName   string
	AccountNo  string
	HolderName string
	Label      *string
	IsDefault  bool
	Active     bool
	CreatedAt  time.Time
	CreatedBy  *int64
	UpdatedAt  time.Time
	UpdatedBy  *int64
}

type AddressInput struct {
	Line        *string `json:"line"         validate:"omitempty,max=500"`
	City        *string `json:"city"         validate:"omitempty,max=100"`
	Province    *string `json:"province"     validate:"omitempty,max=100"`
	PostalCode  *string `json:"postal_code"  validate:"omitempty,max=20"`
	CountryCode *string `json:"country_code" validate:"omitempty,len=2"`
}

type PersonFieldsInput struct {
	Gender     *string `json:"gender"      validate:"omitempty,oneof=male female other"`
	BirthDate  *string `json:"birth_date"  validate:"omitempty,datetime=2006-01-02"`
	BirthPlace *string `json:"birth_place" validate:"omitempty,max=100"`
	NationalID *string `json:"national_id" validate:"omitempty,len=16,numeric"`
}
func (p *PersonFieldsInput) Empty() bool {
	return p == nil || (p.Gender == nil && p.BirthDate == nil && p.BirthPlace == nil && p.NationalID == nil)
}

type OrgFieldsInput struct {
	LegalForm      *string `json:"legal_form"      validate:"omitempty,max=50"`
	RegistrationNo *string `json:"registration_no" validate:"omitempty,max=100"`
	EstablishedAt  *string `json:"established_at"  validate:"omitempty,datetime=2006-01-02"`
	ParentID       *int64  `json:"parent_id"       validate:"omitempty,gt=0"`
}
func (o *OrgFieldsInput) Empty() bool {
	return o == nil || (o.LegalForm == nil && o.RegistrationNo == nil && o.EstablishedAt == nil && o.ParentID == nil)
}

type CreateInput struct {
	Kind        Kind               `json:"kind"           validate:"required,oneof=person organization"`
	Name        string             `json:"name"           validate:"required,min=2,max=255"`
	DisplayName *string            `json:"display_name"   validate:"omitempty,max=255"`
	Email       *string            `json:"email"          validate:"omitempty,email,max=255"`
	Phone       *string            `json:"phone"          validate:"omitempty,max=50"`
	TaxID       *string            `json:"tax_id"         validate:"omitempty,max=50"`
	Website     *string            `json:"website"        validate:"omitempty,url,max=255"`
	Notes       *string            `json:"notes"`
	Active      *bool              `json:"active"`
	Address     *AddressInput      `json:"address"`
	Person      *PersonFieldsInput `json:"person"`
	Org         *OrgFieldsInput    `json:"organization"`
	Lang        *string            `json:"lang"     validate:"omitempty,oneof=id en"`
	Timezone    *string            `json:"timezone" validate:"omitempty,max=50"`
}

type UpdateInput struct {
	Name        *string            `json:"name"          validate:"omitempty,min=2,max=255"`
	DisplayName *string            `json:"display_name"  validate:"omitempty,max=255"`
	Email       *string            `json:"email"         validate:"omitempty,email,max=255"`
	Phone       *string            `json:"phone"         validate:"omitempty,max=50"`
	TaxID       *string            `json:"tax_id"        validate:"omitempty,max=50"`
	Website     *string            `json:"website"       validate:"omitempty,url,max=255"`
	Notes       *string            `json:"notes"`
	Active      *bool              `json:"active"`
	Address     *AddressInput      `json:"address"`
	Person      *PersonFieldsInput `json:"person"`
	Org         *OrgFieldsInput    `json:"organization"`
	Lang        *string            `json:"lang"     validate:"omitempty,oneof=id en"`
	Timezone    *string            `json:"timezone" validate:"omitempty,max=50"`
}

type BankAccountInput struct {
	BankName   string  `json:"bank_name"   validate:"required,max=100"`
	AccountNo  string  `json:"account_no"  validate:"required,max=50"`
	HolderName string  `json:"holder_name" validate:"required,max=255"`
	Label      *string `json:"label"       validate:"omitempty,max=50"`
	IsDefault  *bool   `json:"is_default"`
}

type ListFilter struct {
	Kind   *Kind
	Search *string
	Active *bool
	Limit  int
	Offset int
}
```

- [ ] **Step 3: Compile partner package**

```bash
go build ./internal/modules/core/partner/
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/core/person internal/modules/core/partner/model.go
git commit -m "feat(partner): delete person, scaffold partner package with model.go"
```

---

### Task 7: Partner repository + integration tests

**Files:**
- Create: `internal/modules/core/partner/repository.go`
- Create: `internal/modules/core/partner/repository_int_test.go`

- [ ] **Step 1: Write `repository.go`** with these methods:

```go
package partner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("partner not found")

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const partnerCols = `id, kind, name, display_name, email, phone, tax_id, website, notes, active,
  address_line, city, province, postal_code, country_code,
  gender, birth_date, birth_place, national_id,
  legal_form, registration_no, established_at, parent_id,
  lang, timezone, created_at, created_by, updated_at, updated_by`

func scan(row pgx.Row) (*Partner, error) {
	var p Partner
	err := row.Scan(
		&p.ID, &p.Kind, &p.Name, &p.DisplayName, &p.Email, &p.Phone, &p.TaxID, &p.Website, &p.Notes, &p.Active,
		&p.AddressLine, &p.City, &p.Province, &p.PostalCode, &p.CountryCode,
		&p.Gender, &p.BirthDate, &p.BirthPlace, &p.NationalID,
		&p.LegalForm, &p.RegistrationNo, &p.EstablishedAt, &p.ParentID,
		&p.Lang, &p.Timezone, &p.CreatedAt, &p.CreatedBy, &p.UpdatedAt, &p.UpdatedBy,
	)
	return &p, err
}

func parseDate(s *string) *time.Time {
	if s == nil || *s == "" { return nil }
	t, err := time.Parse("2006-01-02", *s)
	if err != nil { return nil }
	return &t
}

func (r *Repository) Create(ctx context.Context, in CreateInput) (*Partner, error) {
	var addrLine, city, province, postal, cc *string
	if in.Address != nil {
		addrLine, city, province, postal, cc = in.Address.Line, in.Address.City, in.Address.Province, in.Address.PostalCode, in.Address.CountryCode
	}
	var gender, birthPlace, nationalID *string
	var birthDate *time.Time
	if in.Person != nil {
		gender, birthPlace, nationalID = in.Person.Gender, in.Person.BirthPlace, in.Person.NationalID
		birthDate = parseDate(in.Person.BirthDate)
	}
	var legalForm, regNo *string
	var estab *time.Time
	var parentID *int64
	if in.Org != nil {
		legalForm, regNo, parentID = in.Org.LegalForm, in.Org.RegistrationNo, in.Org.ParentID
		estab = parseDate(in.Org.EstablishedAt)
	}
	row := r.pool.QueryRow(ctx, `
	INSERT INTO core_partner (
		kind, name, display_name, email, phone, tax_id, website, notes, active,
		address_line, city, province, postal_code, country_code,
		gender, birth_date, birth_place, national_id,
		legal_form, registration_no, established_at, parent_id,
		lang, timezone
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,COALESCE($9,true),
		$10,$11,$12,$13,COALESCE($14,'ID'),
		$15,$16,$17,$18,
		$19,$20,$21,$22,
		COALESCE($23,'id'),COALESCE($24,'Asia/Jakarta'))
	RETURNING `+partnerCols,
		in.Kind, in.Name, in.DisplayName, in.Email, in.Phone, in.TaxID, in.Website, in.Notes, in.Active,
		addrLine, city, province, postal, cc,
		gender, birthDate, birthPlace, nationalID,
		legalForm, regNo, estab, parentID,
		in.Lang, in.Timezone)
	return scan(row)
}

func (r *Repository) Get(ctx context.Context, id int64) (*Partner, error) {
	p, err := scan(r.pool.QueryRow(ctx, `SELECT `+partnerCols+` FROM core_partner WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) { return nil, ErrNotFound }
	return p, err
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Partner, error) {
	var sets []string; var args []any; i := 1
	add := func(col string, v any) { sets = append(sets, fmt.Sprintf("%s=$%d", col, i)); args = append(args, v); i++ }
	if in.Name != nil        { add("name", *in.Name) }
	if in.DisplayName != nil { add("display_name", in.DisplayName) }
	if in.Email != nil       { add("email", in.Email) }
	if in.Phone != nil       { add("phone", in.Phone) }
	if in.TaxID != nil       { add("tax_id", in.TaxID) }
	if in.Website != nil     { add("website", in.Website) }
	if in.Notes != nil       { add("notes", in.Notes) }
	if in.Active != nil      { add("active", *in.Active) }
	if in.Address != nil {
		if in.Address.Line != nil        { add("address_line", in.Address.Line) }
		if in.Address.City != nil        { add("city", in.Address.City) }
		if in.Address.Province != nil    { add("province", in.Address.Province) }
		if in.Address.PostalCode != nil  { add("postal_code", in.Address.PostalCode) }
		if in.Address.CountryCode != nil { add("country_code", in.Address.CountryCode) }
	}
	if in.Person != nil {
		if in.Person.Gender != nil     { add("gender", in.Person.Gender) }
		if in.Person.BirthDate != nil  { add("birth_date", parseDate(in.Person.BirthDate)) }
		if in.Person.BirthPlace != nil { add("birth_place", in.Person.BirthPlace) }
		if in.Person.NationalID != nil { add("national_id", in.Person.NationalID) }
	}
	if in.Org != nil {
		if in.Org.LegalForm != nil      { add("legal_form", in.Org.LegalForm) }
		if in.Org.RegistrationNo != nil { add("registration_no", in.Org.RegistrationNo) }
		if in.Org.EstablishedAt != nil  { add("established_at", parseDate(in.Org.EstablishedAt)) }
		if in.Org.ParentID != nil       { add("parent_id", in.Org.ParentID) }
	}
	if in.Lang != nil     { add("lang", *in.Lang) }
	if in.Timezone != nil { add("timezone", *in.Timezone) }
	if len(sets) == 0 { return r.Get(ctx, id) }
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE core_partner SET %s WHERE id=$%d RETURNING %s`, strings.Join(sets, ", "), i, partnerCols)
	p, err := scan(r.pool.QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) { return nil, ErrNotFound }
	return p, err
}

func (r *Repository) Delete(ctx context.Context, id int64, hard bool) error {
	if hard {
		_, err := r.pool.Exec(ctx, `DELETE FROM core_partner WHERE id=$1`, id)
		return err
	}
	_, err := r.pool.Exec(ctx, `UPDATE core_partner SET active=false WHERE id=$1`, id)
	return err
}

func (r *Repository) List(ctx context.Context, f ListFilter) ([]*Partner, error) {
	var conds []string; var args []any; i := 1
	if f.Kind != nil   { conds = append(conds, fmt.Sprintf("kind=$%d", i)); args = append(args, *f.Kind); i++ }
	if f.Active != nil { conds = append(conds, fmt.Sprintf("active=$%d", i)); args = append(args, *f.Active); i++ }
	if f.Search != nil {
		conds = append(conds, fmt.Sprintf("(name ILIKE $%d OR email::text ILIKE $%d OR tax_id ILIKE $%d OR national_id ILIKE $%d)", i, i, i, i))
		args = append(args, "%"+*f.Search+"%"); i++
	}
	where := ""
	if len(conds) > 0 { where = "WHERE " + strings.Join(conds, " AND ") }
	limit := f.Limit; if limit <= 0 { limit = 100 }
	q := fmt.Sprintf(`SELECT %s FROM core_partner %s ORDER BY id DESC LIMIT %d OFFSET %d`, partnerCols, where, limit, f.Offset)
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Partner
	for rows.Next() {
		p, err := scan(rows); if err != nil { return nil, err }
		out = append(out, p)
	}
	return out, rows.Err()
}
```

- [ ] **Step 2: Write integration test**

```go
//go:build integration

package partner_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coremod "dms-2/internal/modules/core"
	"dms-2/internal/modules/core/partner"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/modulekit"
)

func ptr[T any](v T) *T { return &v }

func setupRepo(t *testing.T) *partner.Repository {
	t.Helper()
	ctx := context.Background()
	pool := db.StartTestcontainer(t, ctx)
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(coremod.New()))
	require.NoError(t, modulekit.RunMigrations(ctx, pool, reg))
	return partner.NewRepository(pool)
}

func TestCreatePerson(t *testing.T) {
	repo := setupRepo(t)
	p, err := repo.Create(context.Background(), partner.CreateInput{
		Kind: partner.KindPerson, Name: "Budi", Email: ptr("b@x.com"),
		Person: &partner.PersonFieldsInput{Gender: ptr("male"), BirthDate: ptr("1985-03-15")},
	})
	require.NoError(t, err)
	assert.NotZero(t, p.ID)
	assert.Equal(t, partner.KindPerson, p.Kind)
	assert.Equal(t, "male", *p.Gender)
}

func TestCreateOrg(t *testing.T) {
	repo := setupRepo(t)
	p, err := repo.Create(context.Background(), partner.CreateInput{
		Kind: partner.KindOrganization, Name: "PT Maju",
		Org:  &partner.OrgFieldsInput{LegalForm: ptr("PT")},
	})
	require.NoError(t, err)
	assert.Equal(t, "PT", *p.LegalForm)
}

func TestListFilterKind(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	_, _ = repo.Create(ctx, partner.CreateInput{Kind: partner.KindPerson, Name: "A"})
	_, _ = repo.Create(ctx, partner.CreateInput{Kind: partner.KindPerson, Name: "B"})
	_, _ = repo.Create(ctx, partner.CreateInput{Kind: partner.KindOrganization, Name: "PT X", Org: &partner.OrgFieldsInput{}})

	kp := partner.KindPerson
	list, err := repo.List(ctx, partner.ListFilter{Kind: &kp})
	require.NoError(t, err)
	assert.Len(t, list, 2)
}

func TestUpdatePartial(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	p, _ := repo.Create(ctx, partner.CreateInput{Kind: partner.KindPerson, Name: "Budi"})

	updated, err := repo.Update(ctx, p.ID, partner.UpdateInput{Email: ptr("new@x.com")})
	require.NoError(t, err)
	assert.Equal(t, "new@x.com", *updated.Email)
	assert.Equal(t, "Budi", updated.Name) // unchanged
}
```

- [ ] **Step 3: Run**

```bash
go test -tags=integration ./internal/modules/core/partner/...
```
Expected: 4 tests PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/modules/core/partner/repository.go internal/modules/core/partner/repository_int_test.go
git commit -m "feat(partner): repository CRUD + integration tests"
```

---

### Task 8: Bank account repository + atomic SetDefault

**Files:**
- Modify: `internal/modules/core/partner/repository.go`
- Modify: `internal/modules/core/partner/repository_int_test.go`

- [ ] **Step 1: Append bank account methods to `repository.go`**

```go
const bankCols = `id, partner_id, bank_name, account_no, holder_name, label, is_default, active,
  created_at, created_by, updated_at, updated_by`

func scanBank(row pgx.Row) (*BankAccount, error) {
	var b BankAccount
	err := row.Scan(&b.ID, &b.PartnerID, &b.BankName, &b.AccountNo, &b.HolderName, &b.Label,
		&b.IsDefault, &b.Active, &b.CreatedAt, &b.CreatedBy, &b.UpdatedAt, &b.UpdatedBy)
	return &b, err
}

func (r *Repository) CreateBankAccount(ctx context.Context, partnerID int64, in BankAccountInput) (*BankAccount, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil { return nil, err }
	defer tx.Rollback(ctx)

	if in.IsDefault != nil && *in.IsDefault {
		_, err := tx.Exec(ctx,
			`UPDATE core_partner_bank_account SET is_default=false WHERE partner_id=$1 AND is_default AND active`,
			partnerID)
		if err != nil { return nil, err }
	}
	b, err := scanBank(tx.QueryRow(ctx, `
		INSERT INTO core_partner_bank_account (partner_id, bank_name, account_no, holder_name, label, is_default)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6, false)) RETURNING `+bankCols,
		partnerID, in.BankName, in.AccountNo, in.HolderName, in.Label, in.IsDefault))
	if err != nil { return nil, err }
	return b, tx.Commit(ctx)
}

func (r *Repository) ListBankAccounts(ctx context.Context, partnerID int64) ([]*BankAccount, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+bankCols+` FROM core_partner_bank_account WHERE partner_id=$1
		 ORDER BY is_default DESC, created_at DESC`, partnerID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*BankAccount
	for rows.Next() {
		b, err := scanBank(rows); if err != nil { return nil, err }
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *Repository) GetBankAccount(ctx context.Context, partnerID, bankID int64) (*BankAccount, error) {
	b, err := scanBank(r.pool.QueryRow(ctx,
		`SELECT `+bankCols+` FROM core_partner_bank_account WHERE id=$1 AND partner_id=$2`,
		bankID, partnerID))
	if errors.Is(err, pgx.ErrNoRows) { return nil, ErrNotFound }
	return b, err
}

func (r *Repository) UpdateBankAccount(ctx context.Context, partnerID, bankID int64, in BankAccountInput) (*BankAccount, error) {
	b, err := scanBank(r.pool.QueryRow(ctx, `
		UPDATE core_partner_bank_account
		SET bank_name=$1, account_no=$2, holder_name=$3, label=$4
		WHERE id=$5 AND partner_id=$6 RETURNING `+bankCols,
		in.BankName, in.AccountNo, in.HolderName, in.Label, bankID, partnerID))
	if errors.Is(err, pgx.ErrNoRows) { return nil, ErrNotFound }
	return b, err
}

func (r *Repository) DeleteBankAccount(ctx context.Context, partnerID, bankID int64, hard bool) error {
	if hard {
		_, err := r.pool.Exec(ctx, `DELETE FROM core_partner_bank_account WHERE id=$1 AND partner_id=$2`, bankID, partnerID)
		return err
	}
	_, err := r.pool.Exec(ctx, `UPDATE core_partner_bank_account SET active=false WHERE id=$1 AND partner_id=$2`, bankID, partnerID)
	return err
}

func (r *Repository) SetDefaultBankAccount(ctx context.Context, partnerID, bankID int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil { return err }
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		`UPDATE core_partner_bank_account SET is_default=false
		 WHERE partner_id=$1 AND id<>$2 AND is_default AND active`,
		partnerID, bankID)
	if err != nil { return err }

	cmd, err := tx.Exec(ctx,
		`UPDATE core_partner_bank_account SET is_default=true
		 WHERE id=$1 AND partner_id=$2 AND active`,
		bankID, partnerID)
	if err != nil { return err }
	if cmd.RowsAffected() == 0 { return ErrNotFound }
	return tx.Commit(ctx)
}
```

- [ ] **Step 2: Append integration test**

```go
func TestBankAccountAtomicDefaultSwitch(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	p, _ := repo.Create(ctx, partner.CreateInput{Kind: partner.KindPerson, Name: "Budi"})

	b1, err := repo.CreateBankAccount(ctx, p.ID, partner.BankAccountInput{
		BankName: "BCA", AccountNo: "111", HolderName: "Budi", IsDefault: ptr(true),
	})
	require.NoError(t, err); assert.True(t, b1.IsDefault)

	b2, err := repo.CreateBankAccount(ctx, p.ID, partner.BankAccountInput{
		BankName: "Mandiri", AccountNo: "222", HolderName: "Budi",
	})
	require.NoError(t, err); assert.False(t, b2.IsDefault)

	require.NoError(t, repo.SetDefaultBankAccount(ctx, p.ID, b2.ID))

	list, _ := repo.ListBankAccounts(ctx, p.ID)
	require.Len(t, list, 2)
	defaults := 0
	for _, b := range list {
		if b.IsDefault { defaults++ }
		if b.ID == b2.ID { assert.True(t, b.IsDefault) }
		if b.ID == b1.ID { assert.False(t, b.IsDefault) }
	}
	assert.Equal(t, 1, defaults)
}
```

- [ ] **Step 3: Run + commit**

```bash
go test -tags=integration ./internal/modules/core/partner/...
git add internal/modules/core/partner/repository.go internal/modules/core/partner/repository_int_test.go
git commit -m "feat(partner): BankAccount CRUD + atomic SetDefault transaction"
```

---

### Task 9: Service + RoleService

**Files:**
- Create: `internal/modules/core/partner/service.go`
- Create: `internal/modules/core/partner/service_test.go`
- Create: `internal/modules/core/partner/role_service.go`
- Create: `internal/modules/core/partner/role_service_test.go`

- [ ] **Step 1: `service.go`**

```go
package partner

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"
)

type Service struct {
	repo     *Repository
	validate *validator.Validate
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo, validate: validator.New(validator.WithRequiredStructEnabled())}
}

var ErrKindMismatch = errors.New("kind/fields mismatch")

func ValidateKindFields(kind Kind, person *PersonFieldsInput, org *OrgFieldsInput) error {
	if kind == KindPerson && !org.Empty() {
		return fmt.Errorf("%w: kind=person but organization fields supplied", ErrKindMismatch)
	}
	if kind == KindOrganization && !person.Empty() {
		return fmt.Errorf("%w: kind=organization but person fields supplied", ErrKindMismatch)
	}
	return nil
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*Partner, error) {
	if err := s.validate.Struct(&in); err != nil { return nil, fmt.Errorf("validate: %w", err) }
	if err := ValidateKindFields(in.Kind, in.Person, in.Org); err != nil { return nil, err }
	return s.repo.Create(ctx, in)
}

func (s *Service) Get(ctx context.Context, id int64) (*Partner, error) { return s.repo.Get(ctx, id) }

func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (*Partner, error) {
	if err := s.validate.Struct(&in); err != nil { return nil, fmt.Errorf("validate: %w", err) }
	existing, err := s.repo.Get(ctx, id)
	if err != nil { return nil, err }
	if err := ValidateKindFields(existing.Kind, in.Person, in.Org); err != nil { return nil, err }
	return s.repo.Update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64, hard bool) error { return s.repo.Delete(ctx, id, hard) }
func (s *Service) List(ctx context.Context, f ListFilter) ([]*Partner, error) { return s.repo.List(ctx, f) }

// Bank
func (s *Service) CreateBankAccount(ctx context.Context, partnerID int64, in BankAccountInput) (*BankAccount, error) {
	if err := s.validate.Struct(&in); err != nil { return nil, fmt.Errorf("validate: %w", err) }
	return s.repo.CreateBankAccount(ctx, partnerID, in)
}
func (s *Service) ListBankAccounts(ctx context.Context, partnerID int64) ([]*BankAccount, error) {
	return s.repo.ListBankAccounts(ctx, partnerID)
}
func (s *Service) UpdateBankAccount(ctx context.Context, partnerID, bankID int64, in BankAccountInput) (*BankAccount, error) {
	if err := s.validate.Struct(&in); err != nil { return nil, fmt.Errorf("validate: %w", err) }
	return s.repo.UpdateBankAccount(ctx, partnerID, bankID, in)
}
func (s *Service) DeleteBankAccount(ctx context.Context, partnerID, bankID int64, hard bool) error {
	return s.repo.DeleteBankAccount(ctx, partnerID, bankID, hard)
}
func (s *Service) SetDefaultBankAccount(ctx context.Context, partnerID, bankID int64) error {
	return s.repo.SetDefaultBankAccount(ctx, partnerID, bankID)
}
```

- [ ] **Step 2: `service_test.go` (unit, no DB)**

```go
package partner_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"dms-2/internal/modules/core/partner"
)

func TestValidateKindFields_PersonRejectsOrg(t *testing.T) {
	pp := func(s string) *string { return &s }
	err := partner.ValidateKindFields(partner.KindPerson, nil, &partner.OrgFieldsInput{LegalForm: pp("PT")})
	assert.ErrorIs(t, err, partner.ErrKindMismatch)
}

func TestValidateKindFields_OrgRejectsPerson(t *testing.T) {
	pp := func(s string) *string { return &s }
	err := partner.ValidateKindFields(partner.KindOrganization, &partner.PersonFieldsInput{Gender: pp("male")}, nil)
	assert.ErrorIs(t, err, partner.ErrKindMismatch)
}

func TestValidateKindFields_PersonValid(t *testing.T) {
	pp := func(s string) *string { return &s }
	err := partner.ValidateKindFields(partner.KindPerson, &partner.PersonFieldsInput{Gender: pp("male")}, nil)
	assert.NoError(t, err)
}
```

- [ ] **Step 3: `role_service.go`**

```go
package partner

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"dms-2/internal/platform/modulekit"
)

type AttachedRole struct {
	Code       string `json:"code"`
	Label      string `json:"label"`
	ProfileURL string `json:"profile_url"`
	Icon       string `json:"icon"`
}

type RoleService struct{ registry *modulekit.Registry }

func NewRoleService(reg *modulekit.Registry) *RoleService { return &RoleService{registry: reg} }

func (s *RoleService) AttachedRoles(ctx context.Context, partnerID int64) ([]AttachedRole, error) {
	providers := s.registry.CollectRoleProviders()
	type result struct {
		entry modulekit.RoleProviderEntry
		codes []string
		err   error
	}
	results := make([]result, len(providers))

	var wg sync.WaitGroup
	for i, e := range providers {
		wg.Add(1)
		go func(i int, e modulekit.RoleProviderEntry) {
			defer wg.Done()
			codes, err := e.Provider.RolesForPartner(ctx, partnerID)
			results[i] = result{e, codes, err}
		}(i, e)
	}
	wg.Wait()

	var out []AttachedRole
	for _, r := range results {
		if r.err != nil {
			slog.ErrorContext(ctx, "RolesForPartner failed",
				"module", r.entry.Module.Name(), "error", r.err)
			continue
		}
		for _, code := range r.codes {
			spec, ok := r.entry.Specs[code]
			if !ok { continue }
			out = append(out, AttachedRole{
				Code: code, Label: spec.Label, Icon: spec.Icon,
				ProfileURL: strings.ReplaceAll(spec.ProfileURL,
					"{partner_id}", strconv.FormatInt(partnerID, 10)),
			})
		}
	}
	return out, nil
}
```

- [ ] **Step 4: `role_service_test.go`** — reuse `fakeMod` + `fakeRoleMod` pattern from Task 5. Add ability to inject error:

```go
package partner_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/partner"
	"dms-2/internal/platform/modulekit"
)

type fakeMod struct{ name string }
func (f *fakeMod) Name() string                           { return f.name }
func (f *fakeMod) Version() string                        { return "1.0.0" }
func (f *fakeMod) DependsOn() []string                    { return nil }
func (f *fakeMod) Migrations() fs.FS                      { return nil }
func (f *fakeMod) Permissions() []modulekit.Permission    { return nil }
func (f *fakeMod) MenuItems() []modulekit.MenuItem        { return nil }
func (f *fakeMod) Settings() []modulekit.SettingDefault   { return nil }
func (f *fakeMod) Boot(_ context.Context, _ modulekit.Deps) error { return nil }
func (f *fakeMod) MountRoutes(_ chi.Router)               {}

type fakeRoleMod struct {
	*fakeMod
	roles    []modulekit.RoleSpec
	attached map[int64][]string
	err      error
}
func (f *fakeRoleMod) Roles() []modulekit.RoleSpec { return f.roles }
func (f *fakeRoleMod) RolesForPartner(_ context.Context, id int64) ([]string, error) {
	if f.err != nil { return nil, f.err }
	return f.attached[id], nil
}

func TestAttachedRoles_MergesAcrossModules(t *testing.T) {
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "erp"},
		roles: []modulekit.RoleSpec{{Code: "erp.customer", Label: "Customer", ProfileURL: "/erp/customer/{partner_id}"}},
		attached: map[int64][]string{42: {"erp.customer"}},
	}))
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "rme"},
		roles: []modulekit.RoleSpec{{Code: "rme.patient", Label: "Pasien", ProfileURL: "/rme/patient/{partner_id}"}},
		attached: map[int64][]string{42: {"rme.patient"}},
	}))

	rs := partner.NewRoleService(reg)
	out, err := rs.AttachedRoles(context.Background(), 42)
	require.NoError(t, err)
	require.Len(t, out, 2)
	for _, r := range out {
		assert.Contains(t, r.ProfileURL, "/42")
	}
}

func TestAttachedRoles_SkipsBrokenModule(t *testing.T) {
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "broken"},
		roles: []modulekit.RoleSpec{{Code: "x", Label: "X"}},
		err: errors.New("boom"),
	}))
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "ok"},
		roles: []modulekit.RoleSpec{{Code: "ok.r", Label: "OK"}},
		attached: map[int64][]string{1: {"ok.r"}},
	}))

	rs := partner.NewRoleService(reg)
	out, err := rs.AttachedRoles(context.Background(), 1)
	require.NoError(t, err)
	require.Len(t, out, 1)
	assert.Equal(t, "ok.r", out[0].Code)
}

func TestAttachedRoles_Empty(t *testing.T) {
	rs := partner.NewRoleService(modulekit.NewRegistry())
	out, err := rs.AttachedRoles(context.Background(), 1)
	require.NoError(t, err)
	assert.Empty(t, out)
}
```

- [ ] **Step 5: Run all partner tests**

```bash
go test ./internal/modules/core/partner/...
go test -tags=integration ./internal/modules/core/partner/...
```
Expected: all PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/core/partner/service.go internal/modules/core/partner/service_test.go internal/modules/core/partner/role_service.go internal/modules/core/partner/role_service_test.go
git commit -m "feat(partner): Service (kind validation) + RoleService (paralel enumerate, skip-on-error)"
```

---

### Task 10: Partner HTTP handler

**Files:**
- Create: `internal/modules/core/partner/handler.go`

- [ ] **Step 1: Write handler**

```go
package partner

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

type Handler struct {
	svc     *Service
	roleSvc *RoleService
}

func NewHandler(svc *Service, roleSvc *RoleService) *Handler {
	return &Handler{svc: svc, roleSvc: roleSvc}
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/api/v1/partner", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", h.get)
			r.Patch("/", h.update)
			r.Delete("/", h.del)
			r.Get("/role", h.roles)
			r.Route("/bank-account", func(r chi.Router) {
				r.Get("/", h.listBank)
				r.Post("/", h.createBank)
				r.Route("/{bank_id}", func(r chi.Router) {
					r.Patch("/", h.updateBank)
					r.Delete("/", h.deleteBank)
					r.Post("/set-default", h.setDefaultBank)
				})
			})
		})
	})
}

func idParam(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, key), 10, 64)
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	var f ListFilter
	if v := r.URL.Query().Get("kind"); v != "" { k := Kind(v); f.Kind = &k }
	if v := r.URL.Query().Get("search"); v != "" { f.Search = &v }
	if v := r.URL.Query().Get("active"); v != "" { b := v == "true"; f.Active = &b }
	out, err := h.svc.List(r.Context(), f)
	if err != nil { apierror.WriteJSON(w, err); return }
	writeOK(w, 200, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil { apierror.WriteJSON(w, apierror.BadRequest("invalid id")); return }
	p, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) { apierror.WriteJSON(w, apierror.NotFound("partner")); return }
	if err != nil { apierror.WriteJSON(w, err); return }
	writeOK(w, 200, p)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.WriteJSON(w, apierror.BadRequest("invalid body")); return
	}
	p, err := h.svc.Create(r.Context(), in)
	if err != nil { apierror.WriteJSON(w, apierror.BadRequest(err.Error())); return }
	writeOK(w, 201, p)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	var in UpdateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.WriteJSON(w, apierror.BadRequest("invalid body")); return
	}
	p, err := h.svc.Update(r.Context(), id, in)
	if errors.Is(err, ErrNotFound) { apierror.WriteJSON(w, apierror.NotFound("partner")); return }
	if err != nil { apierror.WriteJSON(w, apierror.BadRequest(err.Error())); return }
	writeOK(w, 200, p)
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	hard := r.URL.Query().Get("hard") == "true"
	if err := h.svc.Delete(r.Context(), id, hard); err != nil { apierror.WriteJSON(w, err); return }
	w.WriteHeader(204)
}

func (h *Handler) roles(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	roles, err := h.roleSvc.AttachedRoles(r.Context(), id)
	if err != nil { apierror.WriteJSON(w, err); return }
	writeOK(w, 200, map[string]any{"partner_id": id, "roles": roles})
}

func (h *Handler) listBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	out, err := h.svc.ListBankAccounts(r.Context(), id)
	if err != nil { apierror.WriteJSON(w, err); return }
	writeOK(w, 200, out)
}

func (h *Handler) createBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	var in BankAccountInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.WriteJSON(w, apierror.BadRequest("invalid body")); return
	}
	b, err := h.svc.CreateBankAccount(r.Context(), id, in)
	if err != nil { apierror.WriteJSON(w, apierror.BadRequest(err.Error())); return }
	writeOK(w, 201, b)
}

func (h *Handler) updateBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	bid, _ := idParam(r, "bank_id")
	var in BankAccountInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.WriteJSON(w, apierror.BadRequest("invalid body")); return
	}
	b, err := h.svc.UpdateBankAccount(r.Context(), id, bid, in)
	if errors.Is(err, ErrNotFound) { apierror.WriteJSON(w, apierror.NotFound("bank account")); return }
	if err != nil { apierror.WriteJSON(w, apierror.BadRequest(err.Error())); return }
	writeOK(w, 200, b)
}

func (h *Handler) deleteBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	bid, _ := idParam(r, "bank_id")
	hard := r.URL.Query().Get("hard") == "true"
	if err := h.svc.DeleteBankAccount(r.Context(), id, bid, hard); err != nil { apierror.WriteJSON(w, err); return }
	w.WriteHeader(204)
}

func (h *Handler) setDefaultBank(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	bid, _ := idParam(r, "bank_id")
	if err := h.svc.SetDefaultBankAccount(r.Context(), id, bid); err != nil {
		if errors.Is(err, ErrNotFound) { apierror.WriteJSON(w, apierror.NotFound("bank account")); return }
		apierror.WriteJSON(w, err); return
	}
	writeOK(w, 200, map[string]bool{"set_default": true})
}
```

- [ ] **Step 2: Compile**

```bash
go build ./internal/modules/core/partner/
```

- [ ] **Step 3: Commit**

```bash
git add internal/modules/core/partner/handler.go
git commit -m "feat(partner): HTTP handler — Partner CRUD + bank + role endpoints"
```

---

## Phase D — Singular Rename in Other Core Packages (Task 11)

### Task 11: Bulk rename plural → singular across all core sub-packages

**Files (all under `internal/modules/core/`):**
- `user/{model,repository,service,handler,*_test}.go`
- `session/{repository,*_test}.go`
- `group/{model,repository,implication,service,handler,*_test}.go`
- `permission/{model,repository,checker,handler,sync,*_test}.go`
- `menu/{model,repository,sync,handler,*_test}.go`
- `setting/{model,repository,store,sync,handler,*_test}.go`
- `audit/{model,repository,logger,handler,partition,*_test}.go`
- `auth/*.go` (references to `core_users`)

Rename table refs:
- `core_users` → `core_user`
- `core_sessions` → `core_session`
- `core_groups` → `core_group`
- `core_user_groups` → `core_user_group`
- `core_group_implications` → `core_group_implication`
- `core_permissions` → `core_permission`
- `core_group_permissions` → `core_group_permission`
- `core_menus` → `core_menu`
- `core_menu_groups` → `core_menu_group`
- `core_menu_permissions` → `core_menu_permission`
- `core_settings` → `core_setting`
- `core_modules` → `core_module`
- Column `person_id` (in `core_user` repo) → `partner_id`
- Go struct field `PersonID` (if exists) → `PartnerID`

- [ ] **Step 1: Find all references**

```bash
grep -rln "core_users\|core_sessions\|core_groups\|core_user_groups\|core_group_implications\|core_permissions\|core_group_permissions\|core_menus\|core_menu_groups\|core_menu_permissions\|core_settings\|core_modules\|person_id\|PersonID" internal/modules/core/ cmd/
```

- [ ] **Step 2: Apply replacements**

Use a search/replace tool across the listed files. Be careful:
- `core_users` is a substring of `core_user_groups`; do `core_user_groups` first, then `core_users`. Same pattern for `core_groups` vs `core_group_implications`/`core_group_permissions`, `core_menus` vs `core_menu_groups`/`core_menu_permissions`.
- Suggested order (do longer matches first):
  1. `core_user_groups` → `core_user_group`
  2. `core_group_implications` → `core_group_implication`
  3. `core_group_permissions` → `core_group_permission`
  4. `core_menu_groups` → `core_menu_group`
  5. `core_menu_permissions` → `core_menu_permission`
  6. `core_users` → `core_user`
  7. `core_sessions` → `core_session`
  8. `core_groups` → `core_group`
  9. `core_permissions` → `core_permission`
  10. `core_menus` → `core_menu`
  11. `core_settings` → `core_setting`
  12. `core_modules` → `core_module`
  13. `person_id` → `partner_id` (only in `core/user/`, `cmd/seed/`, `cmd/server/`)
  14. `PersonID` → `PartnerID` (only in `core/user/` exported struct field)

PowerShell single-pass replace (per file):

```powershell
$file = "internal/modules/core/user/repository.go"
$pairs = @(
  @("core_user_groups", "core_user_group"),
  @("core_group_implications", "core_group_implication"),
  @("core_group_permissions", "core_group_permission"),
  @("core_menu_groups", "core_menu_group"),
  @("core_menu_permissions", "core_menu_permission"),
  @("core_users", "core_user"),
  @("core_sessions", "core_session"),
  @("core_groups", "core_group"),
  @("core_permissions", "core_permission"),
  @("core_menus", "core_menu"),
  @("core_settings", "core_setting"),
  @("core_modules", "core_module"),
  @("person_id", "partner_id"),
  @("PersonID", "PartnerID")
)
$content = Get-Content $file -Raw
foreach ($p in $pairs) { $content = $content -replace [regex]::Escape($p[0]), $p[1] }
Set-Content $file -Value $content -NoNewline
```

Run for each file from the grep output. **Don't touch SQL migration files** (`0001_init.up.sql` already has final names) — only `*.go` files.

- [ ] **Step 3: Verify compile**

```bash
go build ./internal/modules/core/...
```
Will still fail at `module.go` import of `person` package. That's Task 14's job. Verify each sub-package builds individually:

```bash
go build ./internal/modules/core/user/
go build ./internal/modules/core/session/
go build ./internal/modules/core/group/
go build ./internal/modules/core/permission/
go build ./internal/modules/core/menu/
go build ./internal/modules/core/setting/
go build ./internal/modules/core/audit/
go build ./internal/modules/core/auth/
```
Each should PASS.

- [ ] **Step 4: Run tests for each sub-package**

```bash
go test ./internal/modules/core/user/... ./internal/modules/core/session/... ./internal/modules/core/group/... ./internal/modules/core/permission/... ./internal/modules/core/menu/... ./internal/modules/core/setting/... ./internal/modules/core/audit/... ./internal/modules/core/auth/...
go test -tags=integration ./internal/modules/core/user/... ./internal/modules/core/session/... ./internal/modules/core/group/... ./internal/modules/core/permission/... ./internal/modules/core/menu/... ./internal/modules/core/setting/... ./internal/modules/core/audit/...
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/core/
git commit -m "refactor(core): rename plural → singular table refs across all sub-packages"
```

---

## Phase E — Middleware (Tasks 12-13)

### Task 12: `SetUserContextVar` middleware + ConnFromContext

**Files:**
- Create: `internal/platform/httpserver/middleware/user_context.go`

- [ ] **Step 1: Write middleware**

```go
package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/core/auth"
)

type connCtxKey struct{}

func WithConn(ctx context.Context, conn *pgxpool.Conn) context.Context {
	return context.WithValue(ctx, connCtxKey{}, conn)
}

func ConnFromContext(ctx context.Context) (*pgxpool.Conn, bool) {
	c, ok := ctx.Value(connCtxKey{}).(*pgxpool.Conn)
	return c, ok
}

// SetUserContextVar acquires a pool conn after auth, sets app.current_user_id
// session var on it, stores it in request context. The conn is released when
// the request handler returns. For anonymous requests, passthrough.
func SetUserContextVar(db *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid, ok := auth.UserIDFromContext(r.Context())
			if !ok || uid == 0 {
				next.ServeHTTP(w, r)
				return
			}
			conn, err := db.Acquire(r.Context())
			if err != nil {
				slog.WarnContext(r.Context(), "audit: failed to acquire conn", "err", err)
				next.ServeHTTP(w, r)
				return
			}
			defer conn.Release()
			if _, err := conn.Exec(r.Context(),
				"SELECT set_config('app.current_user_id', $1, false)",
				strconv.FormatInt(uid, 10)); err != nil {
				slog.WarnContext(r.Context(), "audit: failed set session var", "err", err)
			}
			r = r.WithContext(WithConn(r.Context(), conn))
			next.ServeHTTP(w, r)
		})
	}
}
```

- [ ] **Step 2: Compile + Commit**

```bash
go build ./internal/platform/httpserver/middleware/
git add internal/platform/httpserver/middleware/user_context.go
git commit -m "feat(middleware): SetUserContextVar — set app.current_user_id per-request"
```

---

### Task 13: Integration test for middleware

**Files:**
- Create: `internal/platform/httpserver/middleware/user_context_int_test.go`

- [ ] **Step 1: Test**

```go
//go:build integration

package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coremod "dms-2/internal/modules/core"
	"dms-2/internal/modules/core/auth"
	"dms-2/internal/platform/db"
	mw "dms-2/internal/platform/httpserver/middleware"
	"dms-2/internal/platform/modulekit"
)

func TestSetUserContextVar_SetsSessionVar(t *testing.T) {
	ctx := context.Background()
	pool := db.StartTestcontainer(t, ctx)
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(coremod.New()))
	require.NoError(t, modulekit.RunMigrations(ctx, pool, reg))

	var pid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'T') RETURNING id`).Scan(&pid))
	var uid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash) VALUES ($1, 't', 'h') RETURNING id`, pid).Scan(&uid))

	var observed int64
	handler := mw.SetUserContextVar(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, ok := mw.ConnFromContext(r.Context())
		require.True(t, ok)
		_ = conn.QueryRow(r.Context(),
			`SELECT NULLIF(current_setting('app.current_user_id', true), '')::BIGINT`).Scan(&observed)
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r = r.WithContext(auth.WithUserID(r.Context(), uid))
	handler.ServeHTTP(httptest.NewRecorder(), r)

	assert.Equal(t, uid, observed)
}

func TestSetUserContextVar_AnonymousPassthrough(t *testing.T) {
	ctx := context.Background()
	pool := db.StartTestcontainer(t, ctx)
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(coremod.New()))
	require.NoError(t, modulekit.RunMigrations(ctx, pool, reg))

	called := false
	handler := mw.SetUserContextVar(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, ok := mw.ConnFromContext(r.Context())
		assert.False(t, ok)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	assert.True(t, called)
}
```

- [ ] **Step 2: Run + commit**

```bash
go test -tags=integration ./internal/platform/httpserver/middleware/...
git add internal/platform/httpserver/middleware/user_context_int_test.go
git commit -m "test(middleware): SetUserContextVar sets session var, anonymous passthrough"
```

---

## Phase F — Module Wiring (Tasks 14-15)

### Task 14: Update `core/module.go` to register partner + wire RoleService

**Files:**
- Modify: `internal/modules/core/module.go`
- Modify: `internal/platform/modulekit/deps.go` (if `Registry` not exposed)

- [ ] **Step 1: Expose `Registry` in `Deps`**

```bash
grep -n "type Deps" internal/platform/modulekit/deps.go
```

If `Deps.Registry *Registry` not present, add it. Update the boot orchestrator (likely `internal/platform/modulekit/boot.go` or `cmd/server/main.go`) to populate `deps.Registry = registry` before calling `mod.Boot(ctx, deps)`.

- [ ] **Step 2: Edit `internal/modules/core/module.go`**

Replace `person` references:

```go
// Imports
"dms-2/internal/modules/core/partner"  // (remove "dms-2/internal/modules/core/person")

// Module struct
type Module struct {
    deps modulekit.Deps

    partnerSvc     *partner.Service        // was: personSvc *person.Service
    partnerRoleSvc *partner.RoleService    // NEW
    userSvc        *user.Service
    // ... rest unchanged
}

// Boot:
partnerRepo := partner.NewRepository(deps.DB)
m.partnerSvc = partner.NewService(partnerRepo)
m.partnerRoleSvc = partner.NewRoleService(deps.Registry)
m.userRepo = user.NewRepository(deps.DB)
// ... rest unchanged

// PostBootSync admin permissions:
adminPerms := []string{
    "core.partner.read", "core.partner.write", "core.partner.delete",   // was core.person.*
    "core.user.read", "core.user.write", "core.user.delete", "core.user.reset_password",
    "core.group.read", "core.group.write", "core.group.assign",
    "core.permission.read",
    "core.audit.read",
    "core.setting.read",
    "core.module.read",
    "core.session.read", "core.session.revoke",
}

// MountRoutes:
partnerHandler := partner.NewHandler(m.partnerSvc, m.partnerRoleSvc)
// ... rest unchanged
// In the auth-protected group:
partnerHandler.Mount(r)  // was: personHandler.Mount(r)
```

- [ ] **Step 3: Update permission_catalog.go and menu_catalog.go**

```bash
grep -rln "core.person\.\|/admin/persons\|\"Persons\"" internal/modules/core/
```

In `permission_catalog.go`:
- Replace all `"core.person.X"` codes → `"core.partner.X"`
- Replace `Resource: "person"` → `Resource: "partner"`

In `menu_catalog.go`:
- Replace `Code: "core.person.list"` → `Code: "core.partner.list"`
- Replace `Route: "/admin/persons"` → `Route: "/admin/partner"`
- Replace `Label: "Persons"` → `Label: "Partners"`
- Replace `Label: "Person"` (singular, if exists in any nested label) → `Label: "Partner"`

- [ ] **Step 4: Compile end-to-end**

```bash
go build ./...
```
Expected: PASS. (This is the moment whole project compiles again.)

- [ ] **Step 5: Wire `SetUserContextVar` middleware in `cmd/server/main.go`**

```bash
grep -n "SessionMiddleware\|RequireAuth" cmd/server/main.go
```

Locate where session middleware is mounted (after `coreModule.SessionMiddleware()`). Add immediately after:

```go
import mw "dms-2/internal/platform/httpserver/middleware"

// After session middleware:
r.Use(mw.SetUserContextVar(pool))  // pool is the *pgxpool.Pool already passed to deps
```

- [ ] **Step 6: Update `cmd/seed/main.go`**

```bash
grep -n "core_persons\|person\|full_name" cmd/seed/main.go
```

Replace seed INSERT:

```go
// OLD:
INSERT INTO core_persons (full_name, email) VALUES ($1, $2) RETURNING id

// NEW:
INSERT INTO core_partner (kind, name, email) VALUES ('person', $1, $2) RETURNING id
```

Replace `person_id` → `partner_id` in `INSERT INTO core_user`.

- [ ] **Step 7: Compile + run unit tests**

```bash
go build ./...
go test ./...
```
Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add internal/modules/core/module.go internal/modules/core/permission_catalog.go internal/modules/core/menu_catalog.go internal/platform/modulekit/deps.go internal/platform/modulekit/boot.go cmd/server/main.go cmd/seed/main.go
git commit -m "feat(core): wire partner submodule, RoleService, SetUserContextVar; update catalogs + seed"
```

---

### Task 15: Smoke test — full end-to-end via HTTP

**Files:**
- (No new files — manual verification + script)

- [ ] **Step 1: Drop & re-init DB**

```powershell
docker compose down postgres -v
docker compose up -d postgres
Start-Sleep 5
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
$env:PORT = "8080"
$env:ENV = "development"
$env:SESSION_COOKIE_SECURE = "false"
go run ./cmd/migrate up
$env:SEED_ADMIN_USERNAME = "admin"
$env:SEED_ADMIN_EMAIL = "admin@dms.local"
$env:SEED_ADMIN_NAME = "Admin Demo"
$env:SEED_ADMIN_PASSWORD = "changeme123"
go run ./cmd/seed
```

Expected: no errors. Admin row created with `kind='person'`.

- [ ] **Step 2: Boot server**

In one terminal:

```powershell
go run ./cmd/server
```

- [ ] **Step 3: Test HTTP**

In another terminal:

```powershell
# Login
$s = $null
$null = Invoke-RestMethod -Method POST -Uri "http://localhost:8080/api/v1/auth/login" `
  -ContentType "application/json" `
  -Body '{"username":"admin","password":"changeme123"}' -SessionVariable s

# Should hit must_change_password first; change it:
$null = Invoke-RestMethod -Method POST -Uri "http://localhost:8080/api/v1/auth/change-password" `
  -ContentType "application/json" `
  -Body '{"old_password":"changeme123","new_password":"newpass123"}' -WebSession $s

# List partners (should have 1: admin)
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/partner" -WebSession $s

# Create new partner (organization)
Invoke-RestMethod -Method POST -Uri "http://localhost:8080/api/v1/partner" `
  -ContentType "application/json" `
  -Body '{"kind":"organization","name":"PT Maju Jaya","organization":{"legal_form":"PT"}}' -WebSession $s

# Filter by kind
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/partner?kind=organization" -WebSession $s

# Get admin's partner id (assume 1)
$adminPartner = (Invoke-RestMethod -Uri "http://localhost:8080/api/v1/partner/1" -WebSession $s).data

# Add bank account
Invoke-RestMethod -Method POST -Uri "http://localhost:8080/api/v1/partner/1/bank-account" `
  -ContentType "application/json" `
  -Body '{"bank_name":"BCA","account_no":"1234567890","holder_name":"Admin Demo","is_default":true}' -WebSession $s

# List bank
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/partner/1/bank-account" -WebSession $s

# Get roles (empty in v2)
Invoke-RestMethod -Uri "http://localhost:8080/api/v1/partner/1/role" -WebSession $s
```

Verify:
- Partner CRUD works
- Filter by kind returns correct subset
- Bank account create + list works, `is_default: true` set
- Role endpoint returns `{"partner_id": 1, "roles": []}` (empty)
- `created_by` for new partner = 1 (admin's user id) — check via SQL: `SELECT created_by FROM core_partner WHERE name='PT Maju Jaya'`

```powershell
docker exec -it $(docker compose ps -q postgres) psql -U dms -d dms -c "SELECT id, name, kind, created_by FROM core_partner;"
```

Expected: new "PT Maju Jaya" row has `created_by = 1`. Admin seed row has `created_by IS NULL` (seed runs without session var).

- [ ] **Step 4: Stop server**

Ctrl+C in server terminal.

- [ ] **Step 5: Commit any fixes encountered (if any)**

If smoke test exposed bugs, fix and commit. Otherwise, no commit needed.

---

## Phase G — Frontend (Tasks 16-19)

### Task 16: Rename `persons/` → `partners/` + API client

**Files:**
- Rename: `web/src/features/core/persons/` → `web/src/features/core/partners/`
- Rename: `web/src/api/persons.ts` → `web/src/api/partners.ts`

- [ ] **Step 1: Git rename**

```bash
git mv web/src/features/core/persons web/src/features/core/partners
git mv web/src/api/persons.ts web/src/api/partners.ts
```

- [ ] **Step 2: Find-replace in renamed files + importers**

```bash
grep -rln "persons\|/api/v1/persons\|/admin/persons\|features/core/persons\|api/persons" web/src/
```

In each match:
- `/api/v1/persons` → `/api/v1/partner`
- `/admin/persons` → `/admin/partner`
- `features/core/persons` → `features/core/partners`
- `api/persons` → `api/partners`
- TypeScript `Person` type/interface name → `Partner`
- `personId` variable name → `partnerId`
- Component names like `PersonList`, `PersonForm` → `PartnerList`, `PartnerForm`

PowerShell loop (per file):

```powershell
$files = Get-ChildItem -Recurse -Path web/src -Include *.ts,*.tsx | Where-Object { $_.FullName -notmatch 'node_modules' }
foreach ($f in $files) {
  $c = Get-Content $f.FullName -Raw
  $c = $c -replace '/api/v1/persons', '/api/v1/partner'
  $c = $c -replace '/admin/persons', '/admin/partner'
  $c = $c -replace 'features/core/persons', 'features/core/partners'
  $c = $c -replace 'api/persons', 'api/partners'
  $c = $c -replace '\bPersonList\b', 'PartnerList'
  $c = $c -replace '\bPersonForm\b', 'PartnerForm'
  $c = $c -replace '\bPersonDetail\b', 'PartnerDetail'
  $c = $c -replace '\bPerson\b', 'Partner'  # type names
  $c = $c -replace '\bpersonId\b', 'partnerId'
  Set-Content $f.FullName -Value $c -NoNewline
}
```

(Careful: `\bPerson\b` boundary regex avoids partial matches in unrelated words.)

- [ ] **Step 3: Update sidebar & routes**

In `web/src/app/sidebar.tsx`:
- Find "Persons" label → "Partners"
- Find route `/admin/persons` → `/admin/partner`

In `web/src/app/routes.tsx` (or wherever routes registered):
- Path `/admin/persons` → `/admin/partner`
- Component import path updated by find-replace above.

- [ ] **Step 4: Typecheck**

```bash
cd web && npm run typecheck
```
Expected: PASS (or partial — some unused-import warnings ok, errors should be 0).

- [ ] **Step 5: Commit**

```bash
cd ..
git add web/
git commit -m "refactor(web): rename persons → partners (folders, imports, URLs, types)"
```

---

### Task 17: New types (discriminated union) + kind-aware Form

**Files:**
- Modify: `web/src/features/core/partners/types.ts`
- Modify: `web/src/features/core/partners/Form.tsx`

- [ ] **Step 1: `types.ts`**

```typescript
import { z } from "zod";

const Address = z.object({
  line: z.string().max(500).optional(),
  city: z.string().max(100).optional(),
  province: z.string().max(100).optional(),
  postal_code: z.string().max(20).optional(),
  country_code: z.string().length(2).default("ID"),
});

const PersonFields = z.object({
  gender: z.enum(["male", "female", "other"]).optional(),
  birth_date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/).optional(),
  birth_place: z.string().max(100).optional(),
  national_id: z.string().length(16).regex(/^\d+$/).optional(),
});

const OrgFields = z.object({
  legal_form: z.string().max(50).optional(),
  registration_no: z.string().max(100).optional(),
  established_at: z.string().regex(/^\d{4}-\d{2}-\d{2}$/).optional(),
  parent_id: z.number().int().positive().optional(),
});

const Universal = {
  name: z.string().min(2).max(255),
  display_name: z.string().max(255).optional(),
  email: z.string().email().optional(),
  phone: z.string().max(50).optional(),
  tax_id: z.string().max(50).optional(),
  website: z.string().url().optional(),
  notes: z.string().optional(),
  active: z.boolean().default(true),
  address: Address.optional(),
  lang: z.enum(["id", "en"]).default("id"),
  timezone: z.string().default("Asia/Jakarta"),
};

export const PartnerCreateSchema = z.discriminatedUnion("kind", [
  z.object({ kind: z.literal("person"), person: PersonFields.optional(), ...Universal }),
  z.object({ kind: z.literal("organization"), organization: OrgFields.optional(), ...Universal }),
]);
export type PartnerCreate = z.infer<typeof PartnerCreateSchema>;
export type PartnerKind = "person" | "organization";

export interface Partner {
  id: number;
  kind: PartnerKind;
  name: string;
  display_name?: string | null;
  email?: string | null;
  phone?: string | null;
  tax_id?: string | null;
  website?: string | null;
  notes?: string | null;
  active: boolean;
  address_line?: string | null;
  city?: string | null;
  province?: string | null;
  postal_code?: string | null;
  country_code?: string | null;
  gender?: string | null;
  birth_date?: string | null;
  birth_place?: string | null;
  national_id?: string | null;
  legal_form?: string | null;
  registration_no?: string | null;
  established_at?: string | null;
  parent_id?: number | null;
  lang: string;
  timezone: string;
  created_at: string;
  updated_at: string;
}

export interface BankAccount {
  id: number;
  partner_id: number;
  bank_name: string;
  account_no: string;
  holder_name: string;
  label?: string | null;
  is_default: boolean;
  active: boolean;
}

export interface AttachedRole {
  code: string;
  label: string;
  profile_url: string;
  icon: string;
}
```

- [ ] **Step 2: `Form.tsx` — stepper + kind-aware fields**

```tsx
import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { PartnerCreateSchema, type PartnerCreate, type PartnerKind } from "./types";

export function PartnerForm({ onSubmit }: { onSubmit: (d: PartnerCreate) => Promise<void> }) {
  const [kind, setKind] = useState<PartnerKind | null>(null);
  if (!kind) {
    return (
      <div className="space-y-4 p-6">
        <h2 className="text-xl font-bold">Pilih tipe Partner</h2>
        <div className="flex gap-4">
          <button onClick={() => setKind("person")} className="border p-6 rounded hover:bg-gray-50">
            Person (individu)
          </button>
          <button onClick={() => setKind("organization")} className="border p-6 rounded hover:bg-gray-50">
            Organization (perusahaan/yayasan)
          </button>
        </div>
      </div>
    );
  }
  return <FormFields kind={kind} onSubmit={onSubmit} />;
}

function FormFields({ kind, onSubmit }: { kind: PartnerKind; onSubmit: (d: PartnerCreate) => Promise<void> }) {
  const form = useForm<PartnerCreate>({
    resolver: zodResolver(PartnerCreateSchema),
    defaultValues: { kind, active: true, lang: "id", timezone: "Asia/Jakarta" } as any,
  });
  const onSub = form.handleSubmit(async (d) => { await onSubmit(d); });

  return (
    <form onSubmit={onSub} className="space-y-4 p-6 max-w-2xl">
      <input type="hidden" {...form.register("kind")} value={kind} />

      <Field label="Nama" error={form.formState.errors.name?.message}>
        <input {...form.register("name")} className="border p-2 w-full" />
      </Field>
      <Field label="Email" error={form.formState.errors.email?.message}>
        <input type="email" {...form.register("email")} className="border p-2 w-full" />
      </Field>
      <Field label="Telepon"><input {...form.register("phone")} className="border p-2 w-full" /></Field>
      <Field label="NPWP"><input {...form.register("tax_id")} className="border p-2 w-full" /></Field>

      {kind === "person" && (
        <fieldset className="border p-4 space-y-2">
          <legend className="font-semibold">Data Person</legend>
          <Field label="Gender">
            <select {...form.register("person.gender")} className="border p-2 w-full">
              <option value="">-</option>
              <option value="male">Pria</option>
              <option value="female">Wanita</option>
              <option value="other">Lainnya</option>
            </select>
          </Field>
          <Field label="Tanggal Lahir"><input type="date" {...form.register("person.birth_date")} className="border p-2 w-full" /></Field>
          <Field label="Tempat Lahir"><input {...form.register("person.birth_place")} className="border p-2 w-full" /></Field>
          <Field label="NIK (16 digit)"><input {...form.register("person.national_id")} className="border p-2 w-full" /></Field>
        </fieldset>
      )}

      {kind === "organization" && (
        <fieldset className="border p-4 space-y-2">
          <legend className="font-semibold">Data Organization</legend>
          <Field label="Bentuk Hukum">
            <select {...form.register("organization.legal_form")} className="border p-2 w-full">
              <option value="">-</option>
              <option value="PT">PT</option><option value="CV">CV</option>
              <option value="Yayasan">Yayasan</option><option value="Koperasi">Koperasi</option>
              <option value="UD">UD</option>
            </select>
          </Field>
          <Field label="No. Registrasi / NIB"><input {...form.register("organization.registration_no")} className="border p-2 w-full" /></Field>
          <Field label="Tanggal Berdiri"><input type="date" {...form.register("organization.established_at")} className="border p-2 w-full" /></Field>
        </fieldset>
      )}

      <button type="submit" className="bg-blue-500 text-white px-6 py-2 rounded">Simpan</button>
    </form>
  );
}

function Field({ label, error, children }: { label: string; error?: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="block text-sm font-medium mb-1">{label}</label>
      {children}
      {error && <p className="text-red-500 text-sm mt-1">{error}</p>}
    </div>
  );
}
```

- [ ] **Step 3: Typecheck + commit**

```bash
cd web && npm run typecheck && cd ..
git add web/src/features/core/partners/types.ts web/src/features/core/partners/Form.tsx
git commit -m "feat(web/partner): types (Zod discriminated union) + kind-aware Form with stepper"
```

---

### Task 18: BankAccountList + Form + RolePanel + API funcs

**Files:**
- Create: `web/src/features/core/partners/BankAccountList.tsx`
- Create: `web/src/features/core/partners/BankAccountForm.tsx`
- Create: `web/src/features/core/partners/RolePanel.tsx`
- Modify: `web/src/api/partners.ts`

- [ ] **Step 1: API client additions in `partners.ts`**

Append (assuming existing `api` axios-like instance):

```typescript
import type { Partner, BankAccount, AttachedRole } from "../features/core/partners/types";

export async function fetchPartners(params: { kind?: string; search?: string; active?: string } = {}): Promise<Partner[]> {
  const res = await api.get("/partner", { params });
  return res.data.data;
}
export async function fetchPartner(id: number): Promise<Partner> {
  const res = await api.get(`/partner/${id}`);
  return res.data.data;
}
export async function createPartner(data: any): Promise<Partner> {
  const res = await api.post("/partner", data);
  return res.data.data;
}
export async function fetchBankAccounts(partnerId: number): Promise<BankAccount[]> {
  const res = await api.get(`/partner/${partnerId}/bank-account`);
  return res.data.data;
}
export async function createBank(partnerId: number, data: Partial<BankAccount> & { bank_name: string; account_no: string; holder_name: string }) {
  const res = await api.post(`/partner/${partnerId}/bank-account`, data);
  return res.data.data;
}
export async function deleteBank(partnerId: number, bankId: number) {
  await api.delete(`/partner/${partnerId}/bank-account/${bankId}`);
}
export async function setDefaultBank(partnerId: number, bankId: number) {
  const res = await api.post(`/partner/${partnerId}/bank-account/${bankId}/set-default`);
  return res.data.data;
}
export async function fetchPartnerRoles(partnerId: number): Promise<{ partner_id: number; roles: AttachedRole[] }> {
  const res = await api.get(`/partner/${partnerId}/role`);
  return res.data.data;
}
```

- [ ] **Step 2: `BankAccountList.tsx`**

```tsx
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { fetchBankAccounts, setDefaultBank, deleteBank } from "../../../api/partners";
import type { BankAccount } from "./types";

export function BankAccountList({ partnerId }: { partnerId: number }) {
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({
    queryKey: ["partner", partnerId, "bank"],
    queryFn: () => fetchBankAccounts(partnerId),
  });
  const setDef = useMutation({
    mutationFn: (bankId: number) => setDefaultBank(partnerId, bankId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["partner", partnerId, "bank"] }),
  });
  const del = useMutation({
    mutationFn: (bankId: number) => deleteBank(partnerId, bankId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["partner", partnerId, "bank"] }),
  });

  if (isLoading) return <p>Loading…</p>;
  if (!data?.length) return <p className="text-gray-500">Belum ada rekening bank.</p>;
  return (
    <ul className="divide-y">
      {data.map((b: BankAccount) => (
        <li key={b.id} className="flex justify-between py-3">
          <div>
            <p className="font-semibold">{b.bank_name} — {b.account_no}</p>
            <p className="text-sm text-gray-600">a/n {b.holder_name}{b.label ? ` (${b.label})` : ""}</p>
            {b.is_default && <span className="text-xs bg-green-100 px-2 py-1 rounded">Default</span>}
          </div>
          <div className="flex gap-2 items-center">
            {!b.is_default && (
              <button onClick={() => setDef.mutate(b.id)} className="text-blue-500 text-sm">Set Default</button>
            )}
            <button onClick={() => del.mutate(b.id)} className="text-red-500 text-sm">Hapus</button>
          </div>
        </li>
      ))}
    </ul>
  );
}
```

- [ ] **Step 3: `BankAccountForm.tsx`**

```tsx
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { createBank } from "../../../api/partners";

const Schema = z.object({
  bank_name: z.string().min(1).max(100),
  account_no: z.string().min(1).max(50),
  holder_name: z.string().min(1).max(255),
  label: z.string().max(50).optional(),
  is_default: z.boolean().default(false),
});
type FormData = z.infer<typeof Schema>;

export function BankAccountForm({ partnerId, onDone }: { partnerId: number; onDone?: () => void }) {
  const form = useForm<FormData>({ resolver: zodResolver(Schema) });
  const qc = useQueryClient();
  const create = useMutation({
    mutationFn: (d: FormData) => createBank(partnerId, d),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ["partner", partnerId, "bank"] }); form.reset(); onDone?.(); },
  });

  return (
    <form onSubmit={form.handleSubmit((d) => create.mutate(d))} className="space-y-3">
      <input {...form.register("bank_name")} placeholder="Nama Bank (BCA, Mandiri, BRI, ...)" className="border p-2 w-full" />
      <input {...form.register("account_no")} placeholder="No. Rekening" className="border p-2 w-full" />
      <input {...form.register("holder_name")} placeholder="Atas nama" className="border p-2 w-full" />
      <input {...form.register("label")} placeholder="Label (opsional, mis. gaji)" className="border p-2 w-full" />
      <label className="flex items-center gap-2">
        <input type="checkbox" {...form.register("is_default")} /> Jadikan default
      </label>
      <button type="submit" disabled={create.isPending} className="bg-blue-500 text-white px-4 py-2 rounded">
        Tambah Bank
      </button>
    </form>
  );
}
```

- [ ] **Step 4: `RolePanel.tsx`**

```tsx
import { useQuery } from "@tanstack/react-query";
import { fetchPartnerRoles } from "../../../api/partners";
import type { AttachedRole } from "./types";

export function PartnerRolePanel({ partnerId }: { partnerId: number }) {
  const { data, isLoading, error } = useQuery({
    queryKey: ["partner", partnerId, "role"],
    queryFn: () => fetchPartnerRoles(partnerId),
  });
  if (isLoading) return <p>Memuat role…</p>;
  if (error) return <p className="text-red-500">Gagal memuat role.</p>;
  if (!data?.roles?.length) {
    return (
      <div className="border-dashed border-2 p-6 text-center text-gray-500 rounded">
        Belum ada role yang terhubung dengan partner ini.
      </div>
    );
  }
  return (
    <div className="grid grid-cols-3 gap-3">
      {data.roles.map((r: AttachedRole) => (
        <a key={r.code} href={r.profile_url} className="border p-4 rounded hover:bg-gray-50 block">
          <h3 className="font-semibold">{r.label}</h3>
          <p className="text-xs text-gray-500">{r.code}</p>
        </a>
      ))}
    </div>
  );
}
```

- [ ] **Step 5: Typecheck + commit**

```bash
cd web && npm run typecheck && cd ..
git add web/src/features/core/partners/BankAccountList.tsx web/src/features/core/partners/BankAccountForm.tsx web/src/features/core/partners/RolePanel.tsx web/src/api/partners.ts
git commit -m "feat(web/partner): BankAccount list/form + RolePanel + API client funcs"
```

---

### Task 19: Detail (tabs) + List (kind filter)

**Files:**
- Modify: `web/src/features/core/partners/Detail.tsx`
- Modify: `web/src/features/core/partners/List.tsx`

- [ ] **Step 1: `Detail.tsx`**

```tsx
import { useState } from "react";
import { useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { fetchPartner } from "../../../api/partners";
import { BankAccountList } from "./BankAccountList";
import { BankAccountForm } from "./BankAccountForm";
import { PartnerRolePanel } from "./RolePanel";
import type { Partner } from "./types";

type Tab = "identity" | "bank" | "role";

export function PartnerDetail() {
  const { id } = useParams<{ id: string }>();
  const partnerId = Number(id);
  const [tab, setTab] = useState<Tab>("identity");

  const { data: p, isLoading } = useQuery({
    queryKey: ["partner", partnerId],
    queryFn: () => fetchPartner(partnerId),
    enabled: !isNaN(partnerId),
  });
  if (isLoading || !p) return <p>Loading…</p>;

  return (
    <div className="max-w-4xl mx-auto p-6 space-y-4">
      <h1 className="text-2xl">
        {p.name} <span className="text-sm text-gray-500">({p.kind})</span>
      </h1>
      <div className="flex gap-2 border-b">
        {(["identity", "bank", "role"] as Tab[]).map((t) => (
          <button key={t} onClick={() => setTab(t)}
            className={"px-4 py-2 " + (tab === t ? "border-b-2 border-blue-500 font-bold" : "")}>
            {t === "identity" ? "Identitas" : t === "bank" ? "Bank" : "Role"}
          </button>
        ))}
      </div>
      {tab === "identity" && <Identity p={p} />}
      {tab === "bank" && (
        <div className="space-y-4">
          <BankAccountList partnerId={partnerId} />
          <details><summary className="cursor-pointer">+ Tambah rekening bank</summary>
            <div className="pt-4"><BankAccountForm partnerId={partnerId} /></div>
          </details>
        </div>
      )}
      {tab === "role" && <PartnerRolePanel partnerId={partnerId} />}
    </div>
  );
}

function Identity({ p }: { p: Partner }) {
  return (
    <dl className="grid grid-cols-2 gap-y-2 gap-x-4">
      <dt className="font-semibold">Nama</dt><dd>{p.name}</dd>
      <dt className="font-semibold">Email</dt><dd>{p.email || "—"}</dd>
      <dt className="font-semibold">Telepon</dt><dd>{p.phone || "—"}</dd>
      <dt className="font-semibold">NPWP</dt><dd>{p.tax_id || "—"}</dd>
      {p.kind === "person" && (
        <>
          <dt className="font-semibold">NIK</dt><dd>{p.national_id || "—"}</dd>
          <dt className="font-semibold">Gender</dt><dd>{p.gender || "—"}</dd>
          <dt className="font-semibold">Tanggal Lahir</dt><dd>{p.birth_date || "—"}</dd>
        </>
      )}
      {p.kind === "organization" && (
        <>
          <dt className="font-semibold">Bentuk Hukum</dt><dd>{p.legal_form || "—"}</dd>
          <dt className="font-semibold">No. Registrasi</dt><dd>{p.registration_no || "—"}</dd>
        </>
      )}
    </dl>
  );
}
```

- [ ] **Step 2: `List.tsx`**

```tsx
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { fetchPartners } from "../../../api/partners";
import type { Partner } from "./types";

export function PartnerList() {
  const [kind, setKind] = useState<"all" | "person" | "organization">("all");
  const { data, isLoading } = useQuery({
    queryKey: ["partner", "list", kind],
    queryFn: () => fetchPartners({ kind: kind === "all" ? undefined : kind }),
  });
  return (
    <div className="p-6 space-y-4">
      <div className="flex justify-between items-center">
        <h1 className="text-2xl">Partners</h1>
        <Link to="/admin/partner/new" className="bg-blue-500 text-white px-4 py-2 rounded">+ Tambah</Link>
      </div>
      <select value={kind} onChange={(e) => setKind(e.target.value as any)} className="border p-2">
        <option value="all">Semua</option>
        <option value="person">Person</option>
        <option value="organization">Organization</option>
      </select>
      {isLoading ? <p>Loading…</p> : (
        <table className="w-full">
          <thead>
            <tr className="border-b">
              <th className="text-left p-2">Nama</th>
              <th className="text-left p-2">Kind</th>
              <th className="text-left p-2">Email</th>
              <th className="text-left p-2">Aktif</th>
            </tr>
          </thead>
          <tbody>
            {data?.map((p: Partner) => (
              <tr key={p.id} className="border-b hover:bg-gray-50">
                <td className="p-2"><Link to={`/admin/partner/${p.id}`} className="text-blue-500">{p.name}</Link></td>
                <td className="p-2">{p.kind}</td>
                <td className="p-2">{p.email || "—"}</td>
                <td className="p-2">{p.active ? "✓" : "✗"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}
```

- [ ] **Step 3: Verify routes include `/admin/partner/new` mounted with `PartnerForm` + submit handler that calls `createPartner`.**

In `web/src/features/core/partners/route.tsx` (or however routes are organized):

```tsx
import { PartnerList } from "./List";
import { PartnerDetail } from "./Detail";
import { PartnerForm } from "./Form";
import { createPartner } from "../../../api/partners";
import { useNavigate } from "react-router-dom";

export function PartnerNew() {
  const navigate = useNavigate();
  return <PartnerForm onSubmit={async (d) => { const p = await createPartner(d); navigate(`/admin/partner/${p.id}`); }} />;
}

export const partnerRoutes = [
  { path: "/admin/partner",       element: <PartnerList /> },
  { path: "/admin/partner/new",   element: <PartnerNew /> },
  { path: "/admin/partner/:id",   element: <PartnerDetail /> },
];
```

- [ ] **Step 4: Typecheck + commit**

```bash
cd web && npm run typecheck && cd ..
git add web/src/features/core/partners/Detail.tsx web/src/features/core/partners/List.tsx web/src/features/core/partners/route.tsx
git commit -m "feat(web/partner): Detail with tabs, List with kind filter, new partner route"
```

---

## Phase H — E2E + Final Verification (Tasks 20-21)

### Task 20: Playwright E2E partner flow

**Files:**
- Modify: `web/tests/e2e/login.spec.ts` (only if URL changes broke it)
- Create: `web/tests/e2e/partner.spec.ts`

- [ ] **Step 1: Verify login spec still passes**

```bash
grep -n "persons\|/admin/persons" web/tests/e2e/login.spec.ts
```

If any matches, replace with `partner` / `/admin/partner`.

- [ ] **Step 2: New `partner.spec.ts`**

```typescript
import { test, expect } from "@playwright/test";

test("partner CRUD + bank account flow", async ({ page }) => {
  // Login
  await page.goto("/login");
  await page.fill('input[name="username"]', "admin");
  await page.fill('input[name="password"]', "changeme123");
  await page.click('button[type="submit"]');

  // Forced change password (if shown)
  if (await page.locator('input[name="new_password"]').count() > 0) {
    await page.fill('input[name="new_password"]', "newpass123");
    await page.fill('input[name="confirm_password"]', "newpass123");
    await page.click('button[type="submit"]');
  }

  // Navigate to Partners
  await page.click('text=Partners');
  await expect(page).toHaveURL(/\/admin\/partner/);

  // Create new partner (Person)
  await page.click('text=+ Tambah');
  await page.click('text=Person');  // kind selector button
  await page.fill('input[placeholder]', "Test Budi");  // adjust selector to match Form
  await page.fill('input[type="email"]', "budi@test.com");
  await page.click('button[type="submit"]');

  // Should land on detail with tabs
  await expect(page.locator('h1')).toContainText("Test Budi");
  await expect(page.locator('text=Identitas')).toBeVisible();

  // Bank tab
  await page.click('text=Bank');
  await page.click('text=+ Tambah rekening bank');
  await page.fill('input[placeholder*="BCA"]', "BCA");
  await page.fill('input[placeholder*="Rekening"]', "1234567890");
  await page.fill('input[placeholder*="Atas nama"]', "Test Budi");
  await page.click('text=Tambah Bank');
  await expect(page.locator('text=BCA').first()).toBeVisible();

  // Role tab — empty in v2
  await page.click('text=Role');
  await expect(page.locator('text=Belum ada role')).toBeVisible();
});
```

- [ ] **Step 3: Run E2E (manual or CI)**

```bash
# Start backend (one terminal)
go run ./cmd/server

# Start frontend (another terminal)
cd web && npm run dev

# Run e2e (third terminal)
cd web && npm run test:e2e -- partner.spec.ts
```
Expected: test PASS.

- [ ] **Step 4: Commit**

```bash
git add web/tests/e2e/
git commit -m "test(e2e): partner CRUD + bank account + role panel"
```

---

### Task 21: Full verification — clean re-init + all tests + CI

**Files:**
- Modify: `README.md` (if quickstart commands changed)

- [ ] **Step 1: Clean full re-init**

```powershell
docker compose down postgres -v
docker compose up -d postgres
Start-Sleep 5
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
$env:PORT = "8080"
$env:ENV = "development"
$env:SESSION_COOKIE_SECURE = "false"
go run ./cmd/migrate up
$env:SEED_ADMIN_USERNAME = "admin"
$env:SEED_ADMIN_EMAIL = "admin@dms.local"
$env:SEED_ADMIN_NAME = "Admin Demo"
$env:SEED_ADMIN_PASSWORD = "changeme123"
go run ./cmd/seed
```

- [ ] **Step 2: Run full test suite**

```bash
go vet ./...
go test -race ./...
go test -tags=integration ./...
cd web
npm run typecheck
npm run lint
npm run test  # vitest
npm run build
cd ..
```

Expected: all PASS.

- [ ] **Step 3: README sanity check**

```bash
grep -n "core_persons\|persons\|Persons" README.md
```

If any matches relate to schema/UI (not historical commit messages), update to `core_partner`/`partner`/`Partners`.

- [ ] **Step 4: Verify Definition of Done (spec Section 2)** — walk through 11 items, confirm each.

- [ ] **Step 5: Final commit**

```bash
git add README.md
git commit -m "docs(readme): update for v2 schema; verify all tests + clean reinit"
```

---

## Plan complete

All 21 tasks complete = Phase 1 v2 implemented and end-to-end verified. Repo is ready to be cloned as template for new clients — they get final schema from a single `0001_init.up.sql` migration without transition steps.

**Next:** Phase 2 (attachment module) per `project_dms2.md` roadmap.

## Self-Review

**Spec coverage check** (against spec Section 2 "In scope" capabilities):

| Spec capability | Plan task |
|---|---|
| Partner umbrella (kind ENUM, fields) | Tasks 1, 6, 7 |
| Partner CRUD endpoints | Tasks 7, 10, 14 |
| Bank account 1:N + default switching | Tasks 1, 8, 10 |
| Role Registry interface | Tasks 4, 5 |
| Role enumeration service | Tasks 9, 10 |
| Singular convention rename | Tasks 1, 11 |
| 4-column audit + trigger | Tasks 1, 3 |
| Single migration | Tasks 1, 2 |
| UI rename + extensions | Tasks 16-19 |
| Testing strategy | Tasks 2, 3, 5, 7-9, 13, 20, 21 |

All in-scope capabilities have at least one implementing task. No spec gaps.

**Placeholder scan:** No "TBD", "TODO" (other than informational "next steps"), no "implement later", no "fill in details", no "similar to Task N" — every step has explicit code or commands.

**Type consistency check:** `Kind`, `Partner`, `BankAccount`, `AttachedRole`, `RoleSpec`, `PartnerRoleProvider`, `RoleService`, `Service`, `Repository`, `Handler` — same names across Tasks 6-10. `partner.NewRepository(pool)` consistent. `partner.NewService(repo)`, `partner.NewRoleService(reg)`, `partner.NewHandler(svc, roleSvc)` consistent.

Plan ready for execution.
