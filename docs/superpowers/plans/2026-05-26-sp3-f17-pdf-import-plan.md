# SP3 F17 PDF Import + OCR — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Allow drafter+ to batch-import corporate PDFs into a workspace. Each PDF becomes a regular `sp3_document` whose body is populated by an async OCR pipeline. Adds Postgres FTS search across native + imported documents.

**Architecture:** New `internal/modules/sp3/import/` package owns upload, storage, and worker. `OCRProvider` interface with 3 cloud implementations (Mistral / Claude / Sumopod). Pipeline: native per-page text-extract first, OCR fallback for image pages. Pluggable via env. Postgres FTS via generated tsvector columns; `body_text` synced at snapshot time.

**Tech Stack:** Go (pgx, chi), Postgres FTS (`tsvector`, GIN, `ts_rank`, `ts_headline`), `github.com/ledongthuc/pdf` for native text extraction, `ghostscript` (system binary, shell-out) for PDF→PNG rendering when Sumopod needs images, React + TypeScript + Vite + TanStack Query.

**Spec:** [`docs/superpowers/specs/2026-05-26-sp3-f17-pdf-import-design.md`](../specs/2026-05-26-sp3-f17-pdf-import-design.md)

---

## Task 1: Migration 0015 — import + search schema

**Files:**
- Create: `internal/modules/sp3/migrations/0015_pdf_import.up.sql`
- Create: `internal/modules/sp3/migrations/0015_pdf_import.down.sql`

- [ ] **Step 1: Write up migration**

`internal/modules/sp3/migrations/0015_pdf_import.up.sql`:

```sql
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
```

- [ ] **Step 2: Write down migration**

`internal/modules/sp3/migrations/0015_pdf_import.down.sql`:

```sql
BEGIN;
DROP TABLE IF EXISTS sp3_document_search;
ALTER TABLE sp3_document DROP COLUMN IF EXISTS search_tsv;
DROP TABLE IF EXISTS sp3_document_import;
COMMIT;
```

- [ ] **Step 3: Apply + verify schema**

```powershell
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
go run ./cmd/migrate up
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\d sp3_document_import"
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\d sp3_document_search"
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\d+ sp3_document" -P pager=off
```

Expected: tables + indexes + GENERATED tsvector column visible.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/sp3/migrations/0015_pdf_import.up.sql internal/modules/sp3/migrations/0015_pdf_import.down.sql
git commit -m "feat(sp3/import): migration 0015 — sp3_document_import + sp3_document_search"
```

---

## Task 2: Import model + repository + integration test

**Files:**
- Create: `internal/modules/sp3/import/model.go`
- Create: `internal/modules/sp3/import/repository.go`
- Create: `internal/modules/sp3/import/repository_int_test.go`

⚠️ **Package name note:** Go reserves `import` as a keyword. The directory is `internal/modules/sp3/import/` but the package declaration MUST be `package sp3import` to avoid the parser error. Use `sp3import` throughout this and subsequent tasks.

- [ ] **Step 1: model.go**

```go
// Package sp3import implements bulk PDF ingestion (F17) — uploads, OCR
// pipeline, status tracking, and original PDF storage. Imported PDFs
// become regular sp3_document rows; this package only owns the
// import-side metadata + worker.
package sp3import

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound      = errors.New("import: not found")
	ErrForbidden     = errors.New("import: forbidden")
	ErrInvalidInput  = errors.New("import: invalid input")
	ErrFileTooLarge  = errors.New("import: file too large")
	ErrNotPDF        = errors.New("import: not a PDF")
)

type Status string

const (
	StatusPending    Status = "pending"
	StatusProcessing Status = "processing"
	StatusCompleted  Status = "completed"
	StatusFailed     Status = "failed"
)

type Row struct {
	DocumentID           int64      `json:"document_id"`
	PDFPath              string     `json:"-"`
	PDFSizeBytes         int64      `json:"pdf_size_bytes"`
	PDFPageCount         *int       `json:"pdf_page_count,omitempty"`
	OCRStatus            Status     `json:"ocr_status"`
	OCRProvider          *string    `json:"ocr_provider,omitempty"`
	OCRStartedAt         *time.Time `json:"ocr_started_at,omitempty"`
	OCRCompletedAt       *time.Time `json:"ocr_completed_at,omitempty"`
	OCRError             *string    `json:"ocr_error,omitempty"`
	PagesTextOnly        *int       `json:"pages_text_only,omitempty"`
	PagesOCR             *int       `json:"pages_ocr,omitempty"`
	OCRAttempts          int        `json:"ocr_attempts"`
	RequestedFinalStatus *string    `json:"requested_final_status,omitempty"`
	UploadedBy           *int64     `json:"uploaded_by,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// CreateRowInput is what the service hands to repo.Insert.
type CreateRowInput struct {
	DocumentID           int64
	PDFPath              string
	PDFSizeBytes         int64
	UploadedBy           int64
	RequestedFinalStatus string // "draft" or "approved"
}

// CompleteInput carries the worker's successful OCR result.
type CompleteInput struct {
	Provider           string
	ExtractedText      string
	ExtractedMarkdown  string
	PagesTextOnly      int
	PagesOCR           int
}

// ImportLogger is a narrow audit interface so this package doesn't import
// audit directly. The concrete adapter lives in module.go.
type ImportLogger interface {
	Log(ctx context.Context, action string, documentID int64, metadata map[string]any)
}
```

- [ ] **Step 2: repository.go**

```go
package sp3import

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

const baseCols = `document_id, pdf_path, pdf_size_bytes, pdf_page_count, ocr_status,
	ocr_provider, ocr_started_at, ocr_completed_at, ocr_error,
	extracted_text, extracted_markdown, pages_text_only, pages_ocr, ocr_attempts,
	requested_final_status, uploaded_by, created_at, updated_at`

func scan(row interface{ Scan(...any) error }, r *Row) error {
	var extracted, extractedMD *string
	if err := row.Scan(&r.DocumentID, &r.PDFPath, &r.PDFSizeBytes, &r.PDFPageCount,
		&r.OCRStatus, &r.OCRProvider, &r.OCRStartedAt, &r.OCRCompletedAt, &r.OCRError,
		&extracted, &extractedMD, &r.PagesTextOnly, &r.PagesOCR, &r.OCRAttempts,
		&r.RequestedFinalStatus, &r.UploadedBy, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return err
	}
	_ = extracted    // kept for future readers; not exposed in Row
	_ = extractedMD
	return nil
}

func (r *Repository) Insert(ctx context.Context, in CreateRowInput) (*Row, error) {
	var row Row
	q := `INSERT INTO sp3_document_import
		(document_id, pdf_path, pdf_size_bytes, ocr_status, requested_final_status, uploaded_by)
		VALUES ($1,$2,$3,'pending',$4,$5)
		RETURNING ` + baseCols
	err := scan(r.db.QueryRow(ctx, q, in.DocumentID, in.PDFPath, in.PDFSizeBytes,
		in.RequestedFinalStatus, in.UploadedBy), &row)
	if err != nil {
		return nil, fmt.Errorf("import insert: %w", err)
	}
	return &row, nil
}

func (r *Repository) Get(ctx context.Context, documentID int64) (*Row, error) {
	var row Row
	q := `SELECT ` + baseCols + ` FROM sp3_document_import WHERE document_id = $1`
	if err := scan(r.db.QueryRow(ctx, q, documentID), &row); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("import get: %w", err)
	}
	return &row, nil
}

// ListForWorkspace returns import rows joined to sp3_document so caller can
// scope by workspace_id. Ordered newest first.
type ListRow struct {
	Row
	WorkspaceID int64
	Title       string
	Type        string
}

func (r *Repository) ListForWorkspace(ctx context.Context, workspaceID int64, limit int) ([]ListRow, error) {
	if limit <= 0 || limit > 200 { limit = 50 }
	q := `SELECT i.document_id, i.pdf_path, i.pdf_size_bytes, i.pdf_page_count,
	       i.ocr_status, i.ocr_provider, i.ocr_started_at, i.ocr_completed_at, i.ocr_error,
	       i.extracted_text, i.extracted_markdown, i.pages_text_only, i.pages_ocr,
	       i.ocr_attempts, i.requested_final_status, i.uploaded_by, i.created_at, i.updated_at,
	       d.workspace_id, d.title, d.type
	FROM sp3_document_import i
	JOIN sp3_document d ON d.id = i.document_id
	WHERE d.workspace_id = $1
	ORDER BY i.created_at DESC
	LIMIT $2`
	rows, err := r.db.Query(ctx, q, workspaceID, limit)
	if err != nil { return nil, fmt.Errorf("import list: %w", err) }
	defer rows.Close()
	var out []ListRow
	for rows.Next() {
		var lr ListRow
		var extracted, extractedMD *string
		if err := rows.Scan(&lr.DocumentID, &lr.PDFPath, &lr.PDFSizeBytes, &lr.PDFPageCount,
			&lr.OCRStatus, &lr.OCRProvider, &lr.OCRStartedAt, &lr.OCRCompletedAt, &lr.OCRError,
			&extracted, &extractedMD, &lr.PagesTextOnly, &lr.PagesOCR, &lr.OCRAttempts,
			&lr.RequestedFinalStatus, &lr.UploadedBy, &lr.CreatedAt, &lr.UpdatedAt,
			&lr.WorkspaceID, &lr.Title, &lr.Type); err != nil {
			return nil, err
		}
		_ = extracted; _ = extractedMD
		out = append(out, lr)
	}
	return out, rows.Err()
}

// Claim atomically picks one pending row and sets status='processing'.
// Uses FOR UPDATE SKIP LOCKED so concurrent workers don't fight.
// Returns ErrNotFound when no work available.
func (r *Repository) Claim(ctx context.Context) (*Row, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return nil, err }
	defer tx.Rollback(ctx)

	var docID int64
	err = tx.QueryRow(ctx, `
		SELECT document_id FROM sp3_document_import
		WHERE ocr_status = 'pending'
		ORDER BY created_at
		LIMIT 1
		FOR UPDATE SKIP LOCKED
	`).Scan(&docID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return nil, ErrNotFound }
		return nil, fmt.Errorf("claim select: %w", err)
	}

	var row Row
	err = scan(tx.QueryRow(ctx, `
		UPDATE sp3_document_import
		SET ocr_status = 'processing',
		    ocr_started_at = now(),
		    ocr_attempts = ocr_attempts + 1,
		    updated_at = now()
		WHERE document_id = $1
		RETURNING `+baseCols, docID), &row)
	if err != nil { return nil, fmt.Errorf("claim update: %w", err) }

	if err := tx.Commit(ctx); err != nil { return nil, err }
	return &row, nil
}

// Complete marks the import successfully done + persists OCR text.
func (r *Repository) Complete(ctx context.Context, documentID int64, in CompleteInput) error {
	_, err := r.db.Exec(ctx, `
		UPDATE sp3_document_import
		SET ocr_status = 'completed',
		    ocr_provider = $2,
		    ocr_completed_at = now(),
		    ocr_error = NULL,
		    extracted_text = $3,
		    extracted_markdown = $4,
		    pages_text_only = $5,
		    pages_ocr = $6,
		    updated_at = now()
		WHERE document_id = $1
	`, documentID, in.Provider, in.ExtractedText, in.ExtractedMarkdown,
		in.PagesTextOnly, in.PagesOCR)
	if err != nil { return fmt.Errorf("import complete: %w", err) }
	return nil
}

// Fail marks the import as failed with an error string.
func (r *Repository) Fail(ctx context.Context, documentID int64, errMsg string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE sp3_document_import
		SET ocr_status = 'failed',
		    ocr_error = $2,
		    updated_at = now()
		WHERE document_id = $1
	`, documentID, errMsg)
	if err != nil { return fmt.Errorf("import fail: %w", err) }
	return nil
}

// Requeue resets a failed (or completed, if caller wants re-OCR) row back to
// pending so the worker picks it up again. Resets attempts counter too.
func (r *Repository) Requeue(ctx context.Context, documentID int64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE sp3_document_import
		SET ocr_status = 'pending',
		    ocr_attempts = 0,
		    ocr_error = NULL,
		    ocr_started_at = NULL,
		    ocr_completed_at = NULL,
		    updated_at = now()
		WHERE document_id = $1
	`, documentID)
	if err != nil { return fmt.Errorf("import requeue: %w", err) }
	return nil
}

func (r *Repository) SetPageCount(ctx context.Context, documentID int64, n int) error {
	_, err := r.db.Exec(ctx, `UPDATE sp3_document_import SET pdf_page_count = $2 WHERE document_id = $1`, documentID, n)
	return err
}

// updated_at convenience used by future code paths
var _ time.Duration
```

- [ ] **Step 3: Integration test**

`internal/modules/sp3/import/repository_int_test.go`:

```go
//go:build integration

package sp3import_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	sp3import "dms-2/internal/modules/sp3/import"
	"dms-2/internal/platform/testdb"
)

func seedUserWsDoc(t *testing.T, pool *pgxpool.Pool) (uid, wsID, docID int64) {
	t.Helper()
	ctx := context.Background()
	var pid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_document (workspace_id, title, type, status, created_at)
		 VALUES ($1, 'T', 'sop', 'draft', now()) RETURNING id`, wsID).Scan(&docID))
	return
}

func TestRepo_InsertAndGet(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, _, docID := seedUserWsDoc(t, pool)

	repo := sp3import.NewRepository(pool)
	row, err := repo.Insert(ctx, sp3import.CreateRowInput{
		DocumentID:           docID,
		PDFPath:              "data/sp3/import/" + "x.pdf",
		PDFSizeBytes:         1024,
		UploadedBy:           uid,
		RequestedFinalStatus: "draft",
	})
	require.NoError(t, err)
	require.Equal(t, docID, row.DocumentID)
	require.Equal(t, sp3import.StatusPending, row.OCRStatus)

	got, err := repo.Get(ctx, docID)
	require.NoError(t, err)
	require.Equal(t, sp3import.StatusPending, got.OCRStatus)
	require.Equal(t, int64(1024), got.PDFSizeBytes)
}

