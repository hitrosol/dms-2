# Phase 1 v2 — Partner Refactor + Role Registry + Audit Convention + Singular Table Naming

| Field | Value |
|---|---|
| Status | Draft (pending user review) |
| Date | 2026-05-22 |
| Author | brainstorming session |
| Scope | **Clean-slate redesign of Phase 1 Core MVP** sebelum modul Phase 2+ ditambah |
| Strategy | Rewrite `0001_init.up.sql` ke schema final; tidak ada migration transition steps |
| Predecessor | `docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md` (v1, **superseded by this spec**) |
| Why clean slate | Repo akan jadi template untuk multi-klien (HRIS, RME, ERP, NPO); klien baru harus dapat schema final dari 1 migration, bukan replay history |

## 1. Purpose & Vision

Phase 1 (Core MVP v1, COMPLETE 2026-05-21) menghasilkan identity primitive minimal — `core_persons` cukup untuk auth login, tapi tidak siap menampung modul domain (ERP, RME, HRIS, NPO) yang akan menempel ke identity.

**Phase 1 v2 menetapkan identity layer & convention baseline yang permanen** untuk semua modul domain ke depan, dengan empat perubahan terkait:

1. **Refactor `core_persons` → `core_partner`** sebagai umbrella identity yang menampung baik *person* maupun *organization*, mengikuti pattern Odoo `res.partner` yang sudah jadi referensi sejak v1.
2. **Tambah tabel `core_partner_bank_account`** (1:N) untuk identitas finansial partner — diperlukan oleh banyak modul masa depan (HRIS payroll, ERP AP, NPO refund).
3. **Tambah Role Registry di modulekit** sebagai mekanisme generic supaya modul domain bisa "menempelkan" role-nya ke partner tanpa core hardcode list role.
4. **Tetapkan convention baseline**: (a) semua tabel pakai nama **singular**; (b) semua entity table punya **4-column audit** (`created_at`, `created_by`, `updated_at`, `updated_by`) auto-fill via trigger.

**Filosofi yang dipegang:**

- Core agnostic terhadap role — core hanya tahu Partner, tidak pernah hardcode "Customer / Vendor / Patient / Employee / Donatur".
- Multi-role native — satu partner bisa concurrent jadi Customer, Vendor, Patient, Employee, Donor, dst. Tidak ada constraint role-exclusion.
- Profile table per role di modul masing-masing (`erp_trading_partner`, `rme_patient`, `hris_employee`, `npo_donor`, …) — FK ke `core_partner.id`. Core tidak tahu mereka ada.
- Convention sejak awal — singular table naming, 4-column audit, prefix per-modul. Tetap konsisten untuk seluruh project, bukan ditemukan saat modul kedua.

**Strategi clean-slate:**

`0001_init.up.sql` di-**rewrite langsung** ke schema target. Tidak ada migration `0002`, `0003`, `0004`. DB lokal v1 di-drop & re-init (datanya hanya 1 seed admin yang bisa di-recreate via `cmd/seed`). Hasil: setiap klien baru yang clone repo dapat schema final dari 1 file migration, tanpa transition steps yang tidak meaningful untuk fresh DB.

History "Phase 1 v1 → v2" tetap ada di `git log` (committed history), tidak hilang. Yang hilang hanya replay step-by-step di SQL — yang memang tidak meaningful untuk fresh DB clone.

## 2. Goals & Non-Goals

### In scope (Phase 1 v2)

| Capability | Description |
|---|---|
| Partner umbrella | `core_partner` table dengan `kind` ENUM (`'person'`, `'organization'`), field universal (name, email, phone, tax_id, address) + field kind-specific (gender/birth_date untuk person; legal_form/registration_no untuk organization). |
| Partner CRUD | REST endpoint untuk create/read/update/delete partner, filter by kind, search by name/email/tax_id/national_id. |
| Bank account 1:N | `core_partner_bank_account` table dengan default-flag, label, dan unique constraint "1 default per partner". |
| Role Registry | Optional interface `modulekit.PartnerRoleProvider` (Roles() + RolesForPartner()) + service untuk enumerate role attached ke partner secara paralel. |
| Singular convention | SEMUA tabel pakai nama singular (`core_user`, `core_partner`, `core_session`, dll). Set sebagai convention permanen untuk seluruh project. |
| Audit columns | Semua entity table punya `created_by` + `updated_by` selain `created_at` + `updated_at`. Trigger `set_audit_columns()` auto-fill dari `app.current_user_id` session var. Middleware HTTP set session var per-request. |
| Single migration | `0001_init.up.sql` final, idempotent, mencakup seluruh schema target. `0001_init.down.sql` reverse. |
| UI rename + ekstensi | Folder + komponen `persons/` → `partners/`. Halaman detail partner dengan tabs (Identitas / Bank / Role). Form kind-aware (stepper). |
| Testing | Existing test v1 di-update ke nama baru + test baru untuk kind validation, bank account CRUD, role registry, audit trigger. |

### Out of scope (Phase 1 v2)

