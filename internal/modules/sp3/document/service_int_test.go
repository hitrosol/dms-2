//go:build integration

package document_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3" // register sp3 module so migrations run
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

// --- Workflow transition tests ---

// workflowFixture bundles the wired service + identifiers for users of each
// role inside one workspace. Used by every workflow transition test below.
type workflowFixture struct {
	ctx         context.Context
	pool        *pgxpool.Pool
	svc         *document.Service
	wsID        int64
	drafterUID  int64
	reviewerUID int64
	approverUID int64
	biasaUID    int64
	adminUID    int64
}

// setupWorkflowTest provisions a workspace with 5 users (admin, drafter,
// reviewer, approver, biasa) for testing workflow transitions and visibility.
//
// Uses the REAL workspace.Service for role resolution (not a fake) so each
// user has different effective roles. The codec is faked since transition
// tests don't depend on real Yjs materialization.
func setupWorkflowTest(t *testing.T) *workflowFixture {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)

	// Provision users via raw SQL — same pattern as setupSnapshotService.
	mkUser := func(name string) int64 {
		var pid, uid int64
		require.NoError(t, pool.QueryRow(ctx,
			`INSERT INTO core_partner (kind, name) VALUES ('person', $1) RETURNING id`, name).
			Scan(&pid))
		require.NoError(t, pool.QueryRow(ctx, `
			INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
			VALUES ($1, $2, 'x', false) RETURNING id`, pid, name).Scan(&uid))
		return uid
	}

	drafterUID := mkUser("wf_drafter")
	reviewerUID := mkUser("wf_reviewer")
	approverUID := mkUser("wf_approver")
	biasaUID := mkUser("wf_biasa")
	adminUID := mkUser("wf_admin")

	// Create workspace via raw SQL (skip slug validation for tests).
	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('wf', 'wf') RETURNING id`).
		Scan(&wsID))

	// Wire up the real workspace.Service for role resolution.
	wsRepo := workspace.NewRepository(pool)
	wsSvc := workspace.NewService(wsRepo, nil)

	// Add all users as workspace members + grant the per-user roles.
	for uid, role := range map[int64]string{
		drafterUID:  "drafter",
		reviewerUID: "reviewer",
		approverUID: "approver",
		biasaUID:    "user",
		adminUID:    "admin_sp3",
	} {
		require.NoError(t, wsSvc.AddMember(ctx, wsID, uid),
			fmt.Sprintf("add member %d", uid))
		_, err := wsSvc.GrantRole(ctx, wsID, role, "user", uid)
		require.NoError(t, err, fmt.Sprintf("grant %s to %d", role, uid))
	}

	repo := document.NewRepository(pool)
	svc := document.NewService(repo, wsSvc, fakeCodec{}, nil, nil)

	return &workflowFixture{
		ctx:         ctx,
		pool:        pool,
		svc:         svc,
		wsID:        wsID,
		drafterUID:  drafterUID,
		reviewerUID: reviewerUID,
		approverUID: approverUID,
		biasaUID:    biasaUID,
		adminUID:    adminUID,
	}
}

// approveDoc walks a draft through review → pending_approval → approved
// using the fixture's reviewer/approver UIDs. Used by tests that focus on
// post-Approve side effects rather than the transition machinery itself.
func approveDoc(t *testing.T, f *workflowFixture, docID int64) {
	t.Helper()
	_, err := f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.drafterUID, "in_review", "")
	require.NoError(t, err)
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.reviewerUID, "pending_approval", "")
	require.NoError(t, err)
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.approverUID, "approved", "")
	require.NoError(t, err)
}

func mustCreateDoc(t *testing.T, f *workflowFixture, creatorUID int64, title string) int64 {
	t.Helper()
	doc, err := f.svc.Create(f.ctx, f.wsID, creatorUID, document.CreateInput{
		Title: title,
		Type:  "sop",
	})
	require.NoError(t, err)
	return doc.ID
}

func TestService_TransitionDoc_HappyPath(t *testing.T) {
	f := setupWorkflowTest(t)

	docID := mustCreateDoc(t, f, f.drafterUID, "Test SOP")

	res, err := f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.drafterUID, "in_review", "Mohon review")
	require.NoError(t, err)
	require.Equal(t, "in_review", res.Document.Status)
	require.Equal(t, "in_review", res.Snapshot.WorkflowStatus)
	require.Equal(t, "transition", res.Snapshot.Kind)
	require.NotNil(t, res.Snapshot.TransitionNote)
	require.Equal(t, "Mohon review", *res.Snapshot.TransitionNote)

	res, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.reviewerUID, "pending_approval", "")
	require.NoError(t, err)
	require.Equal(t, "pending_approval", res.Document.Status)
	require.Nil(t, res.Snapshot.TransitionNote)

	res, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.approverUID, "approved", "Disetujui")
	require.NoError(t, err)
	require.Equal(t, "approved", res.Document.Status)
}

func TestService_TransitionDoc_ForbiddenForRole(t *testing.T) {
	f := setupWorkflowTest(t)

	docID := mustCreateDoc(t, f, f.drafterUID, "Test")
	// drafter cannot jump draft -> pending_approval (requires reviewer)
	_, err := f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.drafterUID, "pending_approval", "")
	require.ErrorIs(t, err, document.ErrForbidden)
}

func TestService_TransitionDoc_InvalidFromTo(t *testing.T) {
	f := setupWorkflowTest(t)

	docID := mustCreateDoc(t, f, f.adminUID, "Test")
	// even admin cannot skip draft -> approved (not a legal transition edge)
	_, err := f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.adminUID, "approved", "")
	require.ErrorIs(t, err, document.ErrForbidden)
}

func TestService_TransitionDoc_ApprovedToDraft_StartsNewCycle(t *testing.T) {
	f := setupWorkflowTest(t)

	docID := mustCreateDoc(t, f, f.drafterUID, "Test")

	_, err := f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.drafterUID, "in_review", "")
	require.NoError(t, err)
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.reviewerUID, "pending_approval", "")
	require.NoError(t, err)
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.approverUID, "approved", "")
	require.NoError(t, err)

	pub, err := f.svc.GetPublished(f.ctx, docID, f.biasaUID)
	require.NoError(t, err)
	require.Equal(t, "approved", pub.WorkflowStatus)
	v1ID := pub.ID

	// Revisi: approved -> draft (drafter).
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.drafterUID, "draft", "Mau revisi")
	require.NoError(t, err)

	pub, err = f.svc.GetPublished(f.ctx, docID, f.biasaUID)
	require.NoError(t, err)
	require.Equal(t, v1ID, pub.ID, "GetPublished should still return v1 during revision")

	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.drafterUID, "in_review", "")
	require.NoError(t, err)
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.reviewerUID, "pending_approval", "")
	require.NoError(t, err)
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, docID, f.approverUID, "approved", "")
	require.NoError(t, err)

	pub, err = f.svc.GetPublished(f.ctx, docID, f.biasaUID)
	require.NoError(t, err)
	require.NotEqual(t, v1ID, pub.ID, "GetPublished should now return v2 (newer approved snapshot)")
}

func TestService_ListForWorkspaceByViewer_BiasaFiltersToApprovedOnly(t *testing.T) {
	f := setupWorkflowTest(t)

	mustCreateDoc(t, f, f.drafterUID, "Draft Only")
	approvedID := mustCreateDoc(t, f, f.drafterUID, "Will Approve")

	_, err := f.svc.TransitionDoc(f.ctx, f.wsID, approvedID, f.drafterUID, "in_review", "")
	require.NoError(t, err)
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, approvedID, f.reviewerUID, "pending_approval", "")
	require.NoError(t, err)
	_, err = f.svc.TransitionDoc(f.ctx, f.wsID, approvedID, f.approverUID, "approved", "")
	require.NoError(t, err)

	listD, err := f.svc.ListForWorkspaceByViewer(f.ctx, f.wsID, f.drafterUID)
	require.NoError(t, err)
	require.Len(t, listD, 2)

	listB, err := f.svc.ListForWorkspaceByViewer(f.ctx, f.wsID, f.biasaUID)
	require.NoError(t, err)
	require.Len(t, listB, 1)
	require.Equal(t, approvedID, listB[0].ID)
}

func TestService_AvailableTransitions(t *testing.T) {
	f := setupWorkflowTest(t)

	docID := mustCreateDoc(t, f, f.drafterUID, "Test")
	av, err := f.svc.AvailableTransitions(f.ctx, f.wsID, docID, f.drafterUID)
	require.NoError(t, err)
	require.Equal(t, "draft", av.CurrentStatus)
	require.Len(t, av.Available, 1)
	require.Equal(t, "in_review", av.Available[0].To)
}
