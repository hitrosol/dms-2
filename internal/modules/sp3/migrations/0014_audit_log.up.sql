BEGIN;

CREATE TABLE sp3_audit_log (
  id              BIGSERIAL PRIMARY KEY,
  occurred_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  actor_user_id   BIGINT NULL REFERENCES core_user(id) ON DELETE SET NULL,
  actor_username  TEXT NULL,
  workspace_id    BIGINT NULL REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  document_id     BIGINT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  action          TEXT NOT NULL,
  target_kind     TEXT NULL,
  target_id       BIGINT NULL,
  metadata        JSONB NULL,
  ip_address      INET NULL,
  user_agent      TEXT NULL,
  success         BOOLEAN NOT NULL DEFAULT true,
  error_message   TEXT NULL
);

CREATE INDEX idx_sp3_audit_ws_time    ON sp3_audit_log (workspace_id, occurred_at DESC);
CREATE INDEX idx_sp3_audit_doc_time   ON sp3_audit_log (document_id, occurred_at DESC);
CREATE INDEX idx_sp3_audit_actor_time ON sp3_audit_log (actor_user_id, occurred_at DESC);
CREATE INDEX idx_sp3_audit_time       ON sp3_audit_log (occurred_at DESC);

COMMIT;
