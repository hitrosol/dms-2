BEGIN;

-- ─────────────────────────────────────────────────────────
-- ENUM types for SP3 workspace role + principal type
-- ─────────────────────────────────────────────────────────
CREATE TYPE sp3_workspace_role AS ENUM (
  'drafter', 'reviewer', 'approver', 'admin_sp3', 'user'
);

CREATE TYPE sp3_principal_type AS ENUM ('user', 'team');

-- ─────────────────────────────────────────────────────────
-- sp3_workspace
-- ─────────────────────────────────────────────────────────
CREATE TABLE sp3_workspace (
  id                BIGSERIAL PRIMARY KEY,
  name              VARCHAR(255) NOT NULL,
  slug              VARCHAR(120) NOT NULL UNIQUE,
  description       TEXT,
  numbering_pattern VARCHAR(255) NOT NULL DEFAULT '{TYPE}/{DEPT}/{YYYY}/{NNN}',
  settings_json     JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by        BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by        BIGINT REFERENCES core_user(id) ON DELETE SET NULL
);

CREATE TRIGGER trg_sp3_workspace_audit
  BEFORE INSERT OR UPDATE ON sp3_workspace
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();

-- ─────────────────────────────────────────────────────────
-- sp3_team (workspace-scoped, separate from core_group)
-- ─────────────────────────────────────────────────────────
CREATE TABLE sp3_team (
  id            BIGSERIAL PRIMARY KEY,
  workspace_id  BIGINT NOT NULL REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  name          VARCHAR(150) NOT NULL,
  description   TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by    BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by    BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  UNIQUE (workspace_id, name)
);
CREATE INDEX idx_sp3_team_workspace ON sp3_team(workspace_id);

CREATE TRIGGER trg_sp3_team_audit
  BEFORE INSERT OR UPDATE ON sp3_team
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();

-- ─────────────────────────────────────────────────────────
-- sp3_workspace_member (membership only, no role)
-- ─────────────────────────────────────────────────────────
CREATE TABLE sp3_workspace_member (
  workspace_id  BIGINT NOT NULL REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  user_id       BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  added_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  added_by      BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  PRIMARY KEY (workspace_id, user_id)
);
CREATE INDEX idx_sp3_workspace_member_user ON sp3_workspace_member(user_id);

-- ─────────────────────────────────────────────────────────
-- sp3_team_member
-- ─────────────────────────────────────────────────────────
CREATE TABLE sp3_team_member (
  team_id   BIGINT NOT NULL REFERENCES sp3_team(id) ON DELETE CASCADE,
  user_id   BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  added_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  added_by  BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  PRIMARY KEY (team_id, user_id)
);
CREATE INDEX idx_sp3_team_member_user ON sp3_team_member(user_id);

-- ─────────────────────────────────────────────────────────
-- sp3_workspace_role_assignment (hybrid: principal = user OR team)
-- principal_id is polymorphic (FK enforced in application layer)
-- ─────────────────────────────────────────────────────────
CREATE TABLE sp3_workspace_role_assignment (
  id              BIGSERIAL PRIMARY KEY,
  workspace_id    BIGINT NOT NULL REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  role            sp3_workspace_role NOT NULL,
  principal_type  sp3_principal_type NOT NULL,
  principal_id    BIGINT NOT NULL,
  granted_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  granted_by      BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  UNIQUE (workspace_id, role, principal_type, principal_id)
);
CREATE INDEX idx_sp3_wra_workspace_role
  ON sp3_workspace_role_assignment(workspace_id, role);
CREATE INDEX idx_sp3_wra_principal
  ON sp3_workspace_role_assignment(principal_type, principal_id);

COMMIT;