- Tabel role-profile apapun (`erp_trading_partner`, `rme_patient`, `hris_employee`, `npo_donor`) — dibangun di modul domain masing-masing
- Konsep Insurance / Payer / Guarantor — Phase RME
- Multi-address per partner — Phase HRIS atau saat 2+ use case nyata muncul
- Multi-currency, IBAN, SWIFT untuk bank account — saat vendor luar negeri nyata
- Partner merge / dedupe workflow — saat data duplikat jadi masalah operasional
- Partner hierarchy navigation UI (parent → children tree) — kolom `parent_id` ada, UI khusus tidak
- Address autocomplete, NIK validation API, NPWP format validator service-side — polish, nanti
- Soft delete via `deleted_at` — pakai `active=false` dulu
- Email verification, partner self-service portal — bukan MVP
- Migration "incremental dari v1" — out (clean slate, drop & re-init)

### Definition of Done (Phase 1 v2)

1. `0001_init.up.sql` final, jalan idempotent di fresh DB. `0001_init.down.sql` rollback ke empty state.
2. Test v1 yang ada (unit + integration + Playwright smoke) lulus setelah rename & re-init.
3. Test baru lulus untuk: partner kind-specific CHECK constraint, bank account CRUD + default switching transactional, role registry enumerate paralel + skip-on-error, audit trigger auto-fill dari session var.
4. Admin bisa via UI: create partner person + organization, CRUD bank account, set-default bank, lihat tab Role (kosong di v2 karena belum ada modul role provider).
5. Tidak ada lagi `core_persons`, `core_users`, `core_groups`, dst. (plural) di schema; semua singular.
6. Login flow tetap berfungsi setelah `cmd/seed` re-run (regression — admin login + forced change password + session works).
7. Permission code `core.person.*` tidak ada lagi; semua jadi `core.partner.*`.
8. 4-column audit terisi otomatis di semua entity table saat INSERT/UPDATE (test dengan SET session var).
9. Quickstart README masih akurat (re-init DB lokal dengan command yang sama).
10. Docker build sukses; CI green.
11. Repo siap di-clone & jalan untuk klien baru: `docker compose up -d postgres && go run ./cmd/migrate up && go run ./cmd/seed && go run ./cmd/server` → working stack tanpa transition step manual apa pun.

## 3. High-Level Architecture

### Component map (perubahan vs. v1)

```
internal/modules/core/
├── partner/                          (RENAMED from person/)
│   ├── model.go                      (Partner, BankAccount struct)
│   ├── repository.go                 (CRUD + bank account methods)
│   ├── repository_int_test.go
│   ├── service.go                    (validasi kind-specific, default-switching)
│   ├── service_test.go
│   ├── role_service.go               (NEW — Role enumeration via Registry)
│   ├── role_service_test.go          (NEW)
│   ├── handler.go                    (REST: partner + bank + roles endpoint)
│   └── handler_test.go
├── module.go                         (UPDATED: register partner module, permissions rename, all-singular table refs)
└── migrations/
    ├── 0001_init.up.sql              (REWRITTEN — final schema target)
    └── 0001_init.down.sql            (REWRITTEN — reverse final schema)

internal/platform/modulekit/
├── module.go                         (existing)
├── role.go                           (NEW — RoleSpec, PartnerRoleProvider interface)
├── registry.go                       (UPDATED — helper untuk collect providers)
└── role_test.go                      (NEW)

internal/platform/httpserver/middleware/
└── session.go                        (UPDATED — set app.current_user_id session var per-request)

web/src/features/core/
├── partners/                         (RENAMED from persons/)
│   ├── List.tsx                      (filter kind, badges role count)
│   ├── Detail.tsx                    (tabs: Identitas / Bank / Role)
│   ├── Form.tsx                      (kind-aware stepper)
│   ├── BankAccountList.tsx           (NEW)
│   ├── BankAccountForm.tsx           (NEW)
│   ├── RolePanel.tsx                 (NEW — fetch & render attached roles)
│   ├── types.ts
│   ├── api.ts
│   └── route.tsx

web/src/api/
└── partners.ts                       (RENAMED from persons.ts)
```

### Data flow — enumerate partner roles

```
GET /api/v1/partner/42/role
  │
  ▼
handler (partner.handler.GetRoles)
  │
  ▼
service (partner.RoleService.AttachedRoles(ctx, 42))
  │
  ├──► [paralel via goroutine]
  │     ├── erp.Module.RolesForPartner(ctx, 42)  → ["erp.customer"]
  │     ├── rme.Module.RolesForPartner(ctx, 42)  → ["rme.patient"]
  │     ├── hris.Module.RolesForPartner(ctx, 42) → []
  │     └── npo.Module.RolesForPartner(ctx, 42)  → []
  │
  ▼
aggregate + substitusi {partner_id} di ProfileURL
  │
  ▼
[
  { code: "erp.customer", label: "Customer", profile_url: "/erp/customer/42", icon: "shopping-cart" },
  { code: "rme.patient",  label: "Pasien",   profile_url: "/rme/patient/42",  icon: "stethoscope" }
]
```

## 4. Data Model — Final Schema

Semua table singular. Semua entity table punya 4-column audit. Junction tables pakai `granted_at`/`granted_by` saja. Append-only tables (`core_audit_log`, `core_session`) tidak punya 4-column audit (sudah punya field actor sendiri).

### ENUM types

```sql
CREATE TYPE partner_kind AS ENUM ('person', 'organization');
```

### Trigger function (global, dibuat sekali)

