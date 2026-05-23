-- internal/modules/sp3/migrations/0002_workspace_favorite.up.sql
BEGIN;

CREATE TABLE sp3_workspace_favorite (
  user_id      BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  workspace_id BIGINT NOT NULL REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  added_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (user_id, workspace_id)
);

CREATE INDEX idx_sp3_workspace_favorite_user ON sp3_workspace_favorite(user_id);

COMMIT;
