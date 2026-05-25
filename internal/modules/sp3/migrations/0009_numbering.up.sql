BEGIN;

-- Per-workspace department code, surfaced as the {DEPT} placeholder in
-- numbering_pattern. Nullable: empty if not configured.
ALTER TABLE sp3_workspace
  ADD COLUMN dept_code VARCHAR(32);

-- Sequence counter scoped to (workspace, document type, year). Reset implicit
-- per (workspace, type, year). Allocation row-locked inside the transition
-- transaction to serialize concurrent Approve calls.
CREATE TABLE sp3_numbering_counter (
  workspace_id BIGINT NOT NULL REFERENCES sp3_workspace(id) ON DELETE CASCADE,
  doc_type     sp3_document_type NOT NULL,
  year         INT NOT NULL,
  counter      INT NOT NULL DEFAULT 0,
  PRIMARY KEY (workspace_id, doc_type, year)
);

COMMIT;
