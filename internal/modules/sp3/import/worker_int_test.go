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

type stubDocs struct {
	pool        *pgxpool.Pool
	approveCall map[int64]bool
}

func (s *stubDocs) UpdateBodyJSON(ctx context.Context, docID, _ int64, body json.RawMessage) error {
	_, err := s.pool.Exec(ctx, `UPDATE sp3_document SET updated_at = now() WHERE id = $1`, docID)
	return err
}
func (s *stubDocs) TransitionToApproved(ctx context.Context, docID, uid int64, note string) error {
	if s.approveCall == nil {
		s.approveCall = map[int64]bool{}
	}
	s.approveCall[docID] = true
	return nil
}

type stubSearch struct{}

func (stubSearch) UpsertSearchText(ctx context.Context, docID int64, text string) error { return nil }

type nopAudit struct{}

func (nopAudit) Log(ctx context.Context, action string, docID int64, meta map[string]any) {}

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
		if err != nil {
			return false
		}
		return row.OCRStatus == sp3import.StatusCompleted || row.OCRStatus == sp3import.StatusFailed
	}, 50*time.Second, 1*time.Second)

	row, _ := repo.Get(ctx, docID)
	require.Equal(t, sp3import.StatusCompleted, row.OCRStatus,
		"expected completed; ocr_error=%v", row.OCRError)
}
