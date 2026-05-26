BEGIN;

CREATE TABLE sp3_document_import (
  document_id            BIGINT PRIMARY KEY REFERENCES sp3_document(id) ON DELETE CASCADE,
  pdf_path               TEXT   NOT NULL,
  pdf_size_bytes         BIGINT NOT NULL,
  pdf_page_count         INTEGER,
  ocr_status             TEXT   NOT NULL
    CHECK (ocr_status IN ('pending','processing','completed','failed')),
  ocr_provider           TEXT,
  ocr_started_at         TIMESTAMPTZ,
  ocr_completed_at       TIMESTAMPTZ,
  ocr_error              TEXT,
  extracted_text         TEXT,
  extracted_markdown     TEXT,
  pages_text_only        INTEGER,
  pages_ocr              INTEGER,
  ocr_attempts           INTEGER NOT NULL DEFAULT 0,
  requested_final_status TEXT CHECK (requested_final_status IN ('draft','approved')),
  uploaded_by            BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_sp3_document_import_status_created
  ON sp3_document_import (ocr_status, created_at)
  WHERE ocr_status IN ('pending','processing');

ALTER TABLE sp3_document
  ADD COLUMN search_tsv tsvector
  GENERATED ALWAYS AS (
    setweight(to_tsvector('simple', coalesce(title, '')), 'A') ||
    setweight(to_tsvector('simple', coalesce(document_number, '')), 'A')
  ) STORED;

CREATE INDEX idx_sp3_document_search_tsv ON sp3_document USING GIN (search_tsv);

CREATE TABLE sp3_document_search (
  document_id   BIGINT PRIMARY KEY REFERENCES sp3_document(id) ON DELETE CASCADE,
  body_text     TEXT NOT NULL DEFAULT '',
  body_tsv      tsvector
    GENERATED ALWAYS AS (to_tsvector('simple', body_text)) STORED,
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_sp3_document_search_body_tsv
  ON sp3_document_search USING GIN (body_tsv);

COMMIT;
