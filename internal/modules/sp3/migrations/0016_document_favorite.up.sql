-- internal/modules/sp3/migrations/0016_document_favorite.up.sql
BEGIN;

CREATE TABLE sp3_document_favorite (
  user_id     BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  document_id BIGINT NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  added_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (user_id, document_id)
);

CREATE INDEX idx_sp3_document_favorite_user ON sp3_document_favorite(user_id);

COMMIT;
