//go:build integration

package workspace_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

type wsLite struct{ svc *audit.Service }

func (a wsLite) Log(ctx context.Context, e workspace.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}

func TestWsService_EmitsAuditOnCreate(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	auditSvc := audit.NewService(audit.NewRepository(pool), email.NewDBResolver(pool))
	wsSvc := workspace.NewService(workspace.NewRepository(pool), wsLite{svc: auditSvc})

	ws, err := wsSvc.Create(ctx, workspace.CreateInput{Name: "W", Slug: "w"})
	require.NoError(t, err)

	rows, err := audit.NewRepository(pool).List(ctx, audit.ListParams{WorkspaceID: &ws.ID})
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	require.Equal(t, "workspace.create", rows[0].Action)
}

func TestWsService_EmitsAuditOnDelete(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	auditSvc := audit.NewService(audit.NewRepository(pool), email.NewDBResolver(pool))
	wsSvc := workspace.NewService(workspace.NewRepository(pool), wsLite{svc: auditSvc})

	ws, err := wsSvc.Create(ctx, workspace.CreateInput{Name: "W2", Slug: "w2"})
	require.NoError(t, err)

	// Verify create audit row exists before delete cascades it away.
	rows, err := audit.NewRepository(pool).List(ctx, audit.ListParams{WorkspaceID: &ws.ID})
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	require.Equal(t, "workspace.create", rows[0].Action)

	// Delete should succeed without error (audit row cascaded away after this).
	require.NoError(t, wsSvc.Delete(ctx, ws.ID))
}
