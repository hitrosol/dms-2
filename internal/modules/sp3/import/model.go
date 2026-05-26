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
	ErrNotFound     = errors.New("import: not found")
	ErrForbidden    = errors.New("import: forbidden")
	ErrInvalidInput = errors.New("import: invalid input")
	ErrFileTooLarge = errors.New("import: file too large")
	ErrNotPDF       = errors.New("import: not a PDF")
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

type CreateRowInput struct {
	DocumentID           int64
	PDFPath              string
	PDFSizeBytes         int64
	UploadedBy           int64
	RequestedFinalStatus string // "draft" or "approved"
}

type CompleteInput struct {
	Provider          string
	ExtractedText     string
	ExtractedMarkdown string
	PagesTextOnly     int
	PagesOCR          int
}

// ImportLogger is a narrow audit interface so this package doesn't import
// audit directly. The concrete adapter lives in module.go.
type ImportLogger interface {
	Log(ctx context.Context, action string, documentID int64, metadata map[string]any)
}
