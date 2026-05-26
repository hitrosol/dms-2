# SP3 F17 — PDF Import + OCR (Phase 1)

**Date:** 2026-05-26
**Status:** Approved (brainstorm), pending implementation plan
**Branch:** `SP3-import`
**Module:** SP3

## Goal

Allow drafter+ users to bulk-import existing corporate PDF documents (SOP / kebijakan / juknis) into SP3 workspaces. Each PDF becomes a regular `sp3_document` whose body is populated by an OCR pipeline. Original PDF kept as attachment for "lihat asli" verification. Adds full-text search across imported + native documents.

This is **Phase 1** of a larger PDF intelligence track. Phase 2 (F18, separate spec) will add embeddings + RAG + AI chat on top of the searchable text produced here.

## Non-goals (this phase)

- ❌ RAG / embeddings / vector store / pgvector — F18 spec.
- ❌ AI chat / LLM Q&A interface — F18.
- ❌ Markdown → TipTap structural conversion — body_json gets plain-text paragraphs per page. `extracted_markdown` column preserves provider structure for future upgrade.
- ❌ Multi-tenant per-workspace API keys — Phase 1 uses system-wide env keys only.
- ❌ S3 / object storage — filesystem only Phase 1; abstraction can be added later.
- ❌ Self-hosted OCR (olmOCR, Tesseract) — Phase 1 ships cloud providers only. `OCRProvider` interface is open for later additions.
- ❌ Per-provider quality comparison UI / A-B testing — single provider per import.
- ❌ OCR cost dashboard / quota — owner watches via provider's billing portal.
- ❌ Custom Indonesian dictionary / stemming for FTS — uses Postgres `'simple'` config Phase 1.
- ❌ Side-by-side OCR diff between consecutive runs — re-OCR fully overwrites body if user approves.

## Architecture overview

**Data model:** Imported PDFs are `sp3_document` rows of normal type (`kebijakan`/`sop`/`juknis`). A side table `sp3_document_import` carries import-specific state: PDF path, OCR status, raw extracted text + markdown, provider used, page counts. Native and imported docs are indistinguishable from the rest of SP3 (workflow, ack, audit, numbering all apply uniformly) — the import row is metadata only.

**Pipeline:** Upload returns immediately with `ocr_status='pending'`. A background worker (same pattern as F7 email worker) polls pending rows, claims one via `FOR UPDATE SKIP LOCKED`, attempts native PDF text extraction per page, falls back to a cloud OCR provider for pages without extractable text, merges results, persists `body_json`, and marks the row `completed`. If the user opted "import as approved" at upload, the worker emits a workflow transition after OCR succeeds — kicking off F11 numbering + F13 ack visibility normally.

**Provider abstraction:** A narrow `OCRProvider` interface with 3 cloud implementations ships in Phase 1: **Sumopod** (Indonesian gateway, OpenAI-compatible vision), **Mistral OCR** (cheap, markdown-structured output), **Claude vision** (Anthropic API). Selection is env-driven (`SP3_OCR_PROVIDER=sumopod` default).

**Search:** Postgres FTS via generated `tsvector` columns on `sp3_document.title + document_number` (high-weight) and `sp3_document_search.body_text` (low-weight). `body_text` is synced from extracted text on OCR completion and from TipTap body on every save. Query uses `ts_rank` + `ts_headline` for snippets.

## Schema

### New table `sp3_document_import`

```sql
CREATE TABLE sp3_document_import (
  document_id           BIGINT PRIMARY KEY REFERENCES sp3_document(id) ON DELETE CASCADE,
  pdf_path              TEXT   NOT NULL,
  pdf_size_bytes        BIGINT NOT NULL,
  pdf_page_count        INTEGER,
  ocr_status            TEXT   NOT NULL
    CHECK (ocr_status IN ('pending','processing','completed','failed')),
  ocr_provider          TEXT,
  ocr_started_at        TIMESTAMPTZ,
  ocr_completed_at      TIMESTAMPTZ,
  ocr_error             TEXT,
  extracted_text        TEXT,
  extracted_markdown    TEXT,
  pages_text_only       INTEGER,
  pages_ocr             INTEGER,
  ocr_attempts          INTEGER NOT NULL DEFAULT 0,
  requested_final_status TEXT CHECK (requested_final_status IN ('draft','approved')),
  uploaded_by           BIGINT REFERENCES core_user(id) ON DELETE SET NULL,
  created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_sp3_document_import_status_created
  ON sp3_document_import (ocr_status, created_at)
  WHERE ocr_status IN ('pending','processing');
```

### Search index

```sql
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
```

### File storage

