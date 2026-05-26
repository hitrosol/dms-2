BEGIN;

ALTER TABLE sp3_comment ADD COLUMN body_json JSONB;

UPDATE sp3_comment
SET body_json = jsonb_build_object(
  'type', 'doc',
  'content', jsonb_build_array(
    jsonb_build_object(
      'type', 'paragraph',
      'content', jsonb_build_array(
        jsonb_build_object('type', 'text', 'text', body)
      )
    )
  )
)
WHERE body IS NOT NULL AND body <> '';

UPDATE sp3_comment
SET body_json = jsonb_build_object('type', 'doc', 'content', jsonb_build_array())
WHERE body_json IS NULL;

ALTER TABLE sp3_comment ALTER COLUMN body_json SET NOT NULL;
ALTER TABLE sp3_comment DROP COLUMN body;

COMMIT;
