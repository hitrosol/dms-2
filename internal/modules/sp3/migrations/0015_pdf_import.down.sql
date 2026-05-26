BEGIN;
DROP TABLE IF EXISTS sp3_document_search;
ALTER TABLE sp3_document DROP COLUMN IF EXISTS search_tsv;
DROP TABLE IF EXISTS sp3_document_import;
COMMIT;
