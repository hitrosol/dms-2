//go:build integration

package document_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3" // register sp3 module so migrations run
	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

// docAuditLoggerLite is a test-local adapter (avoiding the sp3 package import
// which would cycle through document).
type docAuditLoggerLite struct{ svc *audit.Service }

func (a docAuditLoggerLite) Log(ctx context.Context, e document.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID:  e.WorkspaceID,
		DocumentID:   e.DocumentID,
		Action:       e.Action,
		TargetKind:   e.TargetKind,
		TargetID:     e.TargetID,
		Metadata:     e.Metadata,
		Success:      e.Success,
		ErrorMessage: e.ErrorMessage,
	})
}

func TestDocService_EmitsAuditOnCreate(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid, uid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u_audit') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u_audit','x',false) RETURNING id`, pid).Scan(&uid))

	wsRepo := workspace.NewRepository(pool)
	wsSvc := workspace.NewService(wsRepo, nil)
	ws, err := wsSvc.Create(ctx, workspace.CreateInput{Name: "w_audit", Slug: "w-audit"})
	require.NoError(t, err)

	// Grant drafter role so Create is allowed.
	require.NoError(t, wsSvc.AddMember(ctx, ws.ID, uid))
	_, err = wsSvc.GrantRole(ctx, ws.ID, "drafter", "user", uid)
	require.NoError(t, err)

	auditSvc := audit.NewService(audit.NewRepository(pool), email.NewDBResolver(pool))
	docRepo := document.NewRepository(pool)
	docSvc := document.NewService(docRepo, wsSvc, fakeCodec{}, nil,
		docAuditLoggerLite{svc: auditSvc})

	// Inject user_id into context so audit captures actor.
	ctxAuth := auth.WithUser(ctx, uid)

	doc, err := docSvc.Create(ctxAuth, ws.ID, uid, document.CreateInput{
		Title: "T", Type: "sop",
	})
	require.NoError(t, err)

	rows, err := audit.NewRepository(pool).List(ctx, audit.ListParams{DocumentID: &doc.ID})
	require.NoError(t, err)
	require.NotEmpty(t, rows, "audit row should exist for doc.create")
	require.Equal(t, "doc.create", rows[0].Action)
	require.Equal(t, uid, *rows[0].ActorUserID)
}
