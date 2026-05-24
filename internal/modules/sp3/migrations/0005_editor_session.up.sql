BEGIN;

-- Per-user editor session tracking. One row per (doc, user) with active
-- connections; `conn_count` carries how many tabs that user has open.
-- active_editor_count = COUNT of rows per doc — kept denormalized on
-- sp3_document for the verify pre-flight check.
CREATE TABLE sp3_document_editor_session (
  doc_id        BIGINT      NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  user_id       BIGINT      NOT NULL REFERENCES core_user(id)    ON DELETE CASCADE,
  conn_count    INT         NOT NULL DEFAULT 1 CHECK (conn_count > 0),
  last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (doc_id, user_id)
);
CREATE INDEX idx_sp3_doc_editor_session_doc ON sp3_document_editor_session(doc_id);

-- Zero any leaked counters from the previous per-connection scheme.
UPDATE sp3_document SET active_editor_count = 0 WHERE active_editor_count > 0;

COMMIT;
