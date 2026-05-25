BEGIN;

-- Per-user, per-approved-snapshot acknowledgement. A snapshot row with
-- workflow_status='approved' represents one "version" of the document that
-- can be acknowledged; tying ack to snapshot_id means the ack ledger is
-- intrinsically versioned without a separate version column.
CREATE TABLE sp3_acknowledgement (
  user_id     BIGINT      NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  snapshot_id BIGINT      NOT NULL REFERENCES sp3_document_snapshot(id) ON DELETE CASCADE,
  ack_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (user_id, snapshot_id)
);

-- Index supports counter + list queries scoped to a single snapshot.
CREATE INDEX idx_sp3_ack_snapshot ON sp3_acknowledgement(snapshot_id);

COMMIT;
