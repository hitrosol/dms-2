BEGIN;

ALTER TABLE sp3_comment ADD COLUMN body TEXT;

UPDATE sp3_comment
SET body = COALESCE(
  (SELECT string_agg(t.value->>'text', '')
   FROM jsonb_array_elements(body_json->'content') p,
        jsonb_array_elements(p->'content') t
   WHERE t->>'type' = 'text'),
  ''
);

ALTER TABLE sp3_comment ALTER COLUMN body SET NOT NULL;
ALTER TABLE sp3_comment DROP COLUMN body_json;

COMMIT;
