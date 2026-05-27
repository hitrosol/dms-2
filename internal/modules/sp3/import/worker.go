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

// DocStore is the narrow interface the worker uses to seed the imported
// document body into the live editor state and transition to approved.
// Implemented in sp3/module.go via importDocAdapter, which wraps the
// collab sidecar's /internal/seed endpoint + writes the resulting Yjs
// update to sp3_document_yjs_update so the editor loads it on first open.
//
// userID is the uploader and is recorded as the authoring user of the
// seed update — useful for blame / audit but not workflow-meaningful.
type DocStore interface {
	UpdateBodyJSON(ctx context.Context, docID, userID int64, bodyJSON json.RawMessage) error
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
	// Build a context carrying the uploader's user ID so audit rows have
	// actor_user_id populated. auth.WithUser is the standard injector used
	// throughout the codebase.
	logCtx := ctx
	if row.UploadedBy != nil && *row.UploadedBy != 0 {
		logCtx = auth.WithUser(ctx, *row.UploadedBy)
	}

	pdfBytes, err := os.ReadFile(row.PDFPath)
	if err != nil {
		w.failOrRetry(ctx, row, fmt.Errorf("read pdf: %w", err))
		return
	}

	prov, err := ocr.NewProvider(w.defaultProv)
	if err != nil && !errors.Is(err, ocr.ErrProviderNotConfigured) {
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

	uploaderID := int64(0)
	if row.UploadedBy != nil {
		uploaderID = *row.UploadedBy
	}
	if err := w.docs.UpdateBodyJSON(ctx, row.DocumentID, uploaderID, result.BodyJSON); err != nil {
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

	if row.RequestedFinalStatus != nil && *row.RequestedFinalStatus == "approved" {
		uploader := int64(0)
		if row.UploadedBy != nil {
			uploader = *row.UploadedBy
		}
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
		case <-ctx.Done():
			return
		case <-time.After(backoff):
			_ = w.repo.Requeue(ctx, row.DocumentID)
		}
	}()
}

func envDuration(name string, dflt time.Duration) time.Duration {
	v := os.Getenv(name)
	if v == "" {
		return dflt
	}
	n, err := time.ParseDuration(v + "s")
	if err != nil {
		return dflt
	}
	return n
}

func envInt(name string, dflt int) int {
	v := os.Getenv(name)
	if v == "" {
		return dflt
	}
	var n int
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
		return dflt
	}
	return n
}
