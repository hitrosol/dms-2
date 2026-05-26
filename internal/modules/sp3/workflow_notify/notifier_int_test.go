//go:build integration

package workflow_notify_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/workflow_notify"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

type intDoc struct{ id, ws, by int64; title string }

func (d intDoc) ID() int64          { return d.id }
func (d intDoc) WorkspaceID() int64 { return d.ws }
func (d intDoc) Title() string      { return d.title }
func (d intDoc) CreatedBy() int64   { return d.by }

func TestNotifier_EndToEnd_DraftToInReview(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Seed
	var pid1, pid2, drafter, reviewer, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','d') RETURNING id`).Scan(&pid1))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','r') RETURNING id`).Scan(&pid2))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'drafter','x',false) RETURNING id`, pid1).Scan(&drafter))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'reviewer','x',false) RETURNING id`, pid2).Scan(&reviewer))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	_, err := pool.Exec(ctx, `INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1,$2),($1,$3)`, wsID, drafter, reviewer)
	require.NoError(t, err)
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id) VALUES ($1,'reviewer','user',$2)`,
		wsID, reviewer)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_document (workspace_id, title, type, created_by) VALUES ($1,'Kebijakan ABC','sop',$2) RETURNING id`,
		wsID, drafter).Scan(&docID))

	wsRepo := workspace.NewRepository(pool)
	wsSvc := workspace.NewService(wsRepo, nil)
	emailRepo := email.NewRepository(pool, 60*time.Second)
	dbRes := email.NewDBResolver(pool)

	n := workflow_notify.NewNotifier(wsSvc, emailRepo, dbRes, "https://dms.test")
	doc := intDoc{id: docID, ws: wsID, by: drafter, title: "Kebijakan ABC"}
	n.OnTransition(ctx, doc, "draft", "in_review", drafter, "tolong cek")

	// Verify outbox row exists for reviewer
	var toUserID int64
	var subject, body, kind string
	var coalesceKey *string
	err = pool.QueryRow(ctx, `
		SELECT to_user_id, subject, body_text, kind, coalesce_key
		  FROM sp3_email_outbox
		 WHERE kind = 'workflow' AND to_user_id = $1
		 ORDER BY id DESC LIMIT 1`, reviewer).
		Scan(&toUserID, &subject, &body, &kind, &coalesceKey)
	require.NoError(t, err)
	require.Equal(t, reviewer, toUserID)
	require.Contains(t, subject, "Kebijakan ABC")
	require.Contains(t, body, "drafter") // actor username rendered
	require.Contains(t, body, "tolong cek")
	require.Equal(t, "workflow", kind)
	require.Nil(t, coalesceKey, "workflow emails should not coalesce")
}
