BEGIN;

DROP TABLE IF EXISTS sp3_numbering_counter;

ALTER TABLE sp3_workspace
  DROP COLUMN IF EXISTS dept_code;

COMMIT;