PDF originals saved to `data/sp3/import/<document_id>.pdf` (same filesystem convention as `internal/modules/sp3/pdf/` and `image/`). Atomic write: temp file in same directory → `os.Rename` to final path. CASCADE on `sp3_document` delete also removes the row; cleanup of orphan files is best-effort via a hook in document delete.

### Settings & env

| Name | Default | Description |
|---|---|---|
| `SP3_OCR_PROVIDER` | `sumopod` | Default provider name |
| `SP3_IMPORT_MAX_PDF_MB` | `50` | Per-file size cap |
| `SP3_IMPORT_WORKER_INTERVAL_SEC` | `5` | Poll interval |
| `SP3_IMPORT_OCR_TIMEOUT_SEC` | `300` | Per-call timeout |
| `SP3_IMPORT_OCR_MAX_ATTEMPTS` | `3` | Retry budget per row |
| `SUMOPOD_API_KEY` | (empty) | Sumopod auth |
| `SUMOPOD_BASE_URL` | (provider URL) | Sumopod endpoint base |
| `SUMOPOD_VISION_MODEL` | (e.g. `gpt-4o`) | Vision model name on Sumopod |
| `MISTRAL_API_KEY` | (empty) | Mistral auth |
| `ANTHROPIC_API_KEY` | (empty) | Claude auth |

A provider whose required key is unset is excluded from `registry.go`'s available set; selecting it fails fast with `provider not configured`.

## Backend package layout

```
internal/modules/sp3/import/
  model.go         -- Import row, ImportStatus enum, sentinel errors
  repository.go    -- Insert + Get + List + Claim + UpdateStatus + UpdateBody
  service.go       -- CreateImport (multipart) + GetByDocID + Retry + adapters
  worker.go        -- background loop using existing Module.StartBackground
  handler.go       -- upload + list-in-workspace + status + GET file
  pipeline.go      -- per-PDF orchestration
  search.go        -- FTS query helpers (separate concern, same package OK Phase 1)

internal/modules/sp3/import/ocr/
  provider.go      -- OCRProvider interface, TextPage struct
  sumopod.go
  mistral.go
  claude.go
  registry.go      -- name → provider map, env presence check
```

### Core interface

```go
type OCRProvider interface {
    Name() string
    OCR(ctx context.Context, pdf []byte, skipPages map[int]bool) ([]TextPage, error)
}

type TextPage struct {
    PageIndex int    // 0-based
    Text      string // plain
    Markdown  string // structured if provider supports; else == Text
}
```

### Pipeline steps (per claimed row)

1. Open PDF from `pdf_path`, count pages (Go PDF lib — `rsc.io/pdf` or `ledongthuc/pdf`).
2. Per-page native text extract. Pages with extracted text ≥ 20 chars marked "text-only"; the rest queued for OCR.
3. If OCR queue non-empty, call configured provider with `skipPages` mask.
4. Merge text-only pages + OCR pages in original order.
5. Build `body_json`: one `paragraph` node per non-empty page text.
6. Populate `sp3_document_import` (extracted_text, extracted_markdown, pages_*, status='completed', timestamps).
7. Update `sp3_document.body_json` + `sp3_document_search.body_text`.
8. If `sp3_document_import.requested_final_status = 'approved'`: call `document.Service.TransitionDoc(approved)` with the uploader as the acting user and note "Imported PDF — OCR completed". This drives F11 numbering allocation, F14 audit event, F15 workflow email (if reviewers/approvers exist), all via existing service hooks.
9. On error: status='failed', `ocr_error`, `ocr_attempts++`. Worker retries up to `SP3_IMPORT_OCR_MAX_ATTEMPTS` with exponential backoff (2s, 8s, 32s) before final failure.

### Worker

- Started via `Module.StartBackground(ctx)` alongside email worker.
- Polls every `SP3_IMPORT_WORKER_INTERVAL_SEC` seconds.
- Claims one row per loop iteration (`FOR UPDATE SKIP LOCKED LIMIT 1`).
- Concurrency: 1 PDF per worker process Phase 1. SKIP LOCKED already permits horizontal scale.
- Per-call timeout: `SP3_IMPORT_OCR_TIMEOUT_SEC`.
- Logs each completion via `slog.Info` with document_id, provider, pages_ocr, pages_text_only, duration.

## REST API

### Upload (multipart)

```
POST /api/v1/sp3/workspace/{wsID}/import
Content-Type: multipart/form-data

files[]:           one or more PDF binaries
metadata:          JSON array — [{filename, title, type, initial_status}, ...]
provider:          optional, defaults to SP3_OCR_PROVIDER env
```

