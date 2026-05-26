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
		PDFPath:              "data/sp3/import/x.pdf",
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
		DocumentID: docID, PDFPath: "x.pdf", PDFSizeBytes: 1, UploadedBy: 0,
		RequestedFinalStatus: "draft",
	})
	require.NoError(t, err)

	claimed, err := repo.Claim(ctx)
	require.NoError(t, err)
	require.Equal(t, docID, claimed.DocumentID)
	require.Equal(t, sp3import.StatusProcessing, claimed.OCRStatus)
	require.Equal(t, 1, claimed.OCRAttempts)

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
