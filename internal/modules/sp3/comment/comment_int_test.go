//go:build integration

package comment_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/comment"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/mention"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

func ptr[T any](v T) *T { return &v }

// textDoc builds a minimal ProseMirror doc JSON containing a single text node.
func textDoc(s string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":%q}]}]}`, s))
}

// noopMentionRepo satisfies mentionRepo interface with no-ops.
type noopMentionRepo struct{}

func (noopMentionRepo) Apply(_ context.Context, _ int64, _ mention.SourceType, _ int64, _ []int64, _ *int64) ([]int64, []int64, error) {
	return nil, nil, nil
}
func (noopMentionRepo) RevokeAllForSource(_ context.Context, _ mention.SourceType, _ int64) error {
	return nil
}

// recordingEnqueuer records every Enqueue call for assertion.
type recordingEnqueuer struct{ calls []email.EnqueueInput }

func (r *recordingEnqueuer) Enqueue(_ context.Context, in email.EnqueueInput, _ string) error {
	r.calls = append(r.calls, in)
	return nil
}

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
		workspace.NewService(workspace.NewRepository(pool), nil),
		noopMentionRepo{},
		&recordingEnqueuer{},
		workspace.NewService(workspace.NewRepository(pool), nil),
	)

	anchorID := "11111111-2222-3333-4444-555555555555"
	anchorQuote := "selected text"
	top, err := svc.Create(ctx, docID, userID, comment.CreateInput{
		AnchorID: &anchorID, AnchorQuote: &anchorQuote, BodyJSON: textDoc("First comment"),
	})
	require.NoError(t, err)
	require.NotZero(t, top.ID)
	require.Equal(t, "tester", top.AuthorUsername)

	reply, err := svc.Create(ctx, docID, userID, comment.CreateInput{
		ParentID: &top.ID, BodyJSON: textDoc("A reply"),
	})
	require.NoError(t, err)
	require.Equal(t, top.ID, *reply.ParentID)

	list, err := svc.List(ctx, docID, userID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Len(t, list[0].Replies, 1)
	require.Equal(t, "A reply", list[0].Replies[0].BodyText)

	updated, err := svc.Update(ctx, top.ID, userID, comment.UpdateInput{Resolved: ptr(true)})
	require.NoError(t, err)
	require.NotNil(t, updated.ResolvedAt)

	require.NoError(t, svc.Delete(ctx, reply.ID, userID, false))
	list2, _ := svc.List(ctx, docID, userID)
	// After soft-delete the body text should say "[dihapus]"
	require.Equal(t, "[dihapus]", list2[0].Replies[0].BodyText)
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
		workspace.NewService(workspace.NewRepository(pool), nil),
		noopMentionRepo{},
		&recordingEnqueuer{},
		workspace.NewService(workspace.NewRepository(pool), nil),
	)

	anchorID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	_, err = svc.Create(ctx, docID, userID, comment.CreateInput{
		AnchorID: &anchorID, BodyJSON: textDoc("should fail"),
	})
	require.ErrorIs(t, err, comment.ErrForbidden)
}

func TestService_Create_ExtractsMentions(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Seed: 1 workspace, 2 users (drafter + mentioned), 1 doc
	var partnerID1, partnerID2, drafterID, mentionedUserID, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Drafter') RETURNING id`).Scan(&partnerID1))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Mentioned') RETURNING id`).Scan(&partnerID2))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'drafter_m', 'x', false) RETURNING id`, partnerID1).Scan(&drafterID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'mentioned_m', 'x', false) RETURNING id`, partnerID2).Scan(&mentionedUserID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w2', 'w2') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'Test Doc', 'sop') RETURNING id`, wsID).Scan(&docID))

	// Grant drafter role to drafterID
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id)
		VALUES ($1, 'drafter', 'user', $2)`, wsID, drafterID)
	require.NoError(t, err)

	// Grant drafter role to mentionedUserID
	_, err = pool.Exec(ctx, `
		INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id)
		VALUES ($1, 'drafter', 'user', $2)`, wsID, mentionedUserID)
	require.NoError(t, err)

	// IsWorkspaceMember uses sp3_workspace_member table, not role_assignment.
	// Insert membership rows so the workspace membership check passes.
	_, err = pool.Exec(ctx, `
		INSERT INTO sp3_workspace_member (workspace_id, user_id)
		VALUES ($1, $2), ($1, $3)`, wsID, drafterID, mentionedUserID)
	require.NoError(t, err)

	mRepo := mention.NewRepository(pool)
	rec := &recordingEnqueuer{}
	wsSvc := workspace.NewService(workspace.NewRepository(pool), nil)

	svc := comment.NewService(
		comment.NewRepository(pool),
		document.NewRepository(pool),
		wsSvc,
		mRepo,
		rec,
		wsSvc,
	)

	body := json.RawMessage(fmt.Sprintf(
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hi "},{"type":"mention","attrs":{"user_id":%d,"label":"mentioned_m"}}]}]}`,
		mentionedUserID))

	anchorID := "11111111-2222-3333-4444-555555555555"
	anchorQuote := "some text"
	c, err := svc.Create(ctx, docID, drafterID, comment.CreateInput{
		AnchorID:    &anchorID,
		AnchorQuote: &anchorQuote,
		BodyJSON:    body,
	})
	require.NoError(t, err)
	require.NotZero(t, c.ID)

	// Verify mention row was written to DB
	items, err := mRepo.ListForUser(ctx, docID, mentionedUserID, false)
	require.NoError(t, err)
	require.Len(t, items, 1)

	// Verify email enqueue was called for the mentioned user
	require.Len(t, rec.calls, 1)
	require.Equal(t, mentionedUserID, rec.calls[0].ToUserID)
}
