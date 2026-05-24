//go:build integration

package comment_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/comment"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

func ptr[T any](v T) *T { return &v }

func TestCommentService_CreateListResolveSoftDelete(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var partnerID, userID, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'U') RETURNING id`).Scan(&partnerID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'tester', 'x', false) RETURNING id`, partnerID).Scan(&userID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'd', 'sop') RETURNING id`, wsID).Scan(&docID))

	// Grant drafter role via sp3_workspace_role_assignment
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id)
		VALUES ($1, 'drafter', 'user', $2)`, wsID, userID)
	require.NoError(t, err)

	svc := comment.NewService(
		comment.NewRepository(pool),
		document.NewRepository(pool),
		workspace.NewService(workspace.NewRepository(pool)),
	)

	anchorID := "11111111-2222-3333-4444-555555555555"
	anchorQuote := "selected text"
	top, err := svc.Create(ctx, docID, userID, comment.CreateInput{
		AnchorID: &anchorID, AnchorQuote: &anchorQuote, Body: "First comment",
	})
	require.NoError(t, err)
	require.NotZero(t, top.ID)
	require.Equal(t, "tester", top.AuthorUsername)

	reply, err := svc.Create(ctx, docID, userID, comment.CreateInput{
		ParentID: &top.ID, Body: "A reply",
	})
	require.NoError(t, err)
	require.Equal(t, top.ID, *reply.ParentID)

	list, err := svc.List(ctx, docID, userID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Len(t, list[0].Replies, 1)
	require.Equal(t, "A reply", list[0].Replies[0].Body)

	updated, err := svc.Update(ctx, top.ID, userID, comment.UpdateInput{Resolved: ptr(true)})
	require.NoError(t, err)
	require.NotNil(t, updated.ResolvedAt)

	require.NoError(t, svc.Delete(ctx, reply.ID, userID, false))
	list2, _ := svc.List(ctx, docID, userID)
	require.Equal(t, "[dihapus]", list2[0].Replies[0].Body)
}

func TestCommentService_UserBiasaRejected(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var partnerID, userID, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'U') RETURNING id`).Scan(&partnerID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'biasa', 'x', false) RETURNING id`, partnerID).Scan(&userID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'd', 'sop') RETURNING id`, wsID).Scan(&docID))

	// Grant 'user' role (read-only, should be rejected)
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id)
		VALUES ($1, 'user', 'user', $2)`, wsID, userID)
	require.NoError(t, err)

	svc := comment.NewService(
		comment.NewRepository(pool),
		document.NewRepository(pool),
		workspace.NewService(workspace.NewRepository(pool)),
	)

	anchorID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	_, err = svc.Create(ctx, docID, userID, comment.CreateInput{
		AnchorID: &anchorID, Body: "should fail",
	})
	require.ErrorIs(t, err, comment.ErrForbidden)
}
