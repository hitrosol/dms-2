BEGIN;

CREATE TABLE sp3_document_template (
  id            BIGSERIAL PRIMARY KEY,
  workspace_id  BIGINT REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  name          TEXT NOT NULL,
  type          TEXT NOT NULL CHECK (type IN ('kebijakan','sop','juknis')),
  body_json     JSONB NOT NULL,
  created_by    BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_sp3_template_ws_type ON sp3_document_template (workspace_id, type);

COMMIT;
