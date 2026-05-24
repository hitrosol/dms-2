BEGIN;

CREATE TABLE sp3_comment (
  id            BIGSERIAL PRIMARY KEY,
  document_id   BIGINT      NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  parent_id     BIGINT      REFERENCES sp3_comment(id) ON DELETE CASCADE,
  anchor_id     TEXT,
  anchor_quote  TEXT,
  author_id     BIGINT      NOT NULL REFERENCES core_user(id) ON DELETE RESTRICT,
  body          TEXT        NOT NULL,
  resolved_at   TIMESTAMPTZ,
  resolved_by   BIGINT      REFERENCES core_user(id) ON DELETE SET NULL,
  edited_at     TIMESTAMPTZ,
  deleted_at    TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),

  CHECK (parent_id IS NULL OR anchor_id IS NULL),
  CHECK (parent_id IS NULL OR resolved_at IS NULL)
);

CREATE INDEX idx_sp3_comment_doc_thread
  ON sp3_comment(document_id, parent_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_sp3_comment_doc_anchor
  ON sp3_comment(document_id, anchor_id)
  WHERE parent_id IS NULL AND deleted_at IS NULL AND anchor_id IS NOT NULL;

COMMIT;