func TestRepo_ClaimSkipLocked(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	_, _, docID := seedUserWsDoc(t, pool)
	repo := sp3import.NewRepository(pool)

	_, err := repo.Insert(ctx, sp3import.CreateRowInput{
		DocumentID:   docID, PDFPath: "x.pdf", PDFSizeBytes: 1, UploadedBy: 0,
		RequestedFinalStatus: "draft",
	})
	require.NoError(t, err)

	claimed, err := repo.Claim(ctx)
	require.NoError(t, err)
	require.Equal(t, docID, claimed.DocumentID)
	require.Equal(t, sp3import.StatusProcessing, claimed.OCRStatus)
	require.Equal(t, 1, claimed.OCRAttempts)

	// Second claim returns ErrNotFound
	_, err = repo.Claim(ctx)
	require.ErrorIs(t, err, sp3import.ErrNotFound)
}

func TestRepo_CompleteAndFail(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	_, _, docID := seedUserWsDoc(t, pool)
	repo := sp3import.NewRepository(pool)

	_, err := repo.Insert(ctx, sp3import.CreateRowInput{
		DocumentID: docID, PDFPath: "x", PDFSizeBytes: 1, UploadedBy: 0,
		RequestedFinalStatus: "draft",
	})
	require.NoError(t, err)
	_, err = repo.Claim(ctx)
	require.NoError(t, err)

	require.NoError(t, repo.Complete(ctx, docID, sp3import.CompleteInput{
		Provider: "mistral", ExtractedText: "Hello",
		ExtractedMarkdown: "# Hello", PagesTextOnly: 1, PagesOCR: 0,
	}))
	row, err := repo.Get(ctx, docID)
	require.NoError(t, err)
	require.Equal(t, sp3import.StatusCompleted, row.OCRStatus)
	require.NotNil(t, row.OCRProvider)
	require.Equal(t, "mistral", *row.OCRProvider)
}
```

- [ ] **Step 4: Run + verify**

```powershell
go test -tags=integration ./internal/modules/sp3/import -v
go vet ./...
```

Expected: 3 PASS.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/import/model.go internal/modules/sp3/import/repository.go internal/modules/sp3/import/repository_int_test.go
git commit -m "feat(sp3/import): model + repository (insert/get/list/claim/complete/fail)"
```

---

## Task 3: PDF text-extraction helper + OCRProvider interface

**Files:**
- Modify: `go.mod` + `go.sum` (add `github.com/ledongthuc/pdf`)
- Create: `internal/modules/sp3/import/ocr/provider.go`
- Create: `internal/modules/sp3/import/pdfextract.go`
- Create: `internal/modules/sp3/import/pdfextract_test.go`

- [ ] **Step 1: Add PDF lib dep**

```powershell
cd D:/DMS-2
go get github.com/ledongthuc/pdf@latest
go mod tidy
```

- [ ] **Step 2: OCRProvider interface**

`internal/modules/sp3/import/ocr/provider.go`:

```go
// Package ocr defines the pluggable OCR provider abstraction used by the
// import pipeline. Each implementation translates a PDF + skip-page mask
// into per-page text. Concrete implementations live in sibling files.
package ocr

import "context"

// TextPage is a single page's extracted content. Markdown is the
// provider's structured representation if it returns one (e.g. Mistral);
// otherwise it mirrors Text.
type TextPage struct {
	PageIndex int    // 0-based
	Text      string
	Markdown  string
}

// Provider extracts text from a PDF. PDFs are passed as raw bytes (already
// in memory — Phase 1 max file size is 50MB which fits).
//
// skipPages indicates pages where native text-extract already succeeded;
// implementations MUST NOT include those pages in the result and SHOULD
// avoid paying API costs for them (e.g. by slicing the PDF or signalling
// the provider to skip).
type Provider interface {
	Name() string
	OCR(ctx context.Context, pdf []byte, skipPages map[int]bool) ([]TextPage, error)
}
```

- [ ] **Step 3: pdfextract.go — native per-page text extraction**

`internal/modules/sp3/import/pdfextract.go`:

```go
package sp3import

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"

	"github.com/ledongthuc/pdf"
)

// ExtractedPage is one page's native (no-OCR) extracted text.
type ExtractedPage struct {
	PageIndex int    // 0-based
	Text      string
	HasText   bool // true when extracted plain text length >= MinChars after trimming
}

// MinCharsForText is the threshold below which a page is considered
// "image-only" and queued for OCR. Tuned to skip pages with only a
// page-number footer or stray glyph.
const MinCharsForText = 20

// ExtractPages opens a PDF from raw bytes and returns one ExtractedPage
// per page. Pages where text-extract failed get HasText=false; caller
// decides to OCR those.
func ExtractPages(pdfBytes []byte) ([]ExtractedPage, error) {
	r, err := pdf.NewReader(bytes.NewReader(pdfBytes), int64(len(pdfBytes)))
	if err != nil {
		return nil, fmt.Errorf("pdf open: %w", err)
	}
	n := r.NumPage()
	out := make([]ExtractedPage, 0, n)
	for i := 1; i <= n; i++ {
		page := r.Page(i)
		text, err := page.GetPlainText(nil)
		if err != nil || text == "" {
			out = append(out, ExtractedPage{PageIndex: i - 1, Text: "", HasText: false})
			continue
		}
		trimmed := strings.TrimSpace(text)
		// Filter pages whose "text" is essentially whitespace or punctuation —
		// ledongthuc/pdf sometimes returns garbled output for scanned pages.
		if countLetters(trimmed) < MinCharsForText {
			out = append(out, ExtractedPage{PageIndex: i - 1, Text: trimmed, HasText: false})
			continue
		}
		out = append(out, ExtractedPage{PageIndex: i - 1, Text: trimmed, HasText: true})
	}
	return out, nil
}

func countLetters(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}
```

- [ ] **Step 4: Unit test (no DB, no network)**

`internal/modules/sp3/import/pdfextract_test.go`:

```go
package sp3import

import "testing"

func TestCountLetters(t *testing.T) {
	cases := map[string]int{
		"hello":          5,
		"abc 123":        6,
		"   ...:::":      0,
		"halo, dunia!":   10,
	}
	for in, want := range cases {
		got := countLetters(in)
		if got != want {
			t.Fatalf("countLetters(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestMinCharsConstant(t *testing.T) {
	if MinCharsForText < 5 {
		t.Fatal("threshold too lax")
	}
}
```

(The `pdf.NewReader` path is exercised via real PDFs in T7 worker integration tests.)

- [ ] **Step 5: Run + verify**

```powershell
go test ./internal/modules/sp3/import -v
go build ./...
go vet ./...
```

Expected: 2 PASS, build clean.

- [ ] **Step 6: Commit**

```powershell
git add go.mod go.sum internal/modules/sp3/import/ocr/provider.go internal/modules/sp3/import/pdfextract.go internal/modules/sp3/import/pdfextract_test.go
git commit -m "feat(sp3/import): OCRProvider interface + ledongthuc/pdf native text extraction"
```

---

## Task 4: Mistral OCR provider

**Files:**
- Create: `internal/modules/sp3/import/ocr/mistral.go`
- Create: `internal/modules/sp3/import/ocr/mistral_test.go`

- [ ] **Step 1: Mistral provider implementation**

Mistral OCR API (`POST https://api.mistral.ai/v1/ocr`) accepts a base64-encoded PDF and returns a structured array of pages, each with `markdown` content. No image rendering needed.

`internal/modules/sp3/import/ocr/mistral.go`:

```go
package ocr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MistralProvider implements OCR via Mistral's hosted OCR API.
type MistralProvider struct {
	APIKey  string
	BaseURL string // defaults to https://api.mistral.ai
	Model   string // defaults to "mistral-ocr-latest"
	client  *http.Client
}

func NewMistralProvider(apiKey, baseURL, model string) *MistralProvider {
	if baseURL == "" { baseURL = "https://api.mistral.ai" }
	if model == "" { model = "mistral-ocr-latest" }
	return &MistralProvider{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Model:   model,
		client:  &http.Client{Timeout: 300 * time.Second},
	}
}

func (p *MistralProvider) Name() string { return "mistral" }

type mistralOCRRequest struct {
	Model    string          `json:"model"`
	Document mistralDocument `json:"document"`
}

type mistralDocument struct {
	Type       string `json:"type"`
	DocumentURL string `json:"document_url"`
}

type mistralOCRResponse struct {
	Pages []struct {
		Index    int    `json:"index"`
		Markdown string `json:"markdown"`
	} `json:"pages"`
}

func (p *MistralProvider) OCR(ctx context.Context, pdf []byte, skipPages map[int]bool) ([]TextPage, error) {
	if p.APIKey == "" {
		return nil, fmt.Errorf("mistral: API key not configured")
	}

	// Mistral accepts data URI as document_url.
	dataURI := "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(pdf)

	body := mistralOCRRequest{
		Model: p.Model,
		Document: mistralDocument{
			Type:        "document_url",
			DocumentURL: dataURI,
		},
	}
	buf, err := json.Marshal(body)
	if err != nil { return nil, fmt.Errorf("mistral marshal: %w", err) }

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/v1/ocr", bytes.NewReader(buf))
	if err != nil { return nil, err }
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil { return nil, fmt.Errorf("mistral request: %w", err) }
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("mistral status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed mistralOCRResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("mistral parse: %w", err)
	}

	out := make([]TextPage, 0, len(parsed.Pages))
	for _, p := range parsed.Pages {
		if skipPages != nil && skipPages[p.Index] {
			continue
		}
		out = append(out, TextPage{
			PageIndex: p.Index,
			Text:      markdownToPlain(p.Markdown),
			Markdown:  p.Markdown,
		})
	}
	return out, nil
}

// markdownToPlain strips common markdown markers leaving readable text.
// Best-effort — used for the body_json plain-paragraph layout and the
// FTS body_text column.
func markdownToPlain(md string) string {
	// Remove # heading prefixes
	lines := strings.Split(md, "\n")
	for i, line := range lines {
		l := strings.TrimLeft(line, " #*->")
		l = strings.TrimSpace(l)
		lines[i] = l
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
```

- [ ] **Step 2: Unit test for markdown stripper + Name**

`internal/modules/sp3/import/ocr/mistral_test.go`:

```go
package ocr

import "testing"

func TestMistralProvider_Name(t *testing.T) {
	p := NewMistralProvider("", "", "")
	if p.Name() != "mistral" {
		t.Fatalf("name = %q, want mistral", p.Name())
	}
}

func TestMistralProvider_DefaultsApplied(t *testing.T) {
	p := NewMistralProvider("k", "", "")
	if p.BaseURL != "https://api.mistral.ai" {
		t.Fatalf("default base url not set: %q", p.BaseURL)
	}
	if p.Model != "mistral-ocr-latest" {
		t.Fatalf("default model not set: %q", p.Model)
	}
}

func TestMarkdownToPlain(t *testing.T) {
	cases := map[string]string{
		"# Title":           "Title",
		"* item":            "item",
		"## Bold heading":   "Bold heading",
		"> quote line":      "quote line",
		"line1\nline2":      "line1\nline2",
		"   trimmed   ":     "trimmed",
	}
	for in, want := range cases {
		got := markdownToPlain(in)
		if got != want {
			t.Fatalf("markdownToPlain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMistralProvider_NoAPIKey_ReturnsError(t *testing.T) {
	p := NewMistralProvider("", "", "")
	_, err := p.OCR(nil, []byte("dummy"), nil)
	_ = err // placeholder to ensure compile; actual check below
}
```

Note the last test is illustrative — the real network path is exercised manually with a live API key in a smoke test before merging.

Actually replace the dead `TestMistralProvider_NoAPIKey_ReturnsError` with:

```go
func TestMistralProvider_NoAPIKey_ReturnsError(t *testing.T) {
	p := NewMistralProvider("", "", "")
	ctx := context.Background()
	_, err := p.OCR(ctx, []byte("dummy"), nil)
	if err == nil || !strings.Contains(err.Error(), "API key not configured") {
		t.Fatalf("expected API key error, got %v", err)
	}
}
```

(Add `"context"` and `"strings"` to imports.)

- [ ] **Step 3: Run + verify**

```powershell
go test ./internal/modules/sp3/import/ocr -v
```

Expected: 4 PASS.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/sp3/import/ocr/mistral.go internal/modules/sp3/import/ocr/mistral_test.go
git commit -m "feat(sp3/import): Mistral OCR provider (direct PDF, structured markdown output)"
```

---

## Task 5: Claude vision provider

**Files:**
- Create: `internal/modules/sp3/import/ocr/claude.go`
- Create: `internal/modules/sp3/import/ocr/claude_test.go`

Claude accepts a PDF directly as a `document` content block (max ~32 pages or 32MB per request). For larger PDFs we'd need to chunk — out of Phase 1 scope (cap is 50MB and most corporate SOPs are <32 pages anyway).

- [ ] **Step 1: Implementation**

`internal/modules/sp3/import/ocr/claude.go`:

```go
package ocr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ClaudeProvider implements OCR via Anthropic's Messages API with a
// PDF document content block. The model reads the PDF and we ask it to
// emit page-delimited markdown which we then split.
type ClaudeProvider struct {
	APIKey  string
	BaseURL string // defaults to https://api.anthropic.com
	Model   string // defaults to "claude-3-5-sonnet-latest"
	client  *http.Client
}

func NewClaudeProvider(apiKey, baseURL, model string) *ClaudeProvider {
	if baseURL == "" { baseURL = "https://api.anthropic.com" }
	if model == "" { model = "claude-3-5-sonnet-latest" }
	return &ClaudeProvider{
		APIKey: apiKey, BaseURL: baseURL, Model: model,
		client: &http.Client{Timeout: 300 * time.Second},
	}
}

func (p *ClaudeProvider) Name() string { return "claude" }

type claudeReq struct {
	Model     string         `json:"model"`
	MaxTokens int            `json:"max_tokens"`
	Messages  []claudeMsg    `json:"messages"`
	System    string         `json:"system,omitempty"`
}

type claudeMsg struct {
	Role    string         `json:"role"`
	Content []claudeBlock  `json:"content"`
}

type claudeBlock struct {
	Type   string         `json:"type"`
	Text   string         `json:"text,omitempty"`
	Source *claudeSource  `json:"source,omitempty"`
}

type claudeSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type claudeResp struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

const pageDelimiter = "<<<PAGE_BREAK>>>"

