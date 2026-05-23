BEGIN;

-- 1. Drop old revision model (replaced by op log + named snapshots)
DROP TABLE IF EXISTS sp3_document_revision;
DROP TYPE  IF EXISTS sp3_save_type;

-- 2. Wipe existing documents — no production data to preserve per spec decision
TRUNCATE TABLE sp3_document RESTART IDENTITY CASCADE;

-- 3. Reshape sp3_document for Yjs-backed content
ALTER TABLE sp3_document
  DROP COLUMN working_content_json,
  ADD COLUMN yjs_state_cache     BYTEA   NOT NULL DEFAULT '\x',
  ADD COLUMN yjs_cache_update_id BIGINT,
  ADD COLUMN active_editor_count SMALLINT NOT NULL DEFAULT 0
    CHECK (active_editor_count >= 0 AND active_editor_count <= 5);

-- 4. Yjs operation log (append-only, enforced via GRANT below)
CREATE TABLE sp3_document_yjs_update (
  id          BIGSERIAL PRIMARY KEY,
  document_id BIGINT      NOT NULL REFERENCES sp3_document(id) ON DELETE RESTRICT,
  user_id     BIGINT      NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  ts          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  update_data BYTEA       NOT NULL,
  byte_len    INTEGER     NOT NULL,
  client_id   BIGINT
);
CREATE INDEX idx_yjs_update_doc_ts ON sp3_document_yjs_update(document_id, ts);
CREATE INDEX idx_yjs_update_user   ON sp3_document_yjs_update(user_id, ts);

-- 5. Forward FK for cache pointer (only addable after op log table exists)
ALTER TABLE sp3_document
  ADD CONSTRAINT fk_yjs_cache_update
  FOREIGN KEY (yjs_cache_update_id) REFERENCES sp3_document_yjs_update(id);

-- 6. Named snapshot table (milestones with human-readable JSON)
CREATE TYPE sp3_snapshot_kind AS ENUM ('manual', 'transition', 'auto');

CREATE TABLE sp3_document_snapshot (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT              NOT NULL REFERENCES sp3_document(id) ON DELETE RESTRICT,
  taken_by        BIGINT              NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  taken_at        TIMESTAMPTZ         NOT NULL DEFAULT NOW(),
  kind            sp3_snapshot_kind   NOT NULL,
  label           VARCHAR(255),
  workflow_status sp3_document_status NOT NULL,
  yjs_state       BYTEA               NOT NULL,
  content_json    JSONB               NOT NULL,
  last_update_id  BIGINT REFERENCES sp3_document_yjs_update(id)
);
CREATE INDEX idx_doc_snapshot_doc_ts
  ON sp3_document_snapshot(document_id, taken_at DESC);
CREATE INDEX idx_doc_snapshot_published
  ON sp3_document_snapshot(document_id, taken_at DESC)
  WHERE workflow_status = 'approved';

-- 7. Hocuspocus Postgres role — INSERT-only on op log, partial UPDATE on cache
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'sp3_collab_writer') THEN
    EXECUTE format('CREATE ROLE sp3_collab_writer LOGIN PASSWORD %L',
                   current_setting('app.collab_password'));
  END IF;
END$$;

REVOKE ALL ON sp3_document_yjs_update                FROM PUBLIC;
GRANT  INSERT, SELECT ON sp3_document_yjs_update     TO sp3_collab_writer;
GRANT  USAGE, SELECT ON SEQUENCE sp3_document_yjs_update_id_seq
                                                     TO sp3_collab_writer;

GRANT  SELECT ON sp3_document                        TO sp3_collab_writer;
GRANT  UPDATE (yjs_state_cache, yjs_cache_update_id)
       ON sp3_document                               TO sp3_collab_writer;

COMMIT;
