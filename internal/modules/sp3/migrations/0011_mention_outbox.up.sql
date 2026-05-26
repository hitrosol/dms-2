BEGIN;

CREATE TABLE sp3_mention (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  source_type     TEXT NOT NULL CHECK (source_type IN ('comment','document')),
  source_id       BIGINT NOT NULL,
  mentioned_user  BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  mentioned_by    BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  revoked_at      TIMESTAMPTZ,
  seen_at         TIMESTAMPTZ,
  email_queued_at TIMESTAMPTZ,
  UNIQUE (source_type, source_id, mentioned_user)
);
CREATE INDEX idx_sp3_mention_user_doc ON sp3_mention (mentioned_user, document_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_sp3_mention_doc      ON sp3_mention (document_id)                  WHERE revoked_at IS NULL;

CREATE TABLE sp3_email_outbox (
  id           BIGSERIAL PRIMARY KEY,
  to_user_id   BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  subject      TEXT NOT NULL,
  body_text    TEXT NOT NULL,
  body_html    TEXT,
  payload      JSONB NOT NULL,
  kind         TEXT NOT NULL,
  coalesce_key TEXT,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  sent_at      TIMESTAMPTZ,
  attempts     INT NOT NULL DEFAULT 0,
  last_error   TEXT
);
CREATE INDEX idx_sp3_email_outbox_pending   ON sp3_email_outbox (created_at) WHERE sent_at IS NULL AND attempts < 5;
CREATE INDEX idx_sp3_email_outbox_coalesce  ON sp3_email_outbox (coalesce_key, created_at) WHERE sent_at IS NULL;

COMMIT;