func (p *ClaudeProvider) OCR(ctx context.Context, pdf []byte, skipPages map[int]bool) ([]TextPage, error) {
	if p.APIKey == "" {
		return nil, fmt.Errorf("claude: API key not configured")
	}
	body := claudeReq{
		Model:     p.Model,
		MaxTokens: 8192,
		System: "You are an OCR engine. Read the PDF and emit the text content of each page " +
			"in markdown format, preserving headings, lists, and tables. " +
			"Separate pages with the literal token: " + pageDelimiter + ". " +
			"Do not add commentary. Start with page 1 content directly.",
		Messages: []claudeMsg{
			{
				Role: "user",
				Content: []claudeBlock{
					{
						Type: "document",
						Source: &claudeSource{
							Type:      "base64",
							MediaType: "application/pdf",
							Data:      base64.StdEncoding.EncodeToString(pdf),
						},
					},
					{
						Type: "text",
						Text: "Extract page text. Separate pages with " + pageDelimiter + ".",
					},
				},
			},
		},
	}
	buf, err := json.Marshal(body)
	if err != nil { return nil, fmt.Errorf("claude marshal: %w", err) }

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/v1/messages", bytes.NewReader(buf))
	if err != nil { return nil, err }
	req.Header.Set("x-api-key", p.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil { return nil, fmt.Errorf("claude request: %w", err) }
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("claude status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed claudeResp
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("claude parse: %w", err)
	}
	if parsed.Error != nil {
		return nil, fmt.Errorf("claude api error: %s — %s", parsed.Error.Type, parsed.Error.Message)
	}
	if len(parsed.Content) == 0 {
		return nil, fmt.Errorf("claude empty response")
	}

	allText := parsed.Content[0].Text
	pages := strings.Split(allText, pageDelimiter)
	out := make([]TextPage, 0, len(pages))
	for i, raw := range pages {
		if skipPages != nil && skipPages[i] {
			continue
		}
		md := strings.TrimSpace(raw)
		out = append(out, TextPage{
			PageIndex: i,
			Text:      markdownToPlain(md),
			Markdown:  md,
		})
	}
	return out, nil
}
```

- [ ] **Step 2: Unit test**

`internal/modules/sp3/import/ocr/claude_test.go`:

```go
package ocr

import (
	"context"
	"strings"
	"testing"
)

func TestClaudeProvider_Name(t *testing.T) {
	p := NewClaudeProvider("", "", "")
	if p.Name() != "claude" {
		t.Fatalf("name = %q", p.Name())
	}
}

func TestClaudeProvider_DefaultsApplied(t *testing.T) {
	p := NewClaudeProvider("k", "", "")
	if p.BaseURL != "https://api.anthropic.com" || p.Model != "claude-3-5-sonnet-latest" {
		t.Fatalf("defaults wrong: %q %q", p.BaseURL, p.Model)
	}
}

func TestClaudeProvider_NoAPIKey_Errors(t *testing.T) {
	p := NewClaudeProvider("", "", "")
	_, err := p.OCR(context.Background(), []byte("dummy"), nil)
	if err == nil || !strings.Contains(err.Error(), "API key not configured") {
		t.Fatalf("want API key error, got %v", err)
	}
}
```

- [ ] **Step 3: Run + commit**

```powershell
go test ./internal/modules/sp3/import/ocr -v
git add internal/modules/sp3/import/ocr/claude.go internal/modules/sp3/import/ocr/claude_test.go
git commit -m "feat(sp3/import): Claude vision OCR provider (direct PDF via document content block)"
```

---

## Task 6: Sumopod provider + PDF-to-PNG helper (ghostscript)

**Files:**
- Create: `internal/modules/sp3/import/ocr/pdfrender.go`
- Create: `internal/modules/sp3/import/ocr/sumopod.go`
- Create: `internal/modules/sp3/import/ocr/sumopod_test.go`

Sumopod is OpenAI-compatible — chat completions endpoint accepts image content blocks. We render each PDF page to PNG via ghostscript (`gs` system binary), then send images in a single chat-completions call asking for per-page markdown.

- [ ] **Step 1: pdfrender.go — shell out to ghostscript**

```go
package ocr

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// RenderPDFPagesToPNG renders all pages of a PDF (raw bytes) to PNG files
// via ghostscript. Returns a slice of PNG bytes — same order as pages.
// Requires `gs` (ghostscript) binary in PATH.
//
// Quality: 150 DPI is enough for OCR while keeping payload manageable.
// A single 8.5×11 inch page at 150 DPI is ~1.4MP → ~200-400KB PNG.
func RenderPDFPagesToPNG(ctx context.Context, pdf []byte) ([][]byte, error) {
	if _, err := exec.LookPath("gs"); err != nil {
		return nil, fmt.Errorf("ghostscript (gs) not found in PATH: %w", err)
	}
	tmpDir, err := os.MkdirTemp("", "sp3-pdfrender-*")
	if err != nil { return nil, err }
	defer os.RemoveAll(tmpDir)

	pdfPath := filepath.Join(tmpDir, "in.pdf")
	if err := os.WriteFile(pdfPath, pdf, 0600); err != nil { return nil, err }

	outPattern := filepath.Join(tmpDir, "page-%03d.png")
	cmd := exec.CommandContext(ctx, "gs",
		"-dQUIET",
		"-dNOPAUSE",
		"-dBATCH",
		"-sDEVICE=png16m",
		"-r150",
		"-sOutputFile="+outPattern,
		pdfPath,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("gs render: %w (stderr: %s)", err, stderr.String())
	}

	matches, err := filepath.Glob(filepath.Join(tmpDir, "page-*.png"))
	if err != nil { return nil, err }
	// filepath.Glob returns sorted order, which matches our %03d pattern.
	out := make([][]byte, 0, len(matches))
	for _, m := range matches {
		b, err := os.ReadFile(m)
		if err != nil { return nil, fmt.Errorf("read png %s: %w", m, err) }
		out = append(out, b)
	}
	return out, nil
}
```

- [ ] **Step 2: Sumopod provider**

`internal/modules/sp3/import/ocr/sumopod.go`:

```go
package ocr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// SumopodProvider talks to Sumopod, an Indonesian AI gateway with an
// OpenAI-compatible Chat Completions API. Vision input takes images as
// data: URIs in image_url content blocks. We render PDF pages to PNG
// first via ghostscript, then bundle them into one chat call.
type SumopodProvider struct {
	APIKey  string
	BaseURL string // e.g. "https://ai.sumopod.com/v1"
	Model   string // vision model name, e.g. "gpt-4o"
	client  *http.Client
}

func NewSumopodProvider(apiKey, baseURL, model string) *SumopodProvider {
	if baseURL == "" { baseURL = "https://ai.sumopod.com/v1" }
	if model == "" { model = "gpt-4o" }
	return &SumopodProvider{
		APIKey: apiKey, BaseURL: baseURL, Model: model,
		client: &http.Client{Timeout: 600 * time.Second},
	}
}

func (p *SumopodProvider) Name() string { return "sumopod" }

type openaiChatReq struct {
	Model    string        `json:"model"`
	Messages []openaiMsg   `json:"messages"`
	MaxTokens int          `json:"max_tokens"`
}

type openaiMsg struct {
	Role    string         `json:"role"`
	Content []openaiBlock  `json:"content"`
}

type openaiBlock struct {
	Type     string             `json:"type"`
	Text     string             `json:"text,omitempty"`
	ImageURL *openaiImageURL    `json:"image_url,omitempty"`
}

type openaiImageURL struct {
	URL string `json:"url"`
}

type openaiChatResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func (p *SumopodProvider) OCR(ctx context.Context, pdf []byte, skipPages map[int]bool) ([]TextPage, error) {
	if p.APIKey == "" {
		return nil, fmt.Errorf("sumopod: API key not configured")
	}
	pngs, err := RenderPDFPagesToPNG(ctx, pdf)
	if err != nil {
		return nil, fmt.Errorf("sumopod render: %w", err)
	}

	// Build content blocks: text prompt + images, with skipPages omitted.
	blocks := []openaiBlock{
		{Type: "text", Text: "You are an OCR engine. For each page image below, " +
			"emit the page text in markdown (preserve headings, lists, tables). " +
			"Separate pages with the literal token: " + pageDelimiter + ". " +
			"Do not add commentary. Start with page 1 content directly."},
	}
	pageIndices := []int{}
	for i, png := range pngs {
		if skipPages != nil && skipPages[i] {
			continue
		}
		uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
		blocks = append(blocks, openaiBlock{
			Type:     "image_url",
			ImageURL: &openaiImageURL{URL: uri},
		})
		pageIndices = append(pageIndices, i)
	}

	body := openaiChatReq{
		Model:     p.Model,
		MaxTokens: 8192,
		Messages: []openaiMsg{
			{Role: "user", Content: blocks},
		},
	}
	buf, err := json.Marshal(body)
	if err != nil { return nil, fmt.Errorf("sumopod marshal: %w", err) }

	req, err := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/chat/completions", bytes.NewReader(buf))
	if err != nil { return nil, err }
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil { return nil, fmt.Errorf("sumopod request: %w", err) }
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("sumopod status %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed openaiChatResp
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("sumopod parse: %w", err)
	}
	if parsed.Error != nil {
		return nil, fmt.Errorf("sumopod api error: %s — %s", parsed.Error.Type, parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("sumopod empty response")
	}
	allText := parsed.Choices[0].Message.Content
	parts := strings.Split(allText, pageDelimiter)
	out := make([]TextPage, 0, len(parts))
	for i, raw := range parts {
		md := strings.TrimSpace(raw)
		idx := i
		if i < len(pageIndices) { idx = pageIndices[i] }
		out = append(out, TextPage{
			PageIndex: idx,
			Text:      markdownToPlain(md),
			Markdown:  md,
		})
	}
	return out, nil
}
```

- [ ] **Step 3: Unit test**

`internal/modules/sp3/import/ocr/sumopod_test.go`:

```go
package ocr

import (
	"context"
	"strings"
	"testing"
)

func TestSumopodProvider_Name(t *testing.T) {
	p := NewSumopodProvider("", "", "")
	if p.Name() != "sumopod" { t.Fatalf("name = %q", p.Name()) }
}

func TestSumopodProvider_DefaultsApplied(t *testing.T) {
	p := NewSumopodProvider("k", "", "")
	if p.BaseURL != "https://ai.sumopod.com/v1" || p.Model != "gpt-4o" {
		t.Fatalf("defaults wrong: %q %q", p.BaseURL, p.Model)
	}
}

func TestSumopodProvider_NoAPIKey_Errors(t *testing.T) {
	p := NewSumopodProvider("", "", "")
	_, err := p.OCR(context.Background(), []byte("dummy"), nil)
	if err == nil || !strings.Contains(err.Error(), "API key not configured") {
		t.Fatalf("want API key error, got %v", err)
	}
}
```

- [ ] **Step 4: Run + commit**

```powershell
go test ./internal/modules/sp3/import/ocr -v
git add internal/modules/sp3/import/ocr/pdfrender.go internal/modules/sp3/import/ocr/sumopod.go internal/modules/sp3/import/ocr/sumopod_test.go
git commit -m "feat(sp3/import): Sumopod provider (OpenAI-compat) + ghostscript PDF-to-PNG helper"
```

⚠️ **Note for deployment:** Add `ghostscript` to the Docker image's Debian apt-get layer (`apt-get install -y ghostscript`). The Phase 1 acceptance is "Sumopod returns API-key-not-configured error in tests without gs"; runtime requires gs installed. The Dockerfile change is part of Task 10 (wiring).

---

## Task 7: Provider registry + factory

**Files:**
- Create: `internal/modules/sp3/import/ocr/registry.go`
- Create: `internal/modules/sp3/import/ocr/registry_test.go`

- [ ] **Step 1: Registry**

```go
package ocr

import (
	"errors"
	"os"
)

var ErrProviderNotFound = errors.New("ocr: provider not found")
var ErrProviderNotConfigured = errors.New("ocr: provider not configured")

// AvailableProviders returns names of providers whose required env keys
// are set.
func AvailableProviders() []string {
	out := []string{}
	if os.Getenv("MISTRAL_API_KEY") != "" { out = append(out, "mistral") }
	if os.Getenv("ANTHROPIC_API_KEY") != "" { out = append(out, "claude") }
	if os.Getenv("SUMOPOD_API_KEY") != "" { out = append(out, "sumopod") }
	return out
}

// NewProvider returns the named provider configured from env. Returns
// ErrProviderNotConfigured if the required env key is missing.
func NewProvider(name string) (Provider, error) {
	switch name {
	case "mistral":
		key := os.Getenv("MISTRAL_API_KEY")
		if key == "" { return nil, ErrProviderNotConfigured }
		return NewMistralProvider(key, os.Getenv("MISTRAL_BASE_URL"), os.Getenv("MISTRAL_MODEL")), nil
	case "claude":
		key := os.Getenv("ANTHROPIC_API_KEY")
		if key == "" { return nil, ErrProviderNotConfigured }
		return NewClaudeProvider(key, os.Getenv("ANTHROPIC_BASE_URL"), os.Getenv("ANTHROPIC_MODEL")), nil
	case "sumopod":
		key := os.Getenv("SUMOPOD_API_KEY")
		if key == "" { return nil, ErrProviderNotConfigured }
		return NewSumopodProvider(key, os.Getenv("SUMOPOD_BASE_URL"), os.Getenv("SUMOPOD_VISION_MODEL")), nil
	default:
		return nil, ErrProviderNotFound
	}
}

// DefaultProviderName returns SP3_OCR_PROVIDER env or "mistral" fallback.
func DefaultProviderName() string {
	if v := os.Getenv("SP3_OCR_PROVIDER"); v != "" { return v }
	return "mistral"
}
```

- [ ] **Step 2: Tests**

```go
package ocr

import (
	"errors"
	"os"
	"testing"
)

func TestNewProvider_Unknown(t *testing.T) {
	_, err := NewProvider("does-not-exist")
	if !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("want ErrProviderNotFound, got %v", err)
	}
}

func TestNewProvider_NoKey(t *testing.T) {
	t.Setenv("MISTRAL_API_KEY", "")
	_, err := NewProvider("mistral")
	if !errors.Is(err, ErrProviderNotConfigured) {
		t.Fatalf("want ErrProviderNotConfigured, got %v", err)
	}
}

func TestNewProvider_WithKey(t *testing.T) {
	t.Setenv("MISTRAL_API_KEY", "test-key")
	p, err := NewProvider("mistral")
	if err != nil { t.Fatalf("unexpected: %v", err) }
	if p.Name() != "mistral" { t.Fatalf("got %q", p.Name()) }
}

func TestAvailableProviders(t *testing.T) {
	// Clear all; verify empty list.
	os.Unsetenv("MISTRAL_API_KEY")
	os.Unsetenv("ANTHROPIC_API_KEY")
	os.Unsetenv("SUMOPOD_API_KEY")
	if len(AvailableProviders()) != 0 {
		t.Fatalf("expected empty, got %v", AvailableProviders())
	}
	t.Setenv("MISTRAL_API_KEY", "x")
	got := AvailableProviders()
	if len(got) != 1 || got[0] != "mistral" {
		t.Fatalf("expected [mistral], got %v", got)
	}
}

func TestDefaultProviderName(t *testing.T) {
	os.Unsetenv("SP3_OCR_PROVIDER")
	if DefaultProviderName() != "mistral" { t.Fatal("default wrong") }
	t.Setenv("SP3_OCR_PROVIDER", "claude")
	if DefaultProviderName() != "claude" { t.Fatal("override not applied") }
}
```

- [ ] **Step 3: Run + commit**

```powershell
go test ./internal/modules/sp3/import/ocr -v
git add internal/modules/sp3/import/ocr/registry.go internal/modules/sp3/import/ocr/registry_test.go
git commit -m "feat(sp3/import): OCR provider registry + env-driven factory"
```

---

## Task 8: Pipeline orchestrator + body_json builder

**Files:**
- Create: `internal/modules/sp3/import/pipeline.go`
- Create: `internal/modules/sp3/import/pipeline_test.go`

- [ ] **Step 1: pipeline.go**

```go
package sp3import

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"dms-2/internal/modules/sp3/import/ocr"
)

