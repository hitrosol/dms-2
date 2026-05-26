package sp3import

import (
	"context"
	"errors"
	"fmt"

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
	_ = extracted
	_ = extractedMD
	return nil
}

func (r *Repository) Insert(ctx context.Context, in CreateRowInput) (*Row, error) {
	var row Row
	// uploaded_by is nullable; treat zero value as NULL.
	var uploadedBy *int64
	if in.UploadedBy != 0 {
		uploadedBy = &in.UploadedBy
	}
	q := `INSERT INTO sp3_document_import
		(document_id, pdf_path, pdf_size_bytes, ocr_status, requested_final_status, uploaded_by)
		VALUES ($1,$2,$3,'pending',$4,$5)
		RETURNING ` + baseCols
	err := scan(r.db.QueryRow(ctx, q, in.DocumentID, in.PDFPath, in.PDFSizeBytes,
		in.RequestedFinalStatus, uploadedBy), &row)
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

type ListRow struct {
	Row
	WorkspaceID int64  `json:"workspace_id"`
	Title       string `json:"title"`
	Type        string `json:"type"`
}

func (r *Repository) ListForWorkspace(ctx context.Context, workspaceID int64, limit int) ([]ListRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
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
	if err != nil {
		return nil, fmt.Errorf("import list: %w", err)
	}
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
		_ = extracted
		_ = extractedMD
		out = append(out, lr)
	}
	return out, rows.Err()
}

// Claim atomically picks one pending row and sets status='processing'.
// Uses FOR UPDATE SKIP LOCKED so concurrent workers don't fight.
// Returns ErrNotFound when no work available.
func (r *Repository) Claim(ctx context.Context) (*Row, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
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
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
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
	if err != nil {
		return nil, fmt.Errorf("claim update: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &row, nil
}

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
	if err != nil {
		return fmt.Errorf("import complete: %w", err)
	}
	return nil
}

func (r *Repository) Fail(ctx context.Context, documentID int64, errMsg string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE sp3_document_import
		SET ocr_status = 'failed',
		    ocr_error = $2,
		    updated_at = now()
		WHERE document_id = $1
	`, documentID, errMsg)
	if err != nil {
		return fmt.Errorf("import fail: %w", err)
	}
	return nil
}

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
	if err != nil {
		return fmt.Errorf("import requeue: %w", err)
	}
	return nil
}

func (r *Repository) SetPageCount(ctx context.Context, documentID int64, n int) error {
	_, err := r.db.Exec(ctx, `UPDATE sp3_document_import SET pdf_page_count = $2 WHERE document_id = $1`, documentID, n)
	return err
}