```sql
CREATE OR REPLACE FUNCTION set_audit_columns() RETURNS trigger AS $$
DECLARE
  uid BIGINT := NULLIF(current_setting('app.current_user_id', TRUE), '')::BIGINT;
BEGIN
  IF TG_OP = 'INSERT' THEN
    NEW.created_by := uid;
    NEW.created_at := COALESCE(NEW.created_at, NOW());
  END IF;
  NEW.updated_by := uid;
  NEW.updated_at := NOW();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
```

### Tabel `core_partner`

```sql
CREATE TABLE core_partner (
  id              BIGSERIAL PRIMARY KEY,
  kind            partner_kind NOT NULL,

  -- Universal
  name            VARCHAR(255) NOT NULL,
  display_name    VARCHAR(255),
  email           VARCHAR(255),
  phone           VARCHAR(50),
  tax_id          VARCHAR(50),            -- NPWP (string bebas format)
  website         VARCHAR(255),
  notes           TEXT,
  active          BOOLEAN NOT NULL DEFAULT TRUE,

  -- Address (flat fields; multi-address ditunda)
  address_line    VARCHAR(500),
  city            VARCHAR(100),
  province        VARCHAR(100),
  postal_code     VARCHAR(20),
  country_code    CHAR(2) DEFAULT 'ID',

  -- Person-only (NULL kalau kind='organization')
  gender          VARCHAR(10),            -- 'male', 'female', 'other'
  birth_date      DATE,
  birth_place     VARCHAR(100),
  national_id     VARCHAR(20),            -- NIK (16 digit Indonesia)

  -- Organization-only (NULL kalau kind='person')
  legal_form      VARCHAR(50),            -- 'PT', 'CV', 'Yayasan', 'Koperasi', 'UD', dll
  registration_no VARCHAR(100),           -- NIB / akta notaris
  established_at  DATE,
  parent_id       BIGINT REFERENCES core_partner(id) ON DELETE SET NULL,

  -- Localization
  lang            VARCHAR(10),            -- 'id', 'en'
  timezone        VARCHAR(50),            -- 'Asia/Jakarta'

  -- Audit
  created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by      BIGINT,                 -- FK ditambah setelah core_user dibuat
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by      BIGINT,

  CONSTRAINT partner_kind_person_fields CHECK (
    kind = 'organization' OR (
      legal_form IS NULL AND registration_no IS NULL
      AND established_at IS NULL AND parent_id IS NULL
    )
  ),
  CONSTRAINT partner_kind_org_fields CHECK (
    kind = 'person' OR (
      gender IS NULL AND birth_date IS NULL
      AND birth_place IS NULL AND national_id IS NULL
    )
  )
);

CREATE INDEX idx_core_partner_kind        ON core_partner(kind) WHERE active;
CREATE INDEX idx_core_partner_email       ON core_partner(LOWER(email)) WHERE email IS NOT NULL;
CREATE INDEX idx_core_partner_tax_id      ON core_partner(tax_id) WHERE tax_id IS NOT NULL;
CREATE INDEX idx_core_partner_national_id ON core_partner(national_id) WHERE national_id IS NOT NULL;
CREATE INDEX idx_core_partner_parent      ON core_partner(parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX idx_core_partner_active      ON core_partner(active);
```

### Tabel `core_partner_bank_account`

```sql
CREATE TABLE core_partner_bank_account (
  id           BIGSERIAL PRIMARY KEY,
  partner_id   BIGINT NOT NULL REFERENCES core_partner(id) ON DELETE CASCADE,
  bank_name    VARCHAR(100) NOT NULL,
  account_no   VARCHAR(50)  NOT NULL,
  holder_name  VARCHAR(255) NOT NULL,
  label        VARCHAR(50),
  is_default   BOOLEAN NOT NULL DEFAULT FALSE,
  active       BOOLEAN NOT NULL DEFAULT TRUE,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by   BIGINT,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by   BIGINT
);

CREATE INDEX idx_core_partner_bank_account_partner
  ON core_partner_bank_account(partner_id) WHERE active;

CREATE UNIQUE INDEX uq_core_partner_bank_account_default
  ON core_partner_bank_account(partner_id) WHERE is_default AND active;
```

### Tabel `core_user`

```sql
CREATE TABLE core_user (
  id                   BIGSERIAL PRIMARY KEY,
  partner_id           BIGINT NOT NULL UNIQUE REFERENCES core_partner(id) ON DELETE RESTRICT,
  username             VARCHAR(64) NOT NULL UNIQUE,
  password_hash        VARCHAR(255) NOT NULL,
  active               BOOLEAN NOT NULL DEFAULT TRUE,
  must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
  last_login_at        TIMESTAMPTZ,
  failed_attempts      INT NOT NULL DEFAULT 0,
  locked_until         TIMESTAMPTZ,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by           BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by           BIGINT REFERENCES core_user(id) ON DELETE SET NULL
);
CREATE INDEX idx_core_user_active ON core_user(active);

-- Setelah core_user exists, tambah FK ke core_partner.created_by/updated_by:
ALTER TABLE core_partner
  ADD CONSTRAINT core_partner_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES core_user(id) ON DELETE SET NULL,
  ADD CONSTRAINT core_partner_updated_by_fkey
    FOREIGN KEY (updated_by) REFERENCES core_user(id) ON DELETE SET NULL;

ALTER TABLE core_partner_bank_account
  ADD CONSTRAINT core_partner_bank_account_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES core_user(id) ON DELETE SET NULL,
  ADD CONSTRAINT core_partner_bank_account_updated_by_fkey
    FOREIGN KEY (updated_by) REFERENCES core_user(id) ON DELETE SET NULL;

-- Trigger: core_user.partner_id wajib kind=person
CREATE OR REPLACE FUNCTION core_user_partner_must_be_person() RETURNS trigger AS $$
BEGIN
  IF (SELECT kind FROM core_partner WHERE id = NEW.partner_id) != 'person' THEN
    RAISE EXCEPTION 'core_user.partner_id must reference a partner with kind=person (got %)',
      (SELECT kind FROM core_partner WHERE id = NEW.partner_id);
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_core_user_partner_kind
  BEFORE INSERT OR UPDATE OF partner_id ON core_user
  FOR EACH ROW EXECUTE FUNCTION core_user_partner_must_be_person();
```

