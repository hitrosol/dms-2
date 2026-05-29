//go:build integration

package document_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/sp3/document"
)

// mockPDF implements document.PDFRenderer and records the last meta received.
type mockPDF struct {
	lastMeta document.PDFMeta
}

func (m *mockPDF) RenderPDF(_ context.Context, _ json.RawMessage, meta document.PDFMeta) ([]byte, error) {
	m.lastMeta = meta
	return []byte("%PDF-1.4 mock"), nil
}

func TestService_ExportSnapshotPDF(t *testing.T) {
	ctx := context.Background()
	svc, docID, userID := setupSnapshotService(t, []string{"drafter"})
	mp := &mockPDF{}
	svc.SetPDFRenderer(mp, t.TempDir())

	sn, err := svc.CreateSnapshot(ctx, docID, userID, document.CreateSnapshotInput{Kind: "manual"})
	require.NoError(t, err)

	out, err := svc.ExportSnapshotPDF(ctx, sn.ID, userID)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(string(out.Data), "%PDF-"))
	require.True(t, strings.HasSuffix(out.Filename, ".pdf"))
	require.Equal(t, "draft", mp.lastMeta.Status, "snapshot inherits doc draft status")
}

func TestService_ExportPDF_BlocksBiasa(t *testing.T) {
	ctx := context.Background()
	svc, docID, userID := setupSnapshotService(t, []string{"user"})
	svc.SetPDFRenderer(&mockPDF{}, t.TempDir())

	_, err := svc.ExportPDF(ctx, docID, userID)
	require.True(t, errors.Is(err, document.ErrForbidden), "biasa viewer must be blocked from live export, got: %v", err)
}

func TestService_ExportPDF_NotConfigured(t *testing.T) {
	ctx := context.Background()
	svc, docID, userID := setupSnapshotService(t, []string{"drafter"})
	// SetPDFRenderer NOT called -> renderer nil.
	_, err := svc.ExportPDF(ctx, docID, userID)
	require.True(t, errors.Is(err, document.ErrInvalidInput), "export must error when renderer not configured, got: %v", err)
}
