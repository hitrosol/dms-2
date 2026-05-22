BEGIN;

-- ─────────────────────────────────────────────────────────
-- Extensions
-- ─────────────────────────────────────────────────────────
CREATE EXTENSION IF NOT EXISTS citext;

-- ─────────────────────────────────────────────────────────
-- ENUM types
-- ─────────────────────────────────────────────────────────
CREATE TYPE partner_kind AS ENUM ('person', 'organization');

-- ─────────────────────────────────────────────────────────
-- Trigger function (global, auto-fill 4-column audit)
-- ─────────────────────────────────────────────────────────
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
-- Identity: core_partner (umbrella, umbrella for person/organization)
-- ─────────────────────────────────────────────────────────
CREATE TABLE core_partner (
  id              BIGSERIAL PRIMARY KEY,
  kind            partner_kind NOT NULL,

  -- Universal fields
  name            VARCHAR(255) NOT NULL,
  display_name    VARCHAR(255),
  email           CITEXT,
  phone           VARCHAR(50),
  tax_id          VARCHAR(50),
  website         VARCHAR(255),
  notes           TEXT,
  active          BOOLEAN NOT NULL DEFAULT TRUE,

  -- Address (flat fields)
  address_line    VARCHAR(500),
  city            VARCHAR(100),
  province        VARCHAR(100),
  postal_code     VARCHAR(20),
  country_code    CHAR(2) NOT NULL DEFAULT 'ID',

  -- Person-only fields (NULL if kind='organization')
  gender          VARCHAR(10),
  birth_date      DATE,
  birth_place     VARCHAR(100),
  national_id     VARCHAR(20),

  -- Organization-only fields (NULL if kind='person')
  legal_form      VARCHAR(50),
  registration_no VARCHAR(100),
  established_at  DATE,
  parent_id       BIGINT REFERENCES core_partner(id) ON DELETE SET NULL,

  -- Localization
  lang            VARCHAR(10) NOT NULL DEFAULT 'id',
  timezone        VARCHAR(50) NOT NULL DEFAULT 'Asia/Jakarta',

  -- Audit columns (FKs added after core_user created)
  created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by      BIGINT,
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

-- ─────────────────────────────────────────────────────────
-- Bank account (1:N with core_partner)
-- ─────────────────────────────────────────────────────────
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

-- ─────────────────────────────────────────────────────────
-- core_user: authz entity tied to person partner
-- ─────────────────────────────────────────────────────────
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

-- ─────────────────────────────────────────────────────────
-- Add FK constraints for audit columns (now that core_user exists)
-- ─────────────────────────────────────────────────────────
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

-- ─────────────────────────────────────────────────────────
-- Trigger: core_user.partner_id must reference kind='person'
-- ─────────────────────────────────────────────────────────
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

-- ─────────────────────────────────────────────────────────
-- Sessions
-- ─────────────────────────────────────────────────────────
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

-- ─────────────────────────────────────────────────────────
-- RBAC: Groups, permissions, memberships
-- ─────────────────────────────────────────────────────────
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

-- ─────────────────────────────────────────────────────────
-- Menu system
-- ─────────────────────────────────────────────────────────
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

CREATE TABLE core_menu_group (
  menu_code VARCHAR(200) NOT NULL REFERENCES core_menu(code) ON DELETE CASCADE,
  group_id  BIGINT NOT NULL REFERENCES core_group(id) ON DELETE CASCADE,
  PRIMARY KEY (menu_code, group_id)
);

CREATE TABLE core_menu_permission (
  menu_code       VARCHAR(200) NOT NULL REFERENCES core_menu(code) ON DELETE CASCADE,
  permission_code VARCHAR(200) NOT NULL REFERENCES core_permission(code) ON DELETE CASCADE,
  PRIMARY KEY (menu_code, permission_code)
);

-- ─────────────────────────────────────────────────────────
-- Settings
-- ─────────────────────────────────────────────────────────
CREATE TABLE core_setting (
  key         VARCHAR(200) PRIMARY KEY,
  value       TEXT,
  module      VARCHAR(50) NOT NULL,
  value_type  VARCHAR(20) NOT NULL,
  description TEXT,
  is_public   BOOLEAN NOT NULL DEFAULT FALSE,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by  BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by  BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  CHECK (value_type IN ('string', 'int', 'bool', 'json', 'duration'))
);

-- ─────────────────────────────────────────────────────────
-- Module registry
-- ─────────────────────────────────────────────────────────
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

-- ─────────────────────────────────────────────────────────
-- Audit log (partitioned by month, append-only)
-- ─────────────────────────────────────────────────────────
CREATE TABLE core_audit_log (
  id              BIGSERIAL,
  occurred_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  user_id         BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  module          VARCHAR(50) NOT NULL,
  action          VARCHAR(100) NOT NULL,
  resource_type   VARCHAR(100),
  resource_id     VARCHAR(200),
  ip_address      INET,
  user_agent      TEXT,
  metadata        JSONB,
  success         BOOLEAN NOT NULL DEFAULT TRUE,
  error_message   TEXT,
  PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);

CREATE INDEX idx_core_audit_user_time
  ON core_audit_log(user_id, occurred_at DESC);
CREATE INDEX idx_core_audit_module_action
  ON core_audit_log(module, action, occurred_at DESC);
CREATE INDEX idx_core_audit_resource
  ON core_audit_log(resource_type, resource_id);

-- ─────────────────────────────────────────────────────────
-- Attach audit trigger to all entity tables
-- ─────────────────────────────────────────────────────────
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

COMMIT;