### Tabel `core_session`

```sql
CREATE TABLE core_session (
  id            BYTEA PRIMARY KEY,
  user_id       BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  user_agent    TEXT,
  ip_address    INET,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  expires_at    TIMESTAMPTZ NOT NULL,
  revoked_at    TIMESTAMPTZ
);
CREATE INDEX idx_core_session_user   ON core_session(user_id);
CREATE INDEX idx_core_session_active ON core_session(expires_at) WHERE revoked_at IS NULL;
```

Tidak ada 4-column audit — session adalah append-only event-like entity, sudah punya `user_id`.

### Tabel `core_group`, `core_user_group`, `core_group_implication`, `core_permission`, `core_group_permission`

```sql
CREATE TABLE core_group (
  id          BIGSERIAL PRIMARY KEY,
  code        VARCHAR(100) NOT NULL UNIQUE,
  name        VARCHAR(255) NOT NULL,
  description TEXT,
  is_system   BOOLEAN NOT NULL DEFAULT FALSE,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by  BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by  BIGINT REFERENCES core_user(id) ON DELETE SET NULL
);

CREATE TABLE core_user_group (
  user_id    BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  group_id   BIGINT NOT NULL REFERENCES core_group(id) ON DELETE CASCADE,
  granted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  granted_by BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  PRIMARY KEY (user_id, group_id)
);
CREATE INDEX idx_core_user_group_group ON core_user_group(group_id);

CREATE TABLE core_group_implication (
  group_id          BIGINT NOT NULL REFERENCES core_group(id) ON DELETE CASCADE,
  implied_group_id  BIGINT NOT NULL REFERENCES core_group(id) ON DELETE CASCADE,
  PRIMARY KEY (group_id, implied_group_id),
  CHECK (group_id <> implied_group_id)
);
CREATE INDEX idx_core_group_implication_implied ON core_group_implication(implied_group_id);

CREATE TABLE core_permission (
  code        VARCHAR(200) PRIMARY KEY,
  module      VARCHAR(50)  NOT NULL,
  resource    VARCHAR(100) NOT NULL,
  action      VARCHAR(100) NOT NULL,
  description TEXT,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by  BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by  BIGINT REFERENCES core_user(id) ON DELETE SET NULL
);

CREATE TABLE core_group_permission (
  group_id        BIGINT NOT NULL REFERENCES core_group(id) ON DELETE CASCADE,
  permission_code VARCHAR(200) NOT NULL REFERENCES core_permission(code) ON DELETE CASCADE,
  granted_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  granted_by      BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  PRIMARY KEY (group_id, permission_code)
);
CREATE INDEX idx_core_group_permission_perm ON core_group_permission(permission_code);
```

### Tabel `core_menu`, `core_setting`, `core_module`

```sql
CREATE TABLE core_menu (
  code             VARCHAR(200) PRIMARY KEY,
  parent_code      VARCHAR(200) REFERENCES core_menu(code) ON DELETE CASCADE,
  label            VARCHAR(255) NOT NULL,
  icon             VARCHAR(100),
  route            VARCHAR(500),
  sequence         INT NOT NULL DEFAULT 0,
  is_app           BOOLEAN NOT NULL DEFAULT FALSE,
  require_groups   TEXT[],
  require_perms    TEXT[],
  module           VARCHAR(50) NOT NULL,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by       BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by       BIGINT REFERENCES core_user(id) ON DELETE SET NULL
);
CREATE INDEX idx_core_menu_parent ON core_menu(parent_code);

CREATE TABLE core_setting (
  key         VARCHAR(200) PRIMARY KEY,
  value       TEXT,
  module      VARCHAR(50) NOT NULL,
  data_type   VARCHAR(20) NOT NULL,    -- 'string', 'int', 'bool', 'json', 'duration'
  description TEXT,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by  BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by  BIGINT REFERENCES core_user(id) ON DELETE SET NULL
);

CREATE TABLE core_module (
  name       VARCHAR(50) PRIMARY KEY,
  version    VARCHAR(50) NOT NULL,
  installed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  checksum   TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by BIGINT REFERENCES core_user(id) ON DELETE SET NULL
);
```

### Tabel `core_audit_log` (unchanged dari v1 selain rename FK)

