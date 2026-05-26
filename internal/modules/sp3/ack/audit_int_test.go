//go:build integration

package ack_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/ack"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

// ackAuditLoggerLite is a test-local adapter so we don't import the sp3
// module package (would cycle through document).
type ackAuditLoggerLite struct{ svc *audit.Service }

func (a ackAuditLoggerLite) Log(ctx context.Context, e ack.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}

func TestAckService_EmitsAuditOnAck(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Seed: partner → user → workspace → member → document → approved snapshot.
	var pid, uid, wsID, docID, snapID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','ack_u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'ack_u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('ack_w','ack_w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1,$2) RETURNING user_id`,
		wsID, uid).Scan(&uid))
	// Grant a role so requireMember passes (empty roles → ErrForbidden).
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_workspace_role_assignment
		 (workspace_id, role, principal_type, principal_id, granted_by)
		 VALUES ($1,'drafter','user',$2,$2)`,
		wsID, uid)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_document (workspace_id, title, type) VALUES ($1,'D','sop') RETURNING id`,
		wsID).Scan(&docID))
	// Insert an approved transition snapshot (yjs_state is NOT NULL, use empty bytes).
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_document_snapshot
		 (document_id, taken_by, kind, workflow_status, yjs_state, content_json)
		 VALUES ($1,$2,'transition','approved','\x','{"type":"doc","content":[]}')
		 RETURNING id`, docID, uid).Scan(&snapID))

	// Wire the service with audit.
	auditSvc := audit.NewService(audit.NewRepository(pool), email.NewDBResolver(pool))
	ackRepo := ack.NewRepository(pool)

	wsRepo := workspace.NewRepository(pool)
	wsSvc := workspace.NewService(wsRepo, nil)

	svc := ack.NewService(ackRepo, document.NewRepository(pool), wsSvc, ackAuditLoggerLite{svc: auditSvc})

	// Call Ack — inject user ID into context so audit captures actor.
	ctxAuth := auth.WithUser(ctx, uid)
	_, err = svc.Ack(ctxAuth, docID, uid)
	require.NoError(t, err)

	// Assert an audit row with action="ack.ack" and target_id=snapID was emitted.
	rows, err := audit.NewRepository(pool).List(ctx, audit.ListParams{DocumentID: &docID})
	require.NoError(t, err)
	require.NotEmpty(t, rows, "expected at least one audit row")
	require.Equal(t, "ack.ack", rows[0].Action)
	require.NotNil(t, rows[0].TargetID)
	require.Equal(t, snapID, *rows[0].TargetID)
}
