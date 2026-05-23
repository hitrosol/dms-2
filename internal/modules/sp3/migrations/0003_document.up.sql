BEGIN;

CREATE TYPE sp3_document_type AS ENUM ('kebijakan', 'sop', 'juknis');
CREATE TYPE sp3_document_status AS ENUM (
  'draft', 'in_review', 'pending_approval', 'approved', 'archived'
);
CREATE TYPE sp3_save_type AS ENUM ('autosave', 'manual', 'transition');

CREATE TABLE sp3_document (
  id                   BIGSERIAL PRIMARY KEY,
  workspace_id         BIGINT NOT NULL REFERENCES sp3_workspace(id) ON DELETE RESTRICT,
  title                VARCHAR(500) NOT NULL,
  type                 sp3_document_type NOT NULL,
  document_number      VARCHAR(255),
  status               sp3_document_status NOT NULL DEFAULT 'draft',
  working_content_json JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by           BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_by           BIGINT REFERENCES core_user(id) ON DELETE SET NULL
);
CREATE INDEX idx_sp3_document_workspace_status ON sp3_document(workspace_id, status);
CREATE TRIGGER trg_sp3_document_audit
  BEFORE INSERT OR UPDATE ON sp3_document
  FOR EACH ROW EXECUTE FUNCTION set_audit_columns();

CREATE TABLE sp3_document_revision (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  saved_by        BIGINT NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  saved_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  save_type       sp3_save_type NOT NULL,
  content_json    JSONB NOT NULL,
  workflow_status sp3_document_status NOT NULL
);
CREATE INDEX idx_sp3_document_revision_doc
  ON sp3_document_revision(document_id, saved_at DESC);

COMMIT;