```sql
CREATE TABLE core_audit_log (
  id              BIGSERIAL,
  at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  actor_user_id   BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  action          VARCHAR(100) NOT NULL,
  entity_type     VARCHAR(100),
  entity_id       VARCHAR(200),
  ip_address      INET,
  user_agent      TEXT,
  before          JSONB,
  after           JSONB,
  metadata        JSONB,
  PRIMARY KEY (id, at)
) PARTITION BY RANGE (at);

-- Initial partitions dibuat oleh aplikasi (helper function partisi bulanan, existing v1)
CREATE INDEX idx_core_audit_log_actor ON core_audit_log(actor_user_id, at DESC);
CREATE INDEX idx_core_audit_log_entity ON core_audit_log(entity_type, entity_id, at DESC);
```

Tidak ada 4-column audit — log adalah append-only event stream, sudah punya `actor_user_id`.

### Attach trigger ke semua entity tables

```sql
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_partner
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_partner_bank_account
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_user
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_group
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_permission
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_menu
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_setting
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_module
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();
-- Junction tables & append-only tables: tidak ada trigger
```

### Convention summary (locked permanent untuk seluruh project)

1. **Singular table names** — `core_user`, bukan `core_users`. Berlaku untuk semua modul masa depan.
2. **Module prefix** — `core_*`, `erp_*`, `hris_*`, `rme_*`, `npo_*`. Tetap dari v1.
3. **Entity table audit columns** — `created_at`, `created_by`, `updated_at`, `updated_by` + trigger `set_audit_columns()`. Wajib untuk semua tabel non-junction & non-append-only.
4. **Junction tables** — pakai `granted_at` + `granted_by` (atau `linked_at` + `linked_by` sesuai konteks), tidak punya 4-column audit.
5. **Append-only event tables** — punya field actor sendiri (mis. `actor_user_id`), tidak punya 4-column audit, tidak punya trigger.
6. **URL path resource singular** — `/api/v1/partner`, `/api/v1/user`. Konsisten dengan naming tabel.

## 5. Migration Strategy — Single Init

**Tidak ada migration transition.** `0001_init.up.sql` ditulis ulang ke schema final.

### File `0001_init.up.sql` — outline

```sql
BEGIN;

-- Extensions
CREATE EXTENSION IF NOT EXISTS citext;

-- ENUM types
CREATE TYPE partner_kind AS ENUM ('person', 'organization');

-- Trigger function (global, dipakai banyak tabel)
CREATE OR REPLACE FUNCTION set_audit_columns() RETURNS trigger AS $$
DECLARE
  uid BIGINT := NULLIF(current_setting('app.current_user_id', TRUE), '')::BIGINT;
BEGIN
  IF TG_OP = 'INSERT' THEN
    NEW.created_by := uid;
    NEW.created_at := COALESCE(NEW.created_at, NOW());
  END IF;
  NEW.updated_by := uid;
  NEW.updated_at := NOW();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ─────────────────────────────────────────────────────────
-- Identity
-- ─────────────────────────────────────────────────────────
CREATE TABLE core_partner (...);                 -- as in Section 4
CREATE TABLE core_partner_bank_account (...);    -- as in Section 4
CREATE TABLE core_user (...);                    -- as in Section 4

-- FK ke core_user untuk audit columns yang created before core_user existed
ALTER TABLE core_partner ADD CONSTRAINT ...;
ALTER TABLE core_partner_bank_account ADD CONSTRAINT ...;

-- core_user.partner_id kind=person trigger
CREATE FUNCTION core_user_partner_must_be_person() ...;
CREATE TRIGGER trg_core_user_partner_kind ...;

-- ─────────────────────────────────────────────────────────
-- Sessions
-- ─────────────────────────────────────────────────────────
CREATE TABLE core_session (...);

-- ─────────────────────────────────────────────────────────
-- RBAC
-- ─────────────────────────────────────────────────────────
CREATE TABLE core_group (...);
CREATE TABLE core_user_group (...);
CREATE TABLE core_group_implication (...);
CREATE TABLE core_permission (...);
CREATE TABLE core_group_permission (...);

-- ─────────────────────────────────────────────────────────
-- Menu / Setting / Module
-- ─────────────────────────────────────────────────────────
CREATE TABLE core_menu (...);
CREATE TABLE core_setting (...);
CREATE TABLE core_module (...);

-- ─────────────────────────────────────────────────────────
-- Audit log (partitioned)
-- ─────────────────────────────────────────────────────────
CREATE TABLE core_audit_log (...) PARTITION BY RANGE (at);

-- Attach trigger ke semua entity tables
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_partner ...;
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_partner_bank_account ...;
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_user ...;
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_group ...;
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_permission ...;
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_menu ...;
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_setting ...;
CREATE TRIGGER trg_audit BEFORE INSERT OR UPDATE ON core_module ...;

COMMIT;
```

### File `0001_init.down.sql` — outline

Reverse complete: DROP semua tabel, DROP type ENUM, DROP function trigger. Idempotent (`DROP ... IF EXISTS`).

### Re-init lokal user

Untuk DB lokal Phase 1 v1 existing kamu:

```powershell
# Drop & re-create DB
docker compose down postgres
docker compose up -d postgres
# (atau: DROP DATABASE dms; CREATE DATABASE dms; via psql)

# Apply migration baru
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
go run ./cmd/migrate up

# Re-seed admin
$env:SEED_ADMIN_USERNAME = "admin"
$env:SEED_ADMIN_EMAIL = "admin@dms.local"
$env:SEED_ADMIN_NAME = "Admin Demo"
$env:SEED_ADMIN_PASSWORD = "changeme123"
go run ./cmd/seed
```

