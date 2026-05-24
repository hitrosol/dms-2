BEGIN;

-- One row per (comment, user, emoji) — a user may apply multiple distinct
-- emojis to the same comment, but each emoji only once. Toggle on the
-- application layer flips presence.
CREATE TABLE sp3_comment_reaction (
  comment_id  BIGINT      NOT NULL REFERENCES sp3_comment(id) ON DELETE CASCADE,
  user_id     BIGINT      NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  emoji       TEXT        NOT NULL CHECK (length(emoji) BETWEEN 1 AND 16),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (comment_id, user_id, emoji)
);
CREATE INDEX idx_sp3_comment_reaction_comment ON sp3_comment_reaction(comment_id);

COMMIT;