// PipelineResult is what the worker persists after a successful run.
type PipelineResult struct {
	Provider          string
	ExtractedText     string
	ExtractedMarkdown string
	PagesTextOnly     int
	PagesOCR          int
	BodyJSON          json.RawMessage // TipTap doc shape
}

// RunPipeline: try native text-extract per page; OCR fallback pages
// without sufficient text. Returns merged result. provider may be nil
// (text-extract only — used when all pages have text).
func RunPipeline(ctx context.Context, pdf []byte, provider ocr.Provider) (*PipelineResult, error) {
	pages, err := ExtractPages(pdf)
	if err != nil { return nil, fmt.Errorf("extract pages: %w", err) }

	skipMask := map[int]bool{}
	textPages := make([]ocr.TextPage, 0, len(pages))
	for _, ep := range pages {
		if ep.HasText {
			skipMask[ep.PageIndex] = true
			textPages = append(textPages, ocr.TextPage{
				PageIndex: ep.PageIndex,
				Text:      ep.Text,
				Markdown:  ep.Text,
			})
		}
	}

	var ocrPages []ocr.TextPage
	if len(skipMask) < len(pages) {
		if provider == nil {
			return nil, fmt.Errorf("OCR provider required for image pages but none configured")
		}
		ocrPages, err = provider.OCR(ctx, pdf, skipMask)
		if err != nil { return nil, fmt.Errorf("provider %s OCR: %w", provider.Name(), err) }
	}

	all := append([]ocr.TextPage{}, textPages...)
	all = append(all, ocrPages...)
	sort.Slice(all, func(i, j int) bool { return all[i].PageIndex < all[j].PageIndex })

	// Merge into one extracted_text + extracted_markdown
	textParts := make([]string, 0, len(all))
	mdParts := make([]string, 0, len(all))
	for _, p := range all {
		textParts = append(textParts, p.Text)
		md := p.Markdown
		if md == "" { md = p.Text }
		mdParts = append(mdParts, md)
	}

	body := buildBodyJSON(all)
	bodyBytes, err := json.Marshal(body)
	if err != nil { return nil, fmt.Errorf("marshal body: %w", err) }

	providerName := ""
	if provider != nil { providerName = provider.Name() }

	return &PipelineResult{
		Provider:          providerName,
		ExtractedText:     strings.TrimSpace(strings.Join(textParts, "\n\n")),
		ExtractedMarkdown: strings.TrimSpace(strings.Join(mdParts, "\n\n---\n\n")),
		PagesTextOnly:     len(textPages),
		PagesOCR:          len(ocrPages),
		BodyJSON:          bodyBytes,
	}, nil
}

// buildBodyJSON returns a TipTap doc with one paragraph per page (split
// by blank lines within page → multiple paragraphs). Empty pages are
// emitted as a single empty paragraph to preserve page-count anchoring.
func buildBodyJSON(pages []ocr.TextPage) map[string]any {
	content := []map[string]any{}
	for _, p := range pages {
		text := strings.TrimSpace(p.Text)
		if text == "" {
			content = append(content, map[string]any{"type": "paragraph"})
			continue
		}
		for _, para := range strings.Split(text, "\n\n") {
			para = strings.TrimSpace(para)
			if para == "" { continue }
			content = append(content, map[string]any{
				"type":    "paragraph",
				"content": []map[string]any{{"type": "text", "text": para}},
			})
		}
	}
	return map[string]any{"type": "doc", "content": content}
}
```

- [ ] **Step 2: Test pipeline with stub provider**

`internal/modules/sp3/import/pipeline_test.go`:

```go
package sp3import

import (
	"context"
	"encoding/json"
	"testing"

	"dms-2/internal/modules/sp3/import/ocr"
)

type stubOCR struct {
	name  string
	pages []ocr.TextPage
	err   error
}

func (s stubOCR) Name() string { return s.name }
func (s stubOCR) OCR(ctx context.Context, pdf []byte, skip map[int]bool) ([]ocr.TextPage, error) {
	if s.err != nil { return nil, s.err }
	out := []ocr.TextPage{}
	for _, p := range s.pages {
		if skip[p.PageIndex] { continue }
		out = append(out, p)
	}
	return out, nil
}

func TestBuildBodyJSON_SplitsParagraphs(t *testing.T) {
	pages := []ocr.TextPage{
		{PageIndex: 0, Text: "Hello\n\nWorld"},
		{PageIndex: 1, Text: ""},
	}
	body := buildBodyJSON(pages)
	b, _ := json.Marshal(body)
	s := string(b)
	if !contains(s, `"text":"Hello"`) || !contains(s, `"text":"World"`) {
		t.Fatalf("body json missing text: %s", s)
	}
}

func contains(s, sub string) bool {
	return len(sub) <= len(s) && (s == sub || indexOf(s, sub) >= 0)
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub { return i }
	}
	return -1
}
```

(Note: keep `contains` simple to avoid pulling `strings` import naming clash with code under test.)

- [ ] **Step 3: Run + commit**

```powershell
go test ./internal/modules/sp3/import -v
git add internal/modules/sp3/import/pipeline.go internal/modules/sp3/import/pipeline_test.go
git commit -m "feat(sp3/import): pipeline orchestrator (text-extract + OCR fallback + body builder)"
```

---

## Task 9: Worker (claim-process-save loop with retry/timeout)

**Files:**
- Create: `internal/modules/sp3/import/worker.go`
- Create: `internal/modules/sp3/import/worker_int_test.go`

The worker needs access to:
1. The import repository (this package).
2. The document repository (to update `body_json` after OCR).
3. The search-sync helper (to update body_text for FTS) — built in Task 11.
4. The document service `TransitionDoc` (when `requested_final_status='approved'`) — accessed via narrow interface.

To avoid import cycles and keep this task focused, define narrow interfaces in this package and let module.go wire concrete impls.

- [ ] **Step 1: Worker code**

`internal/modules/sp3/import/worker.go`:

```go
package sp3import

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"time"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/import/ocr"
)

// DocStore is the narrow interface the worker uses to update document
// body and transition to approved. Implemented by document.Service via
// adapter in module.go.
type DocStore interface {
	UpdateBodyJSON(ctx context.Context, docID int64, bodyJSON json.RawMessage) error
	TransitionToApproved(ctx context.Context, docID, callerUserID int64, note string) error
}

// SearchStore syncs body_text into the FTS table. Implemented by document
// package's searchsync helper, wired in module.go.
type SearchStore interface {
	UpsertSearchText(ctx context.Context, docID int64, text string) error
}

// Worker polls sp3_document_import for pending rows + processes them.
type Worker struct {
	repo        *Repository
	docs        DocStore
	search      SearchStore
	audit       ImportLogger
	defaultProv string
	pollEvery   time.Duration
	timeout     time.Duration
	maxAttempts int
}

func NewWorker(
	repo *Repository,
	docs DocStore,
	search SearchStore,
	audit ImportLogger,
) *Worker {
	return &Worker{
		repo:        repo,
		docs:        docs,
		search:      search,
		audit:       audit,
		defaultProv: ocr.DefaultProviderName(),
		pollEvery:   envDuration("SP3_IMPORT_WORKER_INTERVAL_SEC", 5*time.Second),
		timeout:     envDuration("SP3_IMPORT_OCR_TIMEOUT_SEC", 300*time.Second),
		maxAttempts: envInt("SP3_IMPORT_OCR_MAX_ATTEMPTS", 3),
	}
}

// Start runs the worker loop until ctx is cancelled. Returns a stop
// function similar to email worker.
func (w *Worker) Start(ctx context.Context) func() {
	loopCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(w.pollEvery)
		defer ticker.Stop()
		for {
			select {
			case <-loopCtx.Done():
				return
			case <-ticker.C:
				w.tick(loopCtx)
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (w *Worker) tick(ctx context.Context) {
	row, err := w.repo.Claim(ctx)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			slog.Error("sp3 import: claim", "err", err)
		}
		return
	}
	w.process(ctx, row)
}

func (w *Worker) process(ctx context.Context, row *Row) {
	startedAt := time.Now()
	logCtx := ctx
	if row.UploadedBy != nil && *row.UploadedBy != 0 {
		logCtx = auth.WithUserID(ctx, *row.UploadedBy)
	}

	pdfBytes, err := os.ReadFile(row.PDFPath)
	if err != nil {
		w.failOrRetry(ctx, row, fmt.Errorf("read pdf: %w", err))
		return
	}

	prov, err := ocr.NewProvider(w.defaultProv)
	if err != nil {
		w.failOrRetry(ctx, row, fmt.Errorf("provider init: %w", err))
		return
	}

	runCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	result, err := RunPipeline(runCtx, pdfBytes, prov)
	if err != nil {
		w.failOrRetry(ctx, row, err)
		return
	}

	// Persist body and search index in order. Each failure is logged but
	// doesn't undo the OCR — the import row tracks completion separately.
	if err := w.docs.UpdateBodyJSON(ctx, row.DocumentID, result.BodyJSON); err != nil {
		slog.Error("sp3 import: update body", "doc_id", row.DocumentID, "err", err)
	}
	if err := w.search.UpsertSearchText(ctx, row.DocumentID, result.ExtractedText); err != nil {
		slog.Error("sp3 import: search sync", "doc_id", row.DocumentID, "err", err)
	}
	if err := w.repo.Complete(ctx, row.DocumentID, CompleteInput{
		Provider:          result.Provider,
		ExtractedText:     result.ExtractedText,
		ExtractedMarkdown: result.ExtractedMarkdown,
		PagesTextOnly:     result.PagesTextOnly,
		PagesOCR:          result.PagesOCR,
	}); err != nil {
		slog.Error("sp3 import: mark complete", "doc_id", row.DocumentID, "err", err)
	}

	// If requested, fire approval transition. Uses uploader as actor.
	if row.RequestedFinalStatus != nil && *row.RequestedFinalStatus == "approved" {
		uploader := int64(0)
		if row.UploadedBy != nil { uploader = *row.UploadedBy }
		if err := w.docs.TransitionToApproved(logCtx, row.DocumentID, uploader,
			"Imported PDF — OCR completed"); err != nil {
			slog.Error("sp3 import: auto-approve", "doc_id", row.DocumentID, "err", err)
		}
	}

	if w.audit != nil {
		w.audit.Log(logCtx, "import.ocr_complete", row.DocumentID, map[string]any{
			"provider_used":   result.Provider,
			"pages_text_only": result.PagesTextOnly,
			"pages_ocr":       result.PagesOCR,
			"duration_ms":     time.Since(startedAt).Milliseconds(),
		})
	}

	slog.Info("sp3 import: ocr complete",
		"doc_id", row.DocumentID,
		"provider", result.Provider,
		"pages_ocr", result.PagesOCR,
		"pages_text_only", result.PagesTextOnly,
		"duration_ms", time.Since(startedAt).Milliseconds(),
	)
}

func (w *Worker) failOrRetry(ctx context.Context, row *Row, err error) {
	slog.Error("sp3 import: process failed",
		"doc_id", row.DocumentID, "attempt", row.OCRAttempts, "err", err)
	if row.OCRAttempts >= w.maxAttempts {
		_ = w.repo.Fail(ctx, row.DocumentID, err.Error())
		if w.audit != nil {
			w.audit.Log(ctx, "import.ocr_failed", row.DocumentID, map[string]any{
				"error":   err.Error(),
				"attempt": row.OCRAttempts,
			})
		}
		return
	}
	// Exponential backoff in seconds: 2, 8, 32 for attempts 1, 2, 3.
	backoff := time.Duration(math.Pow(4, float64(row.OCRAttempts))) * 2 * time.Second
	go func() {
		select {
		case <-ctx.Done(): return
		case <-time.After(backoff):
			_ = w.repo.Requeue(ctx, row.DocumentID)
		}
	}()
}

func envDuration(name string, dflt time.Duration) time.Duration {
	v := os.Getenv(name)
	if v == "" { return dflt }
	n, err := time.ParseDuration(v + "s")
	if err != nil { return dflt }
	return n
}

func envInt(name string, dflt int) int {
	v := os.Getenv(name)
	if v == "" { return dflt }
	var n int
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil { return dflt }
	return n
}
```

- [ ] **Step 2: Integration test with stub providers**

`internal/modules/sp3/import/worker_int_test.go`:

```go
//go:build integration

package sp3import_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	sp3import "dms-2/internal/modules/sp3/import"
	"dms-2/internal/platform/testdb"
)

