//go:build integration

package template_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/template"
	"dms-2/internal/platform/testdb"
)

// tplLite adapts audit.Service → template.AuditLogger for the test.
type tplLite struct{ svc *audit.Service }

func (a tplLite) Log(ctx context.Context, e template.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}

func TestTemplateService_EmitsAuditOnCreate(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid, uid, wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','tpl_u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'tpl_u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('tpl_w','tpl_w') RETURNING id`).Scan(&wsID))

	auditSvc := audit.NewService(audit.NewRepository(pool), email.NewDBResolver(pool))
	// allowAuth already declared in service_int_test.go in this package.
	svc := template.NewService(template.NewRepository(pool), allowAuth{}, tplLite{svc: auditSvc})

	body := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph"}]}`)
	tpl, err := svc.Create(ctx, uid, wsID, template.CreateInput{
		Name: "T", Type: "sop", BodyJSON: body,
	})
	require.NoError(t, err)

	rows, err := audit.NewRepository(pool).List(ctx, audit.ListParams{WorkspaceID: &wsID})
	require.NoError(t, err)
	require.NotEmpty(t, rows, "expected audit row for template.create")
	require.Equal(t, "template.create", rows[0].Action)
	require.NotNil(t, rows[0].TargetID)
	require.Equal(t, tpl.ID, *rows[0].TargetID)
}
