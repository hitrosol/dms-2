BEGIN;

-- 1. Drop the collab role and any ownership it holds
REASSIGN OWNED BY sp3_collab_writer TO dms;
DROP OWNED BY sp3_collab_writer;
DROP ROLE IF EXISTS sp3_collab_writer;

-- 2. Drop new tables (reverse FK direction)
DROP TABLE IF EXISTS sp3_document_snapshot;
DROP TYPE  IF EXISTS sp3_snapshot_kind;

ALTER TABLE sp3_document DROP CONSTRAINT IF EXISTS fk_yjs_cache_update;
DROP TABLE IF EXISTS sp3_document_yjs_update;

-- 3. Restore sp3_document to its 0003 shape
ALTER TABLE sp3_document
  DROP COLUMN IF EXISTS active_editor_count,
  DROP COLUMN IF EXISTS yjs_cache_update_id,
  DROP COLUMN IF EXISTS yjs_state_cache,
  ADD  COLUMN working_content_json JSONB NOT NULL DEFAULT '{}'::jsonb;

-- 4. Restore old revision model
CREATE TYPE sp3_save_type AS ENUM ('autosave', 'manual', 'transition');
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