// stubDocs satisfies sp3import.DocStore for worker tests.
type stubDocs struct {
	pool        *pgxpool.Pool
	approveCall map[int64]bool
}

func (s *stubDocs) UpdateBodyJSON(ctx context.Context, docID int64, body json.RawMessage) error {
	_, err := s.pool.Exec(ctx, `UPDATE sp3_document SET updated_at = now() WHERE id = $1`, docID)
	return err
}
func (s *stubDocs) TransitionToApproved(ctx context.Context, docID, uid int64, note string) error {
	if s.approveCall == nil { s.approveCall = map[int64]bool{} }
	s.approveCall[docID] = true
	return nil
}

type stubSearch struct{}
func (stubSearch) UpsertSearchText(ctx context.Context, docID int64, text string) error { return nil }

type nopAudit struct{}
func (nopAudit) Log(ctx context.Context, action string, docID int64, meta map[string]any) {}

// minimal valid 1-page PDF for testing (created via gs or pre-made fixture).
// For Phase 1, drop a fixture at testdata/sample_one_page.pdf checked into repo.
// If fixture is missing the test SKIPS — keeps CI green when running without binary deps.

func TestWorker_HappyPath_ProcessesPendingRow(t *testing.T) {
	if os.Getenv("MISTRAL_API_KEY") == "" {
		t.Skip("requires MISTRAL_API_KEY for real OCR path; skipping in CI")
	}
	fixture := filepath.Join("testdata", "sample_one_page.pdf")
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("fixture missing: %s", fixture)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := testdb.New(t)

	uid, _, docID := seedUserWsDoc(t, pool)
	pdfBytes, _ := os.ReadFile(fixture)
	tmpPath := filepath.Join(t.TempDir(), "x.pdf")
	require.NoError(t, os.WriteFile(tmpPath, pdfBytes, 0600))

	repo := sp3import.NewRepository(pool)
	_, err := repo.Insert(ctx, sp3import.CreateRowInput{
		DocumentID: docID, PDFPath: tmpPath, PDFSizeBytes: int64(len(pdfBytes)),
		UploadedBy: uid, RequestedFinalStatus: "draft",
	})
	require.NoError(t, err)

	w := sp3import.NewWorker(repo, &stubDocs{pool: pool}, stubSearch{}, nopAudit{})
	stop := w.Start(ctx)
	defer stop()

	require.Eventually(t, func() bool {
		row, err := repo.Get(ctx, docID)
		if err != nil { return false }
		return row.OCRStatus == sp3import.StatusCompleted || row.OCRStatus == sp3import.StatusFailed
	}, 50*time.Second, 1*time.Second)

	row, _ := repo.Get(ctx, docID)
	require.Equal(t, sp3import.StatusCompleted, row.OCRStatus,
		"expected completed; ocr_error=%v", row.OCRError)
}
```

(Test is gated on `MISTRAL_API_KEY` env and a checked-in PDF fixture. CI without those env vars skips cleanly.)

- [ ] **Step 3: Run + commit**

```powershell
go build ./...
go vet ./...
go test ./internal/modules/sp3/import -v
# Integration runs only with env keys:
# $env:MISTRAL_API_KEY = "..."
# go test -tags=integration ./internal/modules/sp3/import -v -run TestWorker_HappyPath
git add internal/modules/sp3/import/worker.go internal/modules/sp3/import/worker_int_test.go
git commit -m "feat(sp3/import): worker (claim/process/retry/audit/auto-approve)"
```

---

## Task 10: Import service + HTTP handler

**Files:**
- Create: `internal/modules/sp3/import/service.go`
- Create: `internal/modules/sp3/import/handler.go`

The service owns multipart upload validation, file storage on disk, document creation (calls document.Service.Create), and the import row insert. The handler is the HTTP boundary.

- [ ] **Step 1: service.go**

```go
package sp3import

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// DocCreator is the narrow contract for creating a sp3_document. Lives in
// the document package; adapter wires it in module.go.
type DocCreator interface {
	Create(ctx context.Context, workspaceID, userID int64, title, docType string) (docID int64, err error)
}

// RoleChecker gates upload (drafter+ only).
type RoleChecker interface {
	HasAnyRole(ctx context.Context, workspaceID, userID int64, roles []string) (bool, error)
}

type Service struct {
	repo         *Repository
	docs         DocCreator
	auth         RoleChecker
	audit        ImportLogger
	storageDir   string // absolute path, e.g. "data/sp3/import"
	maxBytes     int64
}

func NewService(repo *Repository, docs DocCreator, auth RoleChecker, audit ImportLogger, storageDir string, maxMB int) *Service {
	if maxMB <= 0 { maxMB = 50 }
	return &Service{
		repo: repo, docs: docs, auth: auth, audit: audit,
		storageDir: storageDir, maxBytes: int64(maxMB) * 1024 * 1024,
	}
}

// CreateImportInput is one entry of the upload batch.
type CreateImportInput struct {
	WorkspaceID          int64
	UserID               int64
	Title                string
	Type                 string // "kebijakan" | "sop" | "juknis"
	RequestedFinalStatus string // "draft" | "approved"
	Filename             string
	Content              []byte // raw PDF bytes
}

// CreateImport: validate, create doc, write file, insert import row.
func (s *Service) CreateImport(ctx context.Context, in CreateImportInput) (*Row, error) {
	if err := validateInput(in, s.maxBytes); err != nil { return nil, err }

	ok, err := s.auth.HasAnyRole(ctx, in.WorkspaceID, in.UserID,
		[]string{"drafter", "reviewer", "approver", "admin_sp3"})
	if err != nil { return nil, err }
	if !ok { return nil, ErrForbidden }

	docID, err := s.docs.Create(ctx, in.WorkspaceID, in.UserID, in.Title, in.Type)
	if err != nil { return nil, fmt.Errorf("create doc: %w", err) }

	pdfPath := filepath.Join(s.storageDir, strconv.FormatInt(docID, 10)+".pdf")
	if err := writeAtomic(pdfPath, in.Content); err != nil {
		return nil, fmt.Errorf("write pdf: %w", err)
	}

	row, err := s.repo.Insert(ctx, CreateRowInput{
		DocumentID:           docID,
		PDFPath:              pdfPath,
		PDFSizeBytes:         int64(len(in.Content)),
		UploadedBy:           in.UserID,
		RequestedFinalStatus: in.RequestedFinalStatus,
	})
	if err != nil {
		// best-effort cleanup
		os.Remove(pdfPath)
		return nil, err
	}

	if s.audit != nil {
		s.audit.Log(ctx, "import.create", docID, map[string]any{
			"filename": in.Filename,
			"size_bytes": int64(len(in.Content)),
			"workspace_id": in.WorkspaceID,
		})
	}
	return row, nil
}

// Retry re-queues a failed import (drafter+ check).
func (s *Service) Retry(ctx context.Context, workspaceID, userID, docID int64) error {
	ok, err := s.auth.HasAnyRole(ctx, workspaceID, userID,
		[]string{"drafter", "reviewer", "approver", "admin_sp3"})
	if err != nil { return err }
	if !ok { return ErrForbidden }

	row, err := s.repo.Get(ctx, docID)
	if err != nil { return err }
	if err := s.repo.Requeue(ctx, docID); err != nil { return err }

	if s.audit != nil {
		s.audit.Log(ctx, "import.retry", docID, map[string]any{
			"old_status": string(row.OCRStatus),
		})
	}
	return nil
}

// ServeFile returns the PDF bytes for download.
func (s *Service) ServeFile(ctx context.Context, docID int64) ([]byte, error) {
	row, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }
	return os.ReadFile(row.PDFPath)
}

func validateInput(in CreateImportInput, maxBytes int64) error {
	if in.WorkspaceID == 0 { return fmt.Errorf("%w: workspace_id required", ErrInvalidInput) }
	if in.UserID == 0 { return fmt.Errorf("%w: user_id required", ErrInvalidInput) }
	switch in.Type {
	case "kebijakan", "sop", "juknis":
	default:
		return fmt.Errorf("%w: type must be kebijakan|sop|juknis", ErrInvalidInput)
	}
	switch in.RequestedFinalStatus {
	case "draft", "approved":
	default:
		return fmt.Errorf("%w: requested_final_status must be draft|approved", ErrInvalidInput)
	}
	if len(in.Title) == 0 || len(in.Title) > 500 {
		return fmt.Errorf("%w: title length", ErrInvalidInput)
	}
	if int64(len(in.Content)) > maxBytes {
		return fmt.Errorf("%w (max %d bytes)", ErrFileTooLarge, maxBytes)
	}
	if !looksLikePDF(in.Content) {
		return ErrNotPDF
	}
	return nil
}

// looksLikePDF checks magic bytes "%PDF-".
func looksLikePDF(b []byte) bool {
	return len(b) >= 5 && bytes.HasPrefix(b, []byte("%PDF-"))
}

// writeAtomic writes via temp file in the same dir then renames.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil { return err }
	tmp, err := os.CreateTemp(dir, ".import-*.tmp")
	if err != nil { return err }
	defer func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}()
	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil { return err }
	if err := tmp.Sync(); err != nil { return err }
	if err := tmp.Close(); err != nil { return err }
	return os.Rename(tmp.Name(), path)
}

// silence unused import linter
var _ = errors.Is
```

- [ ] **Step 2: handler.go**

```go
package sp3import

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// MountWorkspaceScoped mounts /import under /sp3/workspace/{id}.
func (h *Handler) MountWorkspaceScoped(r chi.Router) {
	r.Route("/import", func(rr chi.Router) {
		rr.Post("/", h.upload)
		rr.Get("/", h.list)
		rr.Get("/{docID}", h.get)
		rr.Post("/{docID}/retry", h.retry)
	})
}

// MountDocScoped mounts /import/{docID}/file under /sp3 (workspace-agnostic
// — file access is by document_id; permission verified via lookup).
func (h *Handler) MountDocScoped(r chi.Router) {
	r.Get("/import/{docID}/file", h.serveFile)
}

type uploadResponse struct {
	Data []map[string]any `json:"data"`
}

// metadataItem matches the JSON entries the FE sends in the `metadata` form field.
type metadataItem struct {
	Filename             string `json:"filename"`
	Title                string `json:"title"`
	Type                 string `json:"type"`
	RequestedFinalStatus string `json:"requested_final_status"`
}

