BEGIN;

ALTER TABLE sp3_comment ADD COLUMN body TEXT;

UPDATE sp3_comment
SET body = COALESCE(
  (
    SELECT string_agg(para_text, E'\n\n' ORDER BY ord)
    FROM (
      SELECT ord, string_agg(
        CASE WHEN t.value->>'type' = 'mention'
             THEN '@' || COALESCE(t.value->'attrs'->>'label', '')
             ELSE t.value->>'text'
        END,
        ''
      ) AS para_text
      FROM jsonb_array_elements(body_json->'content') WITH ORDINALITY AS p(value, ord),
           jsonb_array_elements(p.value->'content') AS t
      WHERE t.value->>'type' IN ('text', 'mention')
      GROUP BY ord
    ) s
  ),
  ''
);

ALTER TABLE sp3_comment ALTER COLUMN body SET NOT NULL;
ALTER TABLE sp3_comment DROP COLUMN body_json;

COMMIT;