Total ~30 detik. Data hilang: 1 seed admin (regenerated by `cmd/seed`).

### Middleware change (Go)

`internal/platform/httpserver/middleware/session.go` — setelah authenticate user, set Postgres session var. Acquire conn dari pool, simpan di request context, repo ambil conn dari context untuk semua query di request itu.

```go
func SetUserContextVar(db *pgxpool.Pool) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            user := UserFromContext(r.Context())
            if user == nil {
                next.ServeHTTP(w, r)
                return
            }
            conn, err := db.Acquire(r.Context())
            if err != nil {
                slog.WarnContext(r.Context(), "failed to acquire conn for audit context", "err", err)
                next.ServeHTTP(w, r)
                return
            }
            defer conn.Release()
            _, err = conn.Exec(r.Context(),
                "SELECT set_config('app.current_user_id', $1, false)",
                strconv.FormatInt(user.ID, 10))
            if err != nil {
                slog.WarnContext(r.Context(), "failed to set app.current_user_id", "err", err)
            }
            r = r.WithContext(WithConn(r.Context(), conn))
            next.ServeHTTP(w, r)
        })
    }
}
```

Repository diubah untuk ambil conn dari context (kalau ada), fallback ke pool kalau tidak ada.

**Catatan untuk `cmd/seed` & `cmd/migrate`:** dijalankan tanpa user context, jadi `app.current_user_id` kosong. Audit columns akan NULL → diterima (FK SET NULL). Tidak crash.

## 6. Role Registry Mechanism

### Interface di modulekit

```go
// internal/platform/modulekit/role.go
package modulekit

import "context"

type RoleSpec struct {
    Code        string  // "rme.patient", "erp.customer", "hris.employee", "npo.donor"
    Label       string  // "Pasien", "Customer", "Karyawan", "Donatur"
    Description string
    PartnerKind string  // "person", "organization", atau "" untuk dua-duanya
    ProfileURL  string  // pattern dengan {partner_id} placeholder
    Icon        string  // lucide icon name (optional)
}

// Optional interface — modul yang punya role implement ini.
// Modul tanpa role (mis. attachment, dms) skip.
type PartnerRoleProvider interface {
    Roles() []RoleSpec
    RolesForPartner(ctx context.Context, partnerID int64) ([]string, error)
}
```

`Module` interface utama TIDAK ditambahkan method ini — pakai type assertion saja.

### Service di core/partner

```go
// internal/modules/core/partner/role_service.go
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

type RoleService struct {
    registry *modulekit.Registry
}

func NewRoleService(reg *modulekit.Registry) *RoleService {
    return &RoleService{registry: reg}
}

func (s *RoleService) AttachedRoles(ctx context.Context, partnerID int64) ([]AttachedRole, error) {
    providers := s.collectProviders()  // walk registry, filter modules yang implement PartnerRoleProvider

    type result struct {
        moduleName string
        codes      []string
        err        error
    }
    results := make([]result, len(providers))

    var wg sync.WaitGroup
    for i, p := range providers {
        wg.Add(1)
        go func(i int, mod modulekit.Module, prov modulekit.PartnerRoleProvider) {
            defer wg.Done()
            codes, err := prov.RolesForPartner(ctx, partnerID)
            results[i] = result{mod.Name(), codes, err}
        }(i, providers[i].mod, providers[i].prov)
    }
    wg.Wait()

    var attached []AttachedRole
    for _, r := range results {
        if r.err != nil {
            slog.ErrorContext(ctx, "RolesForPartner failed",
                "module", r.moduleName, "error", r.err)
            continue
        }
        for _, code := range r.codes {
            spec := s.findSpec(r.moduleName, code)
            if spec == nil { continue }
            attached = append(attached, AttachedRole{
                Code:       code,
                Label:      spec.Label,
                Icon:       spec.Icon,
                ProfileURL: strings.ReplaceAll(spec.ProfileURL,
                    "{partner_id}", strconv.FormatInt(partnerID, 10)),
            })
        }
    }
    return attached, nil
}
```

### Modul core tidak declare role

Partner package tidak implement `PartnerRoleProvider`. Core agnostic role.

### Testing dengan fake module

```go
type fakeRoleMod struct {
    name     string
    roles    []modulekit.RoleSpec
    attached map[int64][]string
    err      error
}

func (f *fakeRoleMod) Name() string                  { return f.name }
func (f *fakeRoleMod) Roles() []modulekit.RoleSpec   { return f.roles }
func (f *fakeRoleMod) RolesForPartner(ctx context.Context, id int64) ([]string, error) {
    if f.err != nil { return nil, f.err }
    return f.attached[id], nil
}

// Test cases:
// - 2 fake modules, partner 42 has roles in both → merged correctly
// - 1 module returns error → log + skip, other modules' results still returned
// - 0 modules → empty result, no error
// - Parallel execution → all goroutines complete
```

## 7. API Surface

### Endpoint shape (semua path singular)

