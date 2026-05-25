BEGIN;

DROP INDEX IF EXISTS idx_sp3_document_snapshot_doc_status;
ALTER TABLE sp3_document_snapshot DROP COLUMN IF EXISTS transition_note;

COMMIT;
