BEGIN;

ALTER TABLE sp3_document_snapshot
  ADD COLUMN transition_note TEXT;

-- Ensure (document_id, workflow_status) is indexed for the F10 biasa filter:
-- WHERE EXISTS (SELECT 1 FROM sp3_document_snapshot s
--               WHERE s.document_id = d.id AND s.workflow_status = 'approved')
CREATE INDEX IF NOT EXISTS idx_sp3_document_snapshot_doc_status
  ON sp3_document_snapshot(document_id, workflow_status);

COMMIT;