| Method | Path | Permission | Catatan |
|---|---|---|---|
| GET | `/api/v1/partner` | `core.partner.read` | Filter `?kind=person\|organization&search=…&active=…` |
| GET | `/api/v1/partner/{id}` | `core.partner.read` | |
| POST | `/api/v1/partner` | `core.partner.write` | Discriminated by `kind` |
| PATCH | `/api/v1/partner/{id}` | `core.partner.write` | |
| DELETE | `/api/v1/partner/{id}` | `core.partner.delete` | Soft via `active=false`; `?hard=true` untuk hard delete |
| GET | `/api/v1/partner/{id}/role` | `core.partner.read` | Enumerate attached roles via Role Registry |
| GET | `/api/v1/partner/{id}/bank-account` | `core.partner.read` | Default first, lalu created_at desc |
| POST | `/api/v1/partner/{id}/bank-account` | `core.partner.write` | |
| PATCH | `/api/v1/partner/{id}/bank-account/{bank_id}` | `core.partner.write` | |
| DELETE | `/api/v1/partner/{id}/bank-account/{bank_id}` | `core.partner.write` | Soft (active=false); `?hard=true` butuh `core.partner.delete` |
| POST | `/api/v1/partner/{id}/bank-account/{bank_id}:set-default` | `core.partner.write` | Atomic: unset old + set new dalam transaction |

### Payload shape — POST /api/v1/partner

```json
{
  "kind": "person",
  "name": "Budi Santoso",
  "display_name": "Pak Budi",
  "email": "budi@example.com",
  "phone": "+62-812-3456-7890",
  "tax_id": "09.123.456.7-001.000",
  "address": {
    "line": "Jl. Sudirman No. 1",
    "city": "Jakarta",
    "province": "DKI Jakarta",
    "postal_code": "12190",
    "country_code": "ID"
  },
  "person": {
    "gender": "male",
    "birth_date": "1985-03-15",
    "birth_place": "Bandung",
    "national_id": "3175031503850001"
  },
  "lang": "id",
  "timezone": "Asia/Jakarta",
  "active": true
}
```

Untuk `kind=organization`, ganti `person` block dengan `organization`:

```json
{
  "kind": "organization",
  "name": "PT Maju Jaya",
  "organization": {
    "legal_form": "PT",
    "registration_no": "AHU-12345.AH.01.01.TAHUN.2020",
    "established_at": "2015-06-01",
    "parent_id": null
  }
}
```

**Server validation:** kalau `kind=person`, presence of `organization` block → 400 BAD_REQUEST. Sebaliknya juga.

### Response envelope

Tetap `{ "data": {...} }` atau `{ "error": { "code": "...", "message": "..." } }`.

## 8. UI Changes

### File rename (find-replace mekanis)

```
web/src/features/core/persons/  →  web/src/features/core/partners/
web/src/api/persons.ts          →  web/src/api/partners.ts
```

Plus rename komponen, types, hooks, routes — semua referensi `Person`/`person` jadi `Partner`/`partner`.

### Halaman & komponen

| Halaman | Path | Perubahan |
|---|---|---|
| List | `/admin/partner` | Filter dropdown Person/Organization/All. Kolom kind icon. Kolom "Role count". |
| Create | `/admin/partner/new` | Stepper: pilih kind dulu, lalu form kind-specific. |
| Detail | `/admin/partner/{id}` | Tabs: **Identitas**, **Bank**, **Role**. |
| Detail → Bank | `/admin/partner/{id}/bank` | List + tombol "Tambah" + action "Set as default". |
| Detail → Role | `/admin/partner/{id}/role` | Render role panel (kosong di v2). |
| Sidebar menu | — | "Persons" → "Partners". |

Komponen baru: `<PartnerKindBadge>`, `<PartnerForm>` (discriminated union via zod), `<BankAccountList>`, `<BankAccountForm>`, `<BankAccountSetDefaultButton>`, `<PartnerRolePanel>`.

### Form validation (zod)

```typescript
const PartnerSchema = z.discriminatedUnion('kind', [
  z.object({
    kind: z.literal('person'),
    name: z.string().min(2).max(255),
    email: z.string().email().optional(),
    person: z.object({
      gender: z.enum(['male', 'female', 'other']).optional(),
      birth_date: z.string().date().optional(),
      birth_place: z.string().max(100).optional(),
      national_id: z.string().regex(/^\d{16}$/).optional(),
    }).optional(),
    // ... universal fields
  }),
  z.object({
    kind: z.literal('organization'),
    name: z.string().min(2).max(255),
    organization: z.object({
      legal_form: z.string().max(50).optional(),
      registration_no: z.string().max(100).optional(),
      established_at: z.string().date().optional(),
      parent_id: z.number().int().positive().optional(),
    }).optional(),
    // ... universal fields
  }),
]);
```

## 9. Testing Strategy