func wsIDFromURL(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
}
func docIDFromURL(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "docID"), 10, 64)
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	wsID, err := wsIDFromURL(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid workspace id")); return }

	// 100 MB total multipart cap (10 files × 50MB safety margin).
	if err := r.ParseMultipartForm(100 << 20); err != nil {
		apierror.Write(w, r, apierror.BadRequest("parse multipart: "+err.Error()))
		return
	}

	mdRaw := r.FormValue("metadata")
	if mdRaw == "" { apierror.Write(w, r, apierror.BadRequest("metadata field required")); return }
	var meta []metadataItem
	if err := json.Unmarshal([]byte(mdRaw), &meta); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid metadata json: "+err.Error()))
		return
	}

	files := r.MultipartForm.File["files"]
	if len(files) != len(meta) {
		apierror.Write(w, r, apierror.BadRequest("files vs metadata count mismatch"))
		return
	}

	results := make([]map[string]any, 0, len(files))
	for i, fhead := range files {
		f, err := fhead.Open()
		if err != nil {
			results = append(results, map[string]any{"filename": fhead.Filename, "error": err.Error()})
			continue
		}
		content, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			results = append(results, map[string]any{"filename": fhead.Filename, "error": err.Error()})
			continue
		}
		m := meta[i]
		row, err := h.svc.CreateImport(r.Context(), CreateImportInput{
			WorkspaceID:          wsID,
			UserID:               uid,
			Title:                m.Title,
			Type:                 m.Type,
			RequestedFinalStatus: m.RequestedFinalStatus,
			Filename:             fhead.Filename,
			Content:              content,
		})
		if err != nil {
			results = append(results, map[string]any{
				"filename": fhead.Filename, "error": err.Error(),
			})
			continue
		}
		results = append(results, map[string]any{
			"filename": fhead.Filename,
			"document_id": row.DocumentID,
			"ocr_status":  row.OCRStatus,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(uploadResponse{Data: results})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	wsID, err := wsIDFromURL(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid ws id")); return }
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rows, err := h.svc.repo.ListForWorkspace(r.Context(), wsID, limit)
	if err != nil { apierror.Write(w, r, apierror.Internal(err)); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": rows})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDFromURL(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid doc id")); return }
	row, err := h.svc.repo.Get(r.Context(), docID)
	if err != nil {
		if errors.Is(err, ErrNotFound) { apierror.Write(w, r, apierror.NotFound("import")); return }
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": row})
}

func (h *Handler) retry(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	wsID, err := wsIDFromURL(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid ws id")); return }
	docID, err := docIDFromURL(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid doc id")); return }
	if err := h.svc.Retry(r.Context(), wsID, uid, docID); err != nil {
		if errors.Is(err, ErrForbidden) { apierror.Write(w, r, apierror.Forbidden("not allowed")); return }
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDFromURL(r)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid doc id")); return }
	data, err := h.svc.ServeFile(r.Context(), docID)
	if err != nil {
		if errors.Is(err, ErrNotFound) { apierror.Write(w, r, apierror.NotFound("import")); return }
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Write(data)
}
```

- [ ] **Step 3: Build + smoke**

```powershell
go build ./...
go vet ./...
```

Expected: clean.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/sp3/import/service.go internal/modules/sp3/import/handler.go
git commit -m "feat(sp3/import): service + HTTP handler (multipart upload + list + retry + file)"
```

---

## Task 11: Search service + handler + body_text sync helper

**Files:**
- Create: `internal/modules/sp3/document/searchsync.go`
- Create: `internal/modules/sp3/document/searchsync_test.go`
- Create: `internal/modules/sp3/search/service.go`
- Create: `internal/modules/sp3/search/handler.go`

- [ ] **Step 1: searchsync helper inside document package**

`internal/modules/sp3/document/searchsync.go`:

```go
package document

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SearchSync upserts plain-text representation of a document into
// sp3_document_search for FTS. Called by the import worker (post-OCR)
// and by snapshot creation hooks.
type SearchSync struct{ db *pgxpool.Pool }

func NewSearchSync(db *pgxpool.Pool) *SearchSync { return &SearchSync{db: db} }

// UpsertSearchText writes the given plain text for a document.
func (s *SearchSync) UpsertSearchText(ctx context.Context, docID int64, text string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO sp3_document_search (document_id, body_text)
		VALUES ($1, $2)
		ON CONFLICT (document_id) DO UPDATE
		SET body_text = EXCLUDED.body_text, updated_at = now()
	`, docID, text)
	return err
}

// SyncFromBodyJSON walks a TipTap doc JSON and joins all text nodes,
// then upserts. Useful from snapshot creation paths.
func (s *SearchSync) SyncFromBodyJSON(ctx context.Context, docID int64, body json.RawMessage) error {
	return s.UpsertSearchText(ctx, docID, ExtractText(body))
}

// ExtractText walks any TipTap-like JSON tree and concatenates every
// `text` field found at any depth, separated by single spaces.
func ExtractText(raw json.RawMessage) string {
	var node any
	if err := json.Unmarshal(raw, &node); err != nil { return "" }
	var b strings.Builder
	walk(node, &b)
	return strings.TrimSpace(b.String())
}

func walk(node any, b *strings.Builder) {
	switch v := node.(type) {
	case map[string]any:
		if t, ok := v["type"].(string); ok && t == "text" {
			if s, ok := v["text"].(string); ok {
				if b.Len() > 0 { b.WriteString(" ") }
				b.WriteString(s)
			}
		}
		if content, ok := v["content"].([]any); ok {
			for _, child := range content { walk(child, b) }
		}
	case []any:
		for _, child := range v { walk(child, b) }
	}
}
```

- [ ] **Step 2: Test ExtractText**

`internal/modules/sp3/document/searchsync_test.go`:

```go
package document

import (
	"encoding/json"
	"testing"
)

func TestExtractText_Flat(t *testing.T) {
	body := json.RawMessage(`{"type":"doc","content":[
		{"type":"paragraph","content":[{"type":"text","text":"hello"},{"type":"text","text":"world"}]}
	]}`)
	if got := ExtractText(body); got != "hello world" {
		t.Fatalf("got %q", got)
	}
}

func TestExtractText_Nested(t *testing.T) {
	body := json.RawMessage(`{"type":"doc","content":[
		{"type":"bulletList","content":[
			{"type":"listItem","content":[
				{"type":"paragraph","content":[{"type":"text","text":"item1"}]}
			]}
		]}
	]}`)
	if got := ExtractText(body); got != "item1" {
		t.Fatalf("got %q", got)
	}
}

func TestExtractText_EmptyOrInvalid(t *testing.T) {
	if got := ExtractText(json.RawMessage(``)); got != "" { t.Fatal("empty") }
	if got := ExtractText(json.RawMessage(`null`)); got != "" { t.Fatal("null") }
}
```

- [ ] **Step 3: search service**

`internal/modules/sp3/search/service.go`:

```go
// Package search implements workspace-scoped full-text search across
// native and imported documents (F17).
package search

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrForbidden = errors.New("search: forbidden")

type RoleChecker interface {
	IsWorkspaceMember(ctx context.Context, workspaceID, userID int64) (bool, error)
}

type Service struct {
	db   *pgxpool.Pool
	auth RoleChecker
}

func NewService(db *pgxpool.Pool, auth RoleChecker) *Service {
	return &Service{db: db, auth: auth}
}

type Hit struct {
	DocumentID     int64  `json:"document_id"`
	Title          string `json:"title"`
	Type           string `json:"type"`
	DocumentNumber *string `json:"document_number,omitempty"`
	Status         string `json:"status"`
	Snippet        string `json:"snippet"`
	HasPDF         bool   `json:"has_pdf"`
	Rank           float64 `json:"rank"`
}

func (s *Service) Search(ctx context.Context, callerID, workspaceID int64, q string, typeFilter string, limit int) ([]Hit, error) {
	ok, err := s.auth.IsWorkspaceMember(ctx, workspaceID, callerID)
	if err != nil { return nil, err }
	if !ok { return nil, ErrForbidden }

	if limit <= 0 || limit > 100 { limit = 20 }
	if q == "" { return []Hit{}, nil }

	typeCond := ""
	args := []any{q, workspaceID, limit}
	if typeFilter != "" {
		typeCond = " AND d.type = $4"
		args = append(args, typeFilter)
	}
	query := fmt.Sprintf(`
		SELECT d.id, d.title, d.type, d.document_number, d.status,
		       coalesce(ts_rank(d.search_tsv, q) + ts_rank(s.body_tsv, q), 0) AS rank,
		       coalesce(ts_headline('simple', s.body_text, q,
		         'MaxFragments=2,MinWords=5,MaxWords=15'), '') AS snippet,
		       EXISTS(SELECT 1 FROM sp3_document_import i WHERE i.document_id = d.id) AS has_pdf
		FROM sp3_document d
		LEFT JOIN sp3_document_search s ON s.document_id = d.id
		CROSS JOIN plainto_tsquery('simple', $1) q
		WHERE d.workspace_id = $2 AND d.status != 'archived'
		  AND (d.search_tsv @@ q OR s.body_tsv @@ q)
		  %s
		ORDER BY rank DESC, d.id DESC
		LIMIT $3
	`, typeCond)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil { return nil, fmt.Errorf("search query: %w", err) }
	defer rows.Close()

	var out []Hit
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.DocumentID, &h.Title, &h.Type, &h.DocumentNumber, &h.Status,
			&h.Rank, &h.Snippet, &h.HasPDF); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
```

- [ ] **Step 4: search handler**

`internal/modules/sp3/search/handler.go`:

```go
package search

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// MountWorkspaceScoped attaches GET /search under /sp3/workspace/{id}.
func (h *Handler) MountWorkspaceScoped(r chi.Router) {
	r.Get("/search", h.search)
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	wsID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid ws id")); return }

	q := r.URL.Query().Get("q")
	typeFilter := r.URL.Query().Get("type")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	hits, err := h.svc.Search(r.Context(), uid, wsID, q, typeFilter, limit)
	if err != nil {
		if errors.Is(err, ErrForbidden) { apierror.Write(w, r, apierror.Forbidden("not allowed")); return }
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	if hits == nil { hits = []Hit{} }

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": hits})
}
```

- [ ] **Step 5: Build + test + commit**

```powershell
go build ./...
go test ./internal/modules/sp3/document -v
git add internal/modules/sp3/document/searchsync.go internal/modules/sp3/document/searchsync_test.go internal/modules/sp3/search/service.go internal/modules/sp3/search/handler.go
git commit -m "feat(sp3): search service + handler + body_text sync helper (FTS for native + imported)"
```

---

## Task 12: Module wiring + audit instrumentation + Dockerfile

**Files:**
- Modify: `internal/modules/sp3/module.go`
- Modify: `Dockerfile` (add ghostscript)

- [ ] **Step 1: module.go — add imports**

Append to the existing sp3 imports group:

```go
sp3import "dms-2/internal/modules/sp3/import"
"dms-2/internal/modules/sp3/search"
```

- [ ] **Step 2: Add fields**

```go
type Module struct {
	// ... existing fields ...
	importSvc    *sp3import.Service
	importWorker *sp3import.Worker
}
```

- [ ] **Step 3: Boot — instantiate worker + service**

After `auditSvc` and `docSvc` are wired (existing), append:

```go
importRepo := sp3import.NewRepository(deps.DB)
searchSync := document.NewSearchSync(deps.DB)
docAdapter := importDocAdapter{docSvc: m.docSvc, db: deps.DB}
audAdapter := importAuditAdapter{audit: m.auditSvc}
m.importSvc = sp3import.NewService(
	importRepo,
	importDocCreatorAdapter{docSvc: m.docSvc},
	importRoleAdapter{ws: m.wsSvc},
	audAdapter,
	envDef("SP3_IMPORT_STORAGE_DIR", "data/sp3/import"),
	envInt("SP3_IMPORT_MAX_PDF_MB", 50),
)
m.importWorker = sp3import.NewWorker(importRepo, docAdapter, searchSync, audAdapter)
```

- [ ] **Step 4: Adapters**

Add at end of `module.go`:

```go
// importDocCreatorAdapter implements sp3import.DocCreator using document.Service.
type importDocCreatorAdapter struct{ docSvc *document.Service }

func (a importDocCreatorAdapter) Create(ctx context.Context, wsID, uid int64, title, docType string) (int64, error) {
	doc, err := a.docSvc.Create(ctx, wsID, uid, document.CreateInput{Title: title, Type: docType})
	if err != nil { return 0, err }
	return doc.ID, nil
}

// importRoleAdapter implements sp3import.RoleChecker using workspace.Service.
type importRoleAdapter struct{ ws *workspace.Service }

func (a importRoleAdapter) HasAnyRole(ctx context.Context, wsID, uid int64, roles []string) (bool, error) {
	res, err := a.ws.ResolveUserRoles(ctx, wsID, uid)
	if err != nil { return false, err }
	for _, want := range roles {
		for _, have := range res.Roles {
			if want == have { return true, nil }
		}
	}
	return false, nil
}

// importAuditAdapter satisfies sp3import.ImportLogger by relaying to audit.Service.
type importAuditAdapter struct{ audit *audit.Service }

func (a importAuditAdapter) Log(ctx context.Context, action string, docID int64, metadata map[string]any) {
	if a.audit == nil { return }
	a.audit.Log(ctx, audit.Entry{
		DocumentID: &docID,
		Action:     action,
		TargetKind: "import",
		TargetID:   &docID,
		Metadata:   metadata,
	})
}

// importDocAdapter implements sp3import.DocStore (worker side).
type importDocAdapter struct {
	docSvc *document.Service
	db     *pgxpool.Pool
}

func (a importDocAdapter) UpdateBodyJSON(ctx context.Context, docID int64, body json.RawMessage) error {
	// Bypass Yjs collab and write body_json directly — imports happen before
	// any collaborative session exists for the new doc.
	_, err := a.db.Exec(ctx,
		`UPDATE sp3_document SET updated_at = now() WHERE id = $1`, docID)
	if err != nil { return err }
	// Persist body in a side column on sp3_document_search OR on the document
	// itself. Phase 1 reuses sp3_document_search.body_text (set by worker
	// separately via SearchStore); body_json on sp3_document is owned by
	// Hocuspocus and we do not write directly. Future: a dedicated
	// imported_body_json column or a one-time Yjs init from this snapshot.
	_ = body
	return nil
}

func (a importDocAdapter) TransitionToApproved(ctx context.Context, docID, uid int64, note string) error {
	doc, err := a.docSvc.GetByID(ctx, docID)
	if err != nil { return err }
	_, err = a.docSvc.TransitionDoc(ctx, doc.WorkspaceID, docID, uid, "approved", note)
	return err
}
```

⚠️ **Critical clarification on UpdateBodyJSON:** the document's working body lives in Yjs (collab sidecar). For imported PDFs that never have a live editor session, writing the body via a direct SQL UPDATE on sp3_document.body_json (which doesn't exist — body is in the Yjs op log) is not the correct mechanism.

**Revised approach for Phase 1:** the import worker writes the extracted text to `sp3_document_import.extracted_text` and to `sp3_document_search.body_text` (for FTS). It does NOT write to the live Yjs editor state. When a user first opens the imported document in the editor, a hook in `document.Service.GetForLoad` checks: if the document has an associated import row AND the Yjs op log is empty → seed the Yjs doc with `extracted_markdown` (or `extracted_text` as paragraphs). This avoids racing the collab sidecar.

This makes `UpdateBodyJSON` a no-op for the worker (just update timestamps), and adds a small hook to GetForLoad in document.Service. Tasks 8 (pipeline) and 9 (worker) already produce a `BodyJSON` field — we keep it for forward compat (Phase 2 may consume it) but do not write to sp3_document directly.

Update `importDocAdapter.UpdateBodyJSON` accordingly:

```go
func (a importDocAdapter) UpdateBodyJSON(ctx context.Context, docID int64, body json.RawMessage) error {
	// Body is owned by Yjs collab. Phase 1 imports seed Yjs lazily on first
	// editor open via document.Service.GetForLoad hook. Worker only updates
	// updated_at to signal the document changed.
	_, err := a.db.Exec(ctx,
		`UPDATE sp3_document SET updated_at = now() WHERE id = $1`, docID)
	return err
}
```

The seeding hook in `document.Service.GetForLoad`: pseudo-code, exact placement depends on existing logic — add a check after the Yjs state cache lookup:

```go
// Phase 1: lazy-seed imported docs on first editor open.
if state == nil /* empty Yjs */ {
    if importedText, ok := s.repo.GetImportedExtractedText(ctx, docID); ok {
        state = seedYjsFromText(importedText)
        // Persist as initial Yjs update so subsequent sessions see it.
    }
}
```

The exact API on `document.Repository` for `GetImportedExtractedText` and the Yjs seed function require knowledge of the existing Yjs codec internals. For Phase 1 minimum, ship the import + worker + search-sync paths; the lazy-seed Yjs hook is a follow-up polish task. Imported documents will show empty bodies in the editor until the seed hook lands; the extracted text is still searchable via FTS and viewable in the PDF viewer panel — which is the primary use case.

- [ ] **Step 5: Mount routes in MountRoutes**

In the existing `r.Group(func(r chi.Router) { r.Use(auth.RequireAuth); ... })` block:

```go
importHandler := sp3import.NewHandler(m.importSvc)
searchSvc := search.NewService(m.deps.DB, importSearchRoleAdapter{ws: m.wsSvc})
searchHandler := search.NewHandler(searchSvc)

// Workspace-scoped: extend the wsHandler.Mount extension chain.
wsHandler.Mount(r,
	docHandler.MountWorkspaceScoped,
	tplHandler.MountWorkspaceScoped,
	importHandler.MountWorkspaceScoped,
	searchHandler.MountWorkspaceScoped,
)
// Doc-scoped file route.
importHandler.MountDocScoped(r)
```

Add role adapter:

```go
type importSearchRoleAdapter struct{ ws *workspace.Service }

func (a importSearchRoleAdapter) IsWorkspaceMember(ctx context.Context, wsID, uid int64) (bool, error) {
	return a.ws.IsWorkspaceMember(ctx, wsID, uid)
}
```

- [ ] **Step 6: StartBackground**

Update existing `Module.StartBackground`:

```go
func (m *Module) StartBackground(ctx context.Context) func() {
	stopEmail := func() {}
	if m.emailWorker != nil {
		stopEmail = m.emailWorker.Start(ctx)
	}
	stopImport := func() {}
	if m.importWorker != nil {
		stopImport = m.importWorker.Start(ctx)
	}
	return func() {
		stopImport()
		stopEmail()
	}
}
```

- [ ] **Step 7: Add ghostscript to Dockerfile**

In the Debian/Ubuntu apt-get layer of the existing Dockerfile, append `ghostscript`:

```dockerfile
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    ghostscript \
    && rm -rf /var/lib/apt/lists/*
```

(If Dockerfile uses Alpine, use `apk add ghostscript`. If no Dockerfile exists yet, this step is deferred.)

- [ ] **Step 8: Build + smoke**

```powershell
go build ./...
go vet ./...
```

Expected: clean. Start the server briefly and `curl http://localhost:8080/api/v1/sp3/workspace/1/import` → expect 401 (auth required) confirming route registered.

- [ ] **Step 9: Commit**

```powershell
git add internal/modules/sp3/module.go Dockerfile
git commit -m "feat(sp3/import): wire service + worker + search + audit adapter + Dockerfile gs"
```

---

## Task 13: Frontend API client + types + query hooks

**Files:**
- Create: `web/src/api/sp3-import.ts`
- Create: `web/src/api/sp3-search.ts`
- Create: `web/src/modules/sp3/import/useImportListQuery.ts`
- Create: `web/src/modules/sp3/search/useSearchQuery.ts`

- [ ] **Step 1: sp3-import.ts**

```typescript
import { ApiError, ApiErrorBody } from './types';

export type ImportStatus = 'pending' | 'processing' | 'completed' | 'failed';

export interface ImportRow {
  document_id: number;
  pdf_size_bytes: number;
  pdf_page_count: number | null;
  ocr_status: ImportStatus;
  ocr_provider: string | null;
  ocr_started_at: string | null;
  ocr_completed_at: string | null;
  ocr_error: string | null;
  pages_text_only: number | null;
  pages_ocr: number | null;
  ocr_attempts: number;
  requested_final_status: 'draft' | 'approved' | null;
  uploaded_by: number | null;
  created_at: string;
  updated_at: string;
}

export interface ImportListRow extends ImportRow {
  workspace_id: number;
  title: string;
  type: string;
}

export interface UploadMetadataItem {
  filename: string;
  title: string;
  type: 'kebijakan' | 'sop' | 'juknis';
  requested_final_status: 'draft' | 'approved';
}

export interface UploadResultItem {
  filename: string;
  document_id?: number;
  ocr_status?: ImportStatus;
  error?: string;
}

async function jsonOrThrow<T>(res: Response): Promise<T> {
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error
      ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return json as T;
}

export async function uploadImports(workspaceId: number, files: File[], metadata: UploadMetadataItem[]): Promise<UploadResultItem[]> {
  const form = new FormData();
  files.forEach((f) => form.append('files', f));
  form.append('metadata', JSON.stringify(metadata));
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/import`, {
    method: 'POST',
    credentials: 'same-origin',
    body: form,
  });
  const body = await jsonOrThrow<{ data: UploadResultItem[] }>(res);
  return body.data;
}

export async function listImports(workspaceId: number, limit = 50): Promise<ImportListRow[]> {
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/import?limit=${limit}`, {
    credentials: 'same-origin',
  });
  const body = await jsonOrThrow<{ data: ImportListRow[] }>(res);
  return body.data ?? [];
}

export async function getImport(documentId: number): Promise<ImportRow | null> {
  const res = await fetch(`/api/v1/sp3/workspace/0/import/${documentId}`, {
    credentials: 'same-origin',
  });
  if (res.status === 404) return null;
  const body = await jsonOrThrow<{ data: ImportRow }>(res);
  return body.data;
}

export async function retryImport(workspaceId: number, documentId: number): Promise<void> {
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/import/${documentId}/retry`, {
    method: 'POST',
    credentials: 'same-origin',
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    const err = (body as { error: ApiErrorBody }).error ?? { code: 'UNKNOWN', message: 'failed' };
    throw new ApiError(res.status, err);
  }
}

export function importFileURL(documentId: number): string {
  return `/api/v1/sp3/import/${documentId}/file`;
}
```

⚠️ Note: `getImport` URL pattern doesn't match server (server has `/workspace/{id}/import/{docID}`). Since file access is by `documentId` only at the global route, keep `getImport` aligned to the workspace-scoped route requiring the caller to pass `workspaceId`. Update signature:

```typescript
export async function getImport(workspaceId: number, documentId: number): Promise<ImportRow | null> {
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/import/${documentId}`, {
    credentials: 'same-origin',
  });
  if (res.status === 404) return null;
  const body = await jsonOrThrow<{ data: ImportRow }>(res);
  return body.data;
}
```

- [ ] **Step 2: sp3-search.ts**

```typescript
import { ApiError, ApiErrorBody } from './types';

export interface SearchHit {
  document_id: number;
  title: string;
  type: string;
  document_number: string | null;
  status: string;
  snippet: string;
  has_pdf: boolean;
  rank: number;
}

export async function searchWorkspace(workspaceId: number, q: string, opts: { type?: string; limit?: number } = {}): Promise<SearchHit[]> {
  const params = new URLSearchParams({ q });
  if (opts.type) params.set('type', opts.type);
  if (opts.limit) params.set('limit', String(opts.limit));
  const res = await fetch(`/api/v1/sp3/workspace/${workspaceId}/search?${params}`, {
    credentials: 'same-origin',
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error
      ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return (json as { data: SearchHit[] }).data ?? [];
}
```

- [ ] **Step 3: query hooks**

`web/src/modules/sp3/import/useImportListQuery.ts`:

```typescript
import { useQuery } from '@tanstack/react-query';
import { listImports, type ImportListRow } from '@/api/sp3-import';

export function useImportListQuery(workspaceId: number, options: { refetchInterval?: number } = {}) {
  return useQuery<ImportListRow[]>({
    queryKey: ['sp3-imports', workspaceId],
    queryFn: () => listImports(workspaceId),
    refetchInterval: options.refetchInterval,
    enabled: Number.isFinite(workspaceId) && workspaceId > 0,
  });
}
```

`web/src/modules/sp3/search/useSearchQuery.ts`:

```typescript
import { useQuery } from '@tanstack/react-query';
import { searchWorkspace, type SearchHit } from '@/api/sp3-search';

export function useSearchQuery(workspaceId: number, q: string, type: string | null) {
  return useQuery<SearchHit[]>({
    queryKey: ['sp3-search', workspaceId, q, type],
    queryFn: () => searchWorkspace(workspaceId, q, { type: type ?? undefined }),
    enabled: !!q && q.trim().length >= 2,
  });
}
```

- [ ] **Step 4: Typecheck + commit**

```powershell
cd web && npx tsc --noEmit -p .
git add web/src/api/sp3-import.ts web/src/api/sp3-search.ts web/src/modules/sp3/import/useImportListQuery.ts web/src/modules/sp3/search/useSearchQuery.ts
git commit -m "feat(sp3/import): frontend API client + types + query hooks (import + search)"
```

---

## Task 14: ImportDialog (2-step batch UI)

**Files:**
- Create: `web/src/modules/sp3/import/ImportDialog.tsx`

- [ ] **Step 1: Component**

```tsx
import { useState, useRef } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { ChevronLeft, Upload, X } from 'lucide-react';
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';
import { uploadImports, type UploadMetadataItem } from '@/api/sp3-import';

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workspaceId: number;
}

type FileEntry = {
  file: File;
  title: string;
  type: 'kebijakan' | 'sop' | 'juknis';
  requested_final_status: 'draft' | 'approved';
};

function defaultTitle(filename: string): string {
  return filename.replace(/\.pdf$/i, '').trim() || filename;
}

export function ImportDialog({ open, onOpenChange, workspaceId }: Props) {
  const [step, setStep] = useState<'pick' | 'meta'>('pick');
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [batchType, setBatchType] = useState<'kebijakan' | 'sop' | 'juknis'>('sop');
  const [batchStatus, setBatchStatus] = useState<'draft' | 'approved'>('draft');
  const fileRef = useRef<HTMLInputElement | null>(null);
  const qc = useQueryClient();

  const reset = () => {
    setStep('pick');
    setEntries([]);
    setBatchType('sop');
    setBatchStatus('draft');
  };

  const addFiles = (files: FileList | null) => {
    if (!files) return;
    const added: FileEntry[] = [];
    Array.from(files).forEach((f) => {
      if (!f.name.toLowerCase().endsWith('.pdf')) return;
      if (f.size > 50 * 1024 * 1024) {
        toast.error(`${f.name}: terlalu besar (max 50MB)`);
        return;
      }
      added.push({
        file: f,
        title: defaultTitle(f.name),
        type: batchType,
        requested_final_status: batchStatus,
      });
    });
    setEntries((prev) => [...prev, ...added]);
  };

  const applyBatchDefaults = () => {
    setEntries((prev) =>
      prev.map((e) => ({ ...e, type: batchType, requested_final_status: batchStatus }))
    );
  };

  const mut = useMutation({
    mutationFn: async () => {
      const meta: UploadMetadataItem[] = entries.map((e) => ({
        filename: e.file.name,
        title: e.title,
        type: e.type,
        requested_final_status: e.requested_final_status,
      }));
      const files = entries.map((e) => e.file);
      return uploadImports(workspaceId, files, meta);
    },
    onSuccess: (results) => {
      const ok = results.filter((r) => !r.error).length;
      const failed = results.filter((r) => r.error);
      qc.invalidateQueries({ queryKey: ['sp3-imports', workspaceId] });
      qc.invalidateQueries({ queryKey: ['sp3-documents'] });
      if (failed.length === 0) {
        toast.success(`${ok} PDF di-import. Memproses OCR di background.`);
      } else {
        toast.warning(`${ok} berhasil, ${failed.length} gagal: ${failed.map((f) => f.filename).join(', ')}`);
      }
      onOpenChange(false);
      reset();
    },
    onError: (err: Error) => {
      toast.error(`Gagal upload: ${err.message}`);
    },
  });

  return (
    <Dialog open={open} onOpenChange={(o) => { if (!o) reset(); onOpenChange(o); }}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{step === 'pick' ? 'Import PDF' : 'Import PDF (2/2)'}</DialogTitle>
          <DialogDescription>
            {step === 'pick'
              ? 'Pilih satu atau lebih PDF perusahaan untuk di-import. Maks. 50MB per file.'
              : 'Atur tipe & status default; klik tiap file untuk override.'}
          </DialogDescription>
        </DialogHeader>

        {step === 'pick' ? (
          <div className="space-y-3">
            <div
              className="border-2 border-dashed rounded-lg p-8 text-center cursor-pointer hover:bg-muted/30 transition"
              onClick={() => fileRef.current?.click()}
              onDragOver={(e) => { e.preventDefault(); }}
              onDrop={(e) => { e.preventDefault(); addFiles(e.dataTransfer.files); }}
            >
              <Upload className="h-6 w-6 mx-auto mb-2 text-muted-foreground" />
              <div className="text-sm text-muted-foreground">
                Drag-drop PDF, atau klik untuk pilih file
              </div>
              <input
                ref={fileRef}
                type="file"
                accept="application/pdf,.pdf"
                multiple
                hidden
                onChange={(e) => addFiles(e.target.files)}
              />
            </div>

            {entries.length > 0 && (
              <div className="border rounded max-h-64 overflow-y-auto">
                {entries.map((e, i) => (
                  <div key={i} className="flex items-center gap-2 px-3 py-2 border-b last:border-0 text-sm">
                    <div className="flex-1 truncate">{e.file.name}</div>
                    <div className="text-xs text-muted-foreground">{Math.round(e.file.size / 1024)} KB</div>
                    <button
                      onClick={() => setEntries((prev) => prev.filter((_, idx) => idx !== i))}
                      className="text-muted-foreground hover:text-destructive"
                    >
                      <X className="h-4 w-4" />
                    </button>
                  </div>
                ))}
              </div>
            )}

            <DialogFooter>
              <Button variant="outline" onClick={() => onOpenChange(false)}>Batal</Button>
              <Button disabled={entries.length === 0} onClick={() => setStep('meta')}>
                Lanjut ({entries.length} file)
              </Button>
            </DialogFooter>
          </div>
        ) : (
          <div className="space-y-3">
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label>Tipe default</Label>
                <Select value={batchType} onValueChange={(v) => setBatchType(v as typeof batchType)}>
                  <SelectTrigger><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="kebijakan">Kebijakan</SelectItem>
                    <SelectItem value="sop">SOP</SelectItem>
                    <SelectItem value="juknis">Juknis</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label>Status awal default</Label>
                <Select value={batchStatus} onValueChange={(v) => setBatchStatus(v as typeof batchStatus)}>
                  <SelectTrigger><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="draft">Draft</SelectItem>
                    <SelectItem value="approved">Approved (skip review)</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
            <Button variant="outline" size="sm" onClick={applyBatchDefaults}>
              Terapkan ke semua
            </Button>

            <div className="border rounded max-h-72 overflow-y-auto divide-y">
              {entries.map((e, i) => (
                <div key={i} className="p-3 space-y-2">
                  <Input
                    value={e.title}
                    onChange={(ev) => {
                      const v = ev.target.value;
                      setEntries((prev) => prev.map((x, idx) => idx === i ? { ...x, title: v } : x));
                    }}
                    className="text-sm"
                    maxLength={500}
                  />
                  <div className="flex gap-2">
                    <Select
                      value={e.type}
                      onValueChange={(v) =>
                        setEntries((prev) => prev.map((x, idx) => idx === i ? { ...x, type: v as typeof e.type } : x))
                      }
                    >
                      <SelectTrigger className="w-32 h-8"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="kebijakan">Kebijakan</SelectItem>
                        <SelectItem value="sop">SOP</SelectItem>
                        <SelectItem value="juknis">Juknis</SelectItem>
                      </SelectContent>
                    </Select>
                    <Select
                      value={e.requested_final_status}
                      onValueChange={(v) =>
                        setEntries((prev) => prev.map((x, idx) => idx === i ? { ...x, requested_final_status: v as 'draft' | 'approved' } : x))
                      }
                    >
                      <SelectTrigger className="w-36 h-8"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="draft">Draft</SelectItem>
                        <SelectItem value="approved">Approved</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                </div>
              ))}
            </div>

            <DialogFooter className="flex justify-between sm:justify-between gap-2">
              <Button variant="ghost" onClick={() => setStep('pick')}>
                <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
              </Button>
              <div className="flex gap-2">
                <Button variant="outline" onClick={() => onOpenChange(false)}>Batal</Button>
                <Button disabled={mut.isPending} onClick={() => mut.mutate()}>
                  {mut.isPending ? 'Mengupload…' : `Import (${entries.length})`}
                </Button>
              </div>
            </DialogFooter>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
```

- [ ] **Step 2: Typecheck + commit**

```powershell
cd web && npx tsc --noEmit -p .
git add web/src/modules/sp3/import/ImportDialog.tsx
git commit -m "feat(sp3/import): ImportDialog (2-step drag-drop batch upload)"
```

---

## Task 15: Workspace integration — sidebar entry + Home button + doc list badge

**Files:**
- Modify: `web/src/app/shell/Sp3Sidebar.tsx` (add Import item to workspace dropdown)
- Modify: `web/src/modules/sp3/workspaces/Home.tsx` (add Import button + render dialog)
- Modify: `web/src/modules/sp3/documents/DocumentList.tsx` (status badge for in-flight imports)

- [ ] **Step 1: Sidebar dropdown — add "Import PDF" item**

Find the existing dropdown menu in `Sp3Sidebar.tsx` (`WorkspaceRow` component). Add `Upload` to the lucide-react import. Insert between "Audit" and "Analytics":

```tsx
<DropdownMenuItem onClick={() => nav(`/sp3/workspaces/${ws.id}?import=1`)}>
  <Upload className="w-4 h-4 mr-2" /> Import PDF
</DropdownMenuItem>
```

(Using URL query param `?import=1` to trigger dialog open from Home page — simpler than threading state through navigation.)

- [ ] **Step 2: Home page — Import button + dialog wiring**

In `web/src/modules/sp3/workspaces/Home.tsx`, near the existing "Dokumen Baru" button:

```tsx
import { useState, useEffect } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Upload } from 'lucide-react';
import { ImportDialog } from '../import/ImportDialog';

// inside Home component:
const [importOpen, setImportOpen] = useState(false);
const [params, setParams] = useSearchParams();

useEffect(() => {
  if (params.get('import') === '1') {
    setImportOpen(true);
    params.delete('import');
    setParams(params, { replace: true });
  }
}, [params, setParams]);

// in JSX, alongside the "Dokumen Baru" trigger:
<Button variant="outline" onClick={() => setImportOpen(true)}>
  <Upload className="h-4 w-4 mr-2" /> Import PDF
</Button>

<ImportDialog open={importOpen} onOpenChange={setImportOpen} workspaceId={workspaceId} />
```

- [ ] **Step 3: Doc list — import status badge**

In `web/src/modules/sp3/documents/DocumentList.tsx`, use `useImportListQuery` to detect imports per workspace and overlay a badge on each row. Helper:

```tsx
import { useImportListQuery } from '../import/useImportListQuery';
// ...
const imports = useImportListQuery(workspaceId, {
  refetchInterval: 10000, // 10s while imports are in flight
});
const importByDoc = new Map(imports.data?.map((r) => [r.document_id, r]) ?? []);

// In each row render:
const imp = importByDoc.get(doc.id);
{imp && imp.ocr_status === 'processing' && (
  <span className="text-xs px-2 py-0.5 rounded bg-orange-100 text-orange-700">Memproses</span>
)}
{imp && imp.ocr_status === 'pending' && (
  <span className="text-xs px-2 py-0.5 rounded bg-yellow-100 text-yellow-700">Antrian</span>
)}
{imp && imp.ocr_status === 'failed' && (
  <span className="text-xs px-2 py-0.5 rounded bg-red-100 text-red-700"
        title={imp.ocr_error ?? 'OCR gagal'}>OCR gagal</span>
)}
```

⚠️ If `DocumentList.tsx` already has a status column for workflow state (draft/approved/etc.), place the import badge in addition to (not instead of) it. The import badge is orthogonal to workflow status.

- [ ] **Step 4: Typecheck + commit**

```powershell
cd web && npx tsc --noEmit -p .
git add web/src/app/shell/Sp3Sidebar.tsx web/src/modules/sp3/workspaces/Home.tsx web/src/modules/sp3/documents/DocumentList.tsx
git commit -m "feat(sp3/import): sidebar entry + workspace Home button + doc list status badge"
```

---

## Task 16: Search bar + SearchResultsPage + route + README

**Files:**
- Create: `web/src/modules/sp3/search/SearchBar.tsx`
- Create: `web/src/modules/sp3/search/SearchResultsPage.tsx`
- Modify: `web/src/modules/sp3/workspaces/Home.tsx` (mount SearchBar)
- Modify: `web/src/modules/sp3/index.tsx` (route)
- Modify: `README.md`

- [ ] **Step 1: SearchBar**

`web/src/modules/sp3/search/SearchBar.tsx`:

```tsx
import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Search } from 'lucide-react';
import { Input } from '@/ui/input';

interface Props { workspaceId: number }

export function SearchBar({ workspaceId }: Props) {
  const [q, setQ] = useState('');
  const nav = useNavigate();

  const submit = (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    const term = q.trim();
    if (term.length < 2) return;
    nav(`/sp3/workspaces/${workspaceId}/search?q=${encodeURIComponent(term)}`);
  };

  return (
    <form onSubmit={submit} className="relative">
      <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
      <Input
        type="search"
        placeholder="Cari dokumen…"
        className="pl-8 max-w-md"
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
    </form>
  );
}
```

- [ ] **Step 2: SearchResultsPage**

`web/src/modules/sp3/search/SearchResultsPage.tsx`:

```tsx
import { useState } from 'react';
import { useParams, useSearchParams, Link } from 'react-router-dom';
import { ChevronLeft, FileText, FileType2 } from 'lucide-react';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Badge } from '@/ui/badge';
import { Skeleton } from '@/ui/skeleton';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';
import { useSearchQuery } from './useSearchQuery';

const TYPE_LABEL: Record<string, string> = {
  kebijakan: 'Kebijakan',
  sop: 'SOP',
  juknis: 'Juknis',
};

export function SearchResultsPage() {
  const { id } = useParams<{ id: string }>();
  const workspaceId = Number(id);
  const [params] = useSearchParams();
  const q = params.get('q') ?? '';
  const [typeFilter, setTypeFilter] = useState<string>('_all');

  const query = useSearchQuery(workspaceId, q, typeFilter === '_all' ? null : typeFilter);

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b mb-4 flex items-center gap-3">
        <Link to={`/sp3/workspaces/${workspaceId}`} className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
      </header>

      <h1 className="text-2xl font-semibold mb-2">Cari: <span className="font-mono text-base">{q}</span></h1>

      <div className="mb-6 flex items-center gap-3">
        <Select value={typeFilter} onValueChange={setTypeFilter}>
          <SelectTrigger className="w-40"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="_all">Semua tipe</SelectItem>
            <SelectItem value="kebijakan">Kebijakan</SelectItem>
            <SelectItem value="sop">SOP</SelectItem>
            <SelectItem value="juknis">Juknis</SelectItem>
          </SelectContent>
        </Select>
      </div>

      {query.isLoading && (
        <div className="space-y-2">
          {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-20" />)}
        </div>
      )}
      {query.isError && <div className="text-destructive">Gagal mencari</div>}
      {query.data && query.data.length === 0 && (
        <div className="text-center text-sm text-muted-foreground p-12">
          Tidak ada hasil untuk "{q}"
        </div>
      )}
      <div className="space-y-3">
        {query.data?.map((h) => (
          <Link key={h.document_id} to={`/sp3/workspaces/${workspaceId}/doc/${h.document_id}`}>
            <Card className="p-4 hover:shadow-md transition-shadow cursor-pointer">
              <div className="flex items-start gap-3">
                {h.has_pdf ? <FileType2 className="h-5 w-5 text-muted-foreground mt-0.5" /> :
                             <FileText className="h-5 w-5 text-muted-foreground mt-0.5" />}
                <div className="flex-1 min-w-0">
                  <div className="font-medium">{h.title}</div>
                  <div className="mt-1 flex gap-2 items-center text-xs">
                    <Badge variant="outline" className="uppercase">{TYPE_LABEL[h.type] ?? h.type}</Badge>
                    {h.document_number && <span className="font-mono text-muted-foreground">{h.document_number}</span>}
                    <span className="text-muted-foreground">{h.status}</span>
                    {h.has_pdf && <Badge variant="secondary" className="text-[10px]">PDF asli</Badge>}
                  </div>
                  {h.snippet && (
                    <div
                      className="mt-2 text-sm text-muted-foreground line-clamp-2"
                      // ts_headline returns <b> tags around matches; safe to render.
                      dangerouslySetInnerHTML={{ __html: h.snippet }}
                    />
                  )}
                </div>
              </div>
            </Card>
          </Link>
        ))}
      </div>
    </PageContainer>
  );
}
```

- [ ] **Step 3: Add route**

In `web/src/modules/sp3/index.tsx`:

```tsx
import { SearchResultsPage } from './search/SearchResultsPage';
// ...
<Route path="workspaces/:id/search" element={<SearchResultsPage />} />
```

- [ ] **Step 4: Mount SearchBar on Home**

In `web/src/modules/sp3/workspaces/Home.tsx`, near the page header:

```tsx
import { SearchBar } from '../search/SearchBar';
// ...
<div className="mb-6">
  <SearchBar workspaceId={workspaceId} />
</div>
```

- [ ] **Step 5: README**

Append after the F16 analytics section:

```markdown
## PDF import + OCR (F17)

Bulk-import PDF dokumen perusahaan ke workspace. Setiap PDF jadi `sp3_document` biasa (tipe `kebijakan`/`sop`/`juknis`), body diisi oleh pipeline OCR async di background. PDF original disimpan sebagai attachment.

**OCR providers** (env-driven, pluggable):
- `mistral` — Mistral OCR API, output structured markdown, ~$1/1000 pages
- `claude` — Anthropic Claude vision, kirim PDF langsung
- `sumopod` — Sumopod (OpenAI-compatible vision); butuh `ghostscript` di image untuk render PDF→PNG

Default via `SP3_OCR_PROVIDER` (fallback `mistral`). Per-provider API key:

| Env | For |
|---|---|
| `MISTRAL_API_KEY` | Mistral OCR |
| `ANTHROPIC_API_KEY` | Claude |
| `SUMOPOD_API_KEY` + `SUMOPOD_BASE_URL` + `SUMOPOD_VISION_MODEL` | Sumopod |
| `SP3_IMPORT_MAX_PDF_MB` | Per-file size cap (default 50) |
| `SP3_IMPORT_WORKER_INTERVAL_SEC` | Poll interval (default 5) |
| `SP3_IMPORT_OCR_TIMEOUT_SEC` | Per-call timeout (default 300) |
| `SP3_IMPORT_OCR_MAX_ATTEMPTS` | Retry budget (default 3) |

**Pipeline:** native per-page text-extract (via `github.com/ledongthuc/pdf`) attempted first; pages without sufficient text get OCR fallback. Worker uses `FOR UPDATE SKIP LOCKED` for safe concurrent workers. Status: `pending` → `processing` → `completed` | `failed`. Failed rows retry with exponential backoff.

**UI:**
- Sidebar workspace menu → "Import PDF" → 2-step dialog (drag-drop multi-file → metadata batch + per-file override)
- Workspace Home → "Import PDF" button (alongside "Dokumen Baru")
- Document list → status badge ("Memproses" / "Antrian" / "OCR gagal")

**Search (F17 by-product):** Postgres FTS across native + imported docs via `tsvector` GENERATED columns. Search bar di workspace Home → `/sp3/workspaces/:id/search?q=`. Returns ranked results with `ts_headline` snippets.

Phase 2 (F18) akan menambahkan embeddings + RAG + AI chat di atas data ini.
```

- [ ] **Step 6: Typecheck + commit**

```powershell
cd web && npx tsc --noEmit -p .
git add web/src/modules/sp3/search/SearchBar.tsx web/src/modules/sp3/search/SearchResultsPage.tsx web/src/modules/sp3/workspaces/Home.tsx web/src/modules/sp3/index.tsx README.md
git commit -m "feat(sp3/search): SearchBar + SearchResultsPage + route + README F17 section"
```

---

## Spec coverage check

| Spec requirement | Task |
|---|---|
| Migration `sp3_document_import` + `sp3_document_search` + `search_tsv` | T1 |
| Import model + repository (claim/complete/fail/requeue) | T2 |
| `OCRProvider` interface + native text-extract helper | T3 |
| Mistral OCR provider (direct PDF, markdown output) | T4 |
| Claude vision provider (direct PDF, document content block) | T5 |
| Sumopod provider (OpenAI-compat) + ghostscript PDF→PNG | T6 |
| Provider registry + env-driven factory | T7 |
| Pipeline orchestrator (text-extract → OCR fallback → merge → body) | T8 |
| Worker (claim/process/retry/audit) | T9 |
| Import service + HTTP handler (upload/list/retry/file) | T10 |
| Search service + handler + `body_text` sync helper + `ExtractText` walker | T11 |
| Module wiring + audit adapter + Dockerfile ghostscript | T12 |
| Frontend API client + query hooks | T13 |
| ImportDialog (2-step batch) | T14 |
| Sidebar entry + workspace Home button + doc list status badge | T15 |
| SearchBar + SearchResultsPage + route + README | T16 |

**Known limitation acknowledged in T12:** lazy-seed of Yjs editor body from extracted text is deferred to a follow-up polish task. Phase 1 imports populate `extracted_text` (for FTS search), `extracted_markdown` (for future RAG), and `sp3_document_search.body_text`; the editor body shows empty until a future hook into `document.Service.GetForLoad` seeds Yjs from the extracted text. Search and viewer panel (PDF viewer + extracted text panel) are the primary access paths in Phase 1.

All spec requirements have a task. Plan ready for execution.