Server validates each file (extension, size, non-empty, PDF magic bytes). Per file:
1. INSERT into `sp3_document` **always with `status='draft'`** — the requested final status is stored on the import row and applied by the worker after OCR succeeds. This ensures every approved import has a proper transition snapshot (needed by F10 visibility + F11 numbering + F13 ack).
2. Write PDF to `data/sp3/import/<id>.pdf` atomically.
3. INSERT into `sp3_document_import` (`status='pending'`, `requested_final_status` = user's choice 'draft'|'approved').
4. Emit `import.create` audit event (new action under F14).

Response: array of created `{document_id, import_id, ocr_status}`.

### List & status

```
GET  /api/v1/sp3/workspace/{wsID}/import
GET  /api/v1/sp3/workspace/{wsID}/import/{docID}
GET  /api/v1/sp3/import/{docID}/file        -- download original PDF (workspace member)
POST /api/v1/sp3/import/{docID}/retry       -- requeue (drafter+, only if status='failed' or with prompt if 'completed')
```

### Search

```
GET /api/v1/sp3/workspace/{wsID}/search?q=...&type=sop&limit=20
```

Query body:
```sql
SELECT d.id, d.title, d.type, d.document_number, d.status,
       ts_rank(d.search_tsv, q) + ts_rank(s.body_tsv, q) AS rank,
       ts_headline('simple', s.body_text, q, 'MaxFragments=2,MinWords=5,MaxWords=15') AS snippet,
       EXISTS(SELECT 1 FROM sp3_document_import i WHERE i.document_id = d.id) AS has_pdf
FROM sp3_document d
LEFT JOIN sp3_document_search s ON s.document_id = d.id
CROSS JOIN plainto_tsquery('simple', $1) q
WHERE d.workspace_id = $2 AND d.status != 'archived'
  AND (d.search_tsv @@ q OR s.body_tsv @@ q)
ORDER BY rank DESC, d.id DESC
LIMIT $3
```

User-biasa visibility constraints from F10 apply on top: filter to docs with at least one approved snapshot.

## body_text sync

A small helper `internal/modules/sp3/document/searchsync.go` exposes `UpsertSearchText(ctx, db, docID, text string) error` — UPSERT into `sp3_document_search`.

Called from:
- Import worker on OCR completion (text = extracted_text).
- `document.Service.Update` when body changes (text = `extractText(body_json)` — depth-first walker collecting all `text` node values; helper added in same file).
- Document snapshot restore: re-derive text from current body_json after restore commits.

A native doc that never went through import gets a `sp3_document_search` row populated on first save.

## UI

### ImportDialog (2-step modal, mirip CreateDocumentDialog F12)

**Step 1 — file picker:** drag-drop area + multi-file picker. Files listed with name, page count (read client-side via pdf.js or skipped — server computes anyway), remove button, running total. "Lanjut" disabled until ≥1 valid PDF.

**Step 2 — metadata batch + per-file override:** Default tipe + initial status pickers at top. Per-file row showing title (editable, defaults filename without .pdf), expand to override tipe/status per file. Provider OCR selector (single value for whole batch). "Import" submits multipart.

After submit: dialog closes, toast "N dokumen sedang diproses", redirect to workspace doc list filtered to imported batch.

### Status badge in document list

`sp3_document_import.ocr_status='processing'` → orange "Memproses" badge in row. Polling: TanStack Query refetches every 10s while any document in the list has pending/processing imports.

`ocr_status='failed'` → red "OCR gagal" badge + tooltip with `ocr_error`. Click → opens doc with "Retry OCR" button visible.

### Document page enhancement (when import row exists)

- Banner at top of editor: "Konten ini hasil OCR dari PDF asli. Edit untuk perbaiki kesalahan."
- Header button "Lihat PDF Asli" → opens right-side panel rendering PDF via existing `<PDFNode>` iframe component (reused from `internal/modules/sp3/pdf/` embed feature).
- Kebab menu (drafter+): "Re-OCR with different provider" — opens small dialog confirming "Body content will be replaced. Continue?" → POST `/import/{docID}/retry?provider=X`.

### Search bar + results page

- Search bar on workspace Home page (top, prominent: input + search icon).
- Submit → navigate to `/sp3/workspaces/:id/search?q=...`.
- Results page (new): card list with title + document_number badge + snippet (with `<mark>` highlighting from ts_headline), filter sidebar (tipe + has_pdf checkbox). Click row → doc page.

### Sidebar entry

Workspace dropdown menu gets an "Import PDF" item between "Rename" and "Audit". Icon: `Upload` (lucide).

## Permission summary

| Action | Allowed if |
|---|---|
| Import PDF (upload) | drafter / reviewer / approver / admin_sp3 in workspace |
| View imported doc | F10 visibility tier (any workspace member; user-biasa needs approved snapshot) |
| Download original PDF | Any workspace member |
| Retry / re-OCR | drafter+ |
| Delete imported (cascades PDF + import row) | Document owner OR admin_sp3 (same as native delete) |
| Search workspace | Any workspace member (results filtered by F10 visibility) |

All gates server-enforced via existing role resolution; frontend hides controls based on `useResolvedRoles`.

## F14 audit instrumentation

New actions added to the audit catalog:
- `import.create` — metadata: `{filename, page_count, size_bytes, ocr_provider_requested}`
- `import.retry` — metadata: `{old_status, provider}`
- `import.ocr_complete` — metadata: `{provider_used, pages_text_only, pages_ocr, duration_ms}` — fired by worker (`actor_user_id` = uploader from import row)
- `import.ocr_failed` — metadata: `{provider, error, attempt}` — worker emits

Worker uses a synthesised context (`context.Background()` plus injected `auth.WithUserID(ctx, uploader)`) so audit's actor resolution still works.

## Testing strategy

- **Repository integration tests**: claim semantics, status transition state machine, FTS query (seeded docs + search), generated tsvector behaviour.
- **Pipeline unit tests** with stub OCRProvider: text-only-page detection, skipPages mask, body_json assembly, retry counter, transition emission when initial_status='approved'.
- **Provider integration tests gated** by env: each provider's `_int_test.go` only runs when its API key is present in env. CI defaults to running with `SUMOPOD_API_KEY` only (or none — tests skip cleanly).
- **Worker test**: integration-style — insert pending row, start worker, assert completion within timeout.
- **Manual E2E smoke**: upload sample PDF (one digital, one scanned mixed) via UI, watch status change, verify body populated, search query returns hit.

## Risks & open issues

- **Provider outage** → status `failed` after retries. UI shows error, user can re-trigger via "Retry OCR" once provider is back. No automatic recovery loop beyond the retry budget.
- **Large PDFs (>100 pages or >50MB)** → worker timeout or memory pressure. Hard cap via `SP3_IMPORT_MAX_PDF_MB`. Page-chunked OCR (process N pages at a time) is a Phase 1.5 polish if needed.
- **Cost runaway**: no per-workspace quota. Owner must monitor via provider's billing portal. Phase 2 may add per-workspace monthly cap.
- **OCR quality variance across providers**: subjective. Phase 1 ships 3 providers and lets owner choose via env. Per-doc "re-OCR with different provider" is the user-visible recourse for individual quality issues.
- **PDF magic bytes vs `.pdf` extension**: server checks both. PDFs with weird headers may be rejected; user fallback is to re-export from source app.
- **body_text sync correctness for `extractText(body_json)`**: TipTap node tree may contain unusual node types (image, table, custom). The walker takes any `text` field at any depth. Tables/images skipped, which is correct.
- **Orphan file cleanup**: CASCADE deletes the import row, but the PDF on disk is removed via a hook in `document.Service.Delete` that reads import.pdf_path before cascade. If hook fails, an orphan file remains — periodic cleanup job is Phase 1.5.

## Migration touchpoints

1. New migration `0015_document_import.up.sql` — `sp3_document_import` + indexes + `sp3_document_search` + `search_tsv` GENERATED on `sp3_document`.
2. New packages `internal/modules/sp3/import/` + `internal/modules/sp3/import/ocr/`.
3. `internal/modules/sp3/module.go` — instantiate import.Service + import.Worker (start via StartBackground), mount import + search routes. Add audit adapter for import package.
4. `internal/modules/sp3/document/service.go` — add `searchSync` hook + `extractText(body_json)` helper called from Update / RestoreFromSnapshot.
5. Frontend new files: `web/src/api/sp3-import.ts`, `web/src/api/sp3-search.ts`, `web/src/modules/sp3/import/` (dialog + list badge + viewer enhancement), `web/src/modules/sp3/search/` (search bar + results page). New routes in `web/src/modules/sp3/index.tsx`. Sidebar entry in `Sp3Sidebar.tsx`. README section.

## Forward compat for F18 (RAG)

The `extracted_text` + `extracted_markdown` columns on `sp3_document_import` are the canonical inputs for embedding generation in Phase 2. `sp3_document_search.body_text` is already a normalized representation for both native and imported docs, and can drive Phase 2 chunking directly without re-extraction. No schema additions needed beyond a Phase-2 `sp3_document_embedding` table referencing `sp3_document` + chunk metadata.