| Layer | Test |
|---|---|
| Migration `0001_init` | Integration di testcontainer Postgres: run up → verify semua tabel + ENUM + trigger created. Run down → verify clean state. Run up → down → up = idempotent. |
| Partner repository | Unit + integration: CRUD by kind, filter by kind, search by name/email/tax_id/national_id, kind-specific fields validation. |
| Partner service | Validasi kind-specific fields, reject mismatch. |
| Bank account | Integration: CRUD, default-switching atomic via transaction (unset old + set new), unique partial index enforce 1 default. |
| Role registry | Unit: 2 fake modules, partner has roles in both, assert merge. 1 module error → log + skip. 0 modules → empty. Paralel completion. |
| Audit trigger | Integration: SET app.current_user_id, INSERT/UPDATE partner & bank & user & group, assert created_by/updated_by terisi. Tanpa session var, assert NULL (no crash). Test untuk semua 8 entity tables. |
| Middleware session var | Integration: handler dummy `SELECT current_setting('app.current_user_id')` setelah middleware, assert value match user.ID. Tanpa user (anonymous request), assert empty. |
| `core_user.partner_id` kind trigger | Integration: insert user dengan partner_id yang punya kind='organization' → RAISE EXCEPTION. |
| Partner handler | HTTP test: POST kind=person dengan `organization` block → 400. List filter by kind. Bank CRUD endpoints. Role enumeration endpoint. |
| Frontend unit (vitest) | Form validation discriminated union (reject mismatch). Role panel loading/empty/error state. Bank default switching optimistic update. |
| E2E (Playwright) | Existing smoke (login + change password) tetap lulus. Tambah skenario: create partner person + organization, tambah 2 bank account & set-default switch, lihat role panel kosong dengan message "Belum ada role". |

## 10. Risk & Mitigation

| Risiko | Mitigation |
|---|---|
| DB lokal v1 data hilang setelah re-init | Disclosure: data v1 hanya 1 seed admin yang auto-regenerated. Tidak ada production deployment yang harus di-preserve. Re-init step ada di Section 5. |
| `0001_init.up.sql` jadi sangat besar | Pakai banner comment `-- ─── Section ───` untuk organize. Akan ~600 baris, tapi flat & linear; mudah review. |
| Trigger `set_audit_columns()` punya ordering issue dengan FK ke `core_user` | Strategy: create tables tanpa FK created_by/updated_by → create core_user → add FK constraints via ALTER. Dalam 1 transaction COMMIT, semua valid. |
| `cmd/seed` & `cmd/migrate` jalan tanpa user context → audit NULL | Diterima (FK SET NULL allowed). Seed admin punya `created_by=NULL`, `updated_by=NULL`. Tidak crash. |
| Connection acquisition di middleware menambah overhead / pool exhaustion | Pool size default 20; 1 conn per request normal pattern. Plan implementasi profile kalau ada concern. Repos refactored untuk ambil conn dari context. |
| `SET app.current_user_id` lupa di middleware → audit NULL | Test khusus middleware integration. Fallback NULL diterima (no crash). Log warning di middleware. |
| Existing v1 test references nama plural / `core_persons` | Find-replace sistematis. Diintegrasi ke plan implementation sebagai task tersendiri. |
| Refactor Go: ~80-120 file disentuh | Phase 1 v1 di `main` tanpa branch lain aktif. Lakukan dalam beberapa PR per package (migration → repo → service → handler → web). |
| `0001_init.down.sql` jadi besar & order-sensitive (FK drop sebelum table drop) | DROP dengan CASCADE di tabel parent, urutan reverse dari up. Test integrasi up→down→up. |
| Klien yang clone repo bingung "kenapa schema langsung lengkap (tidak ada migration history)?" | Catat di README: schema final dari v1 redesign. Git log punya history. Convention "1 init migration" cocok untuk template. |

## 11. Out of Scope (re-stated for clarity)

| Item | Phase mana |
|---|---|
| Tabel role-profile (`erp_trading_partner`, `rme_patient`, `hris_employee`, `npo_donor`) | Di phase masing-masing modul |
| Konsep Insurance / Payer / Guarantor | Phase RME |
| Multi-address per partner | Phase HRIS atau saat 2+ use case nyata muncul |
| Multi-currency, IBAN, SWIFT untuk bank account | Saat ada vendor luar negeri nyata |
| Partner merge / dedupe workflow | Saat data duplikat jadi masalah operasional |
| Partner hierarchy UI (parent tree) | `parent_id` ada di kolom, UI khusus tidak |
| NIK validation API, NPWP format validator service | Polish |
| Soft delete via `deleted_at` | Pakai `active=false` dulu |
| Email verification, partner portal | Bukan MVP |
| Partner avatar/photo upload | Tunggu Phase 2 attachment module |
| Audit columns di junction tables | Pakai `granted_at` + `granted_by` existing |
| Incremental migration dari v1 | Out (clean slate, drop & re-init) |

## 12. References

- v1 spec: `docs/superpowers/specs/2026-05-21-platform-core-mvp-design.md` (superseded by this spec)
- v1 plan: `docs/superpowers/plans/2026-05-21-platform-core-mvp.md` (49 tasks, executed; some tasks now superseded)
- Odoo 19.0 `addons/base/models/res_partner.py` — single-table umbrella dengan `is_company` boolean (kita pakai `kind` ENUM untuk explicit)
- Odoo 19.0 `addons/base/models/res_partner_bank.py` — bank account 1:N reference
- "Data Model Patterns" — David Hay (Party Model bab 2-3) — academic foundation untuk umbrella entity
- "The Data Model Resource Book" — Len Silverston Vol. 1 ch. 2 (Person and Organization) — referensi orthogonal role attachment

---

**End of spec. Implementation plan akan disusun terpisah via skill `superpowers:writing-plans` setelah spec ini di-review user.**
