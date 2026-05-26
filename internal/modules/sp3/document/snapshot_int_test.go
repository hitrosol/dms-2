//go:build integration

package document_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3" // register sp3 module so migrations run
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

// fakeCodec returns a static TipTap JSON regardless of input — sufficient
// for tests that only verify the snapshot row is persisted correctly.
type fakeCodec struct{}

func (fakeCodec) Materialize(_ context.Context, _ int64, _ [][]byte) (*document.MaterializeDoc, error) {
	return &document.MaterializeDoc{
		MergedState: []byte{},
		ContentJSON: json.RawMessage(`{"type":"doc","content":[]}`),
	}, nil
}

func (fakeCodec) MaterializeDiff(_ context.Context, _, _ [][]byte, _ map[int64]document.AuthorInfo) (json.RawMessage, error) {
	return json.RawMessage(`{"type":"doc","content":[]}`), nil
}

// fakeRoles always returns a fixed set of roles for any user/workspace.
// For these tests we grant "drafter" so write paths are allowed.
type fakeRoles struct{ roles []string }

func (f fakeRoles) ResolveUserRoles(_ context.Context, workspaceID, userID int64) (*workspace.ResolvedRoles, error) {
	return &workspace.ResolvedRoles{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Roles:       f.roles,
	}, nil
}

func (f fakeRoles) WorkspaceExists(_ context.Context, _ int64) (bool, error) {
	return true, nil
}

func setupSnapshotService(t *testing.T, roles []string) (*document.Service, int64, int64) {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)

	var partnerID, userID, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Tester') RETURNING id`).Scan(&partnerID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'tester', 'x', false) RETURNING id`, partnerID).Scan(&userID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'd', 'sop') RETURNING id`, wsID).Scan(&docID))

	repo := document.NewRepository(pool)
	svc := document.NewService(repo, fakeRoles{roles: roles}, fakeCodec{}, nil, nil)
	return svc, docID, userID
}

func TestService_CreateSnapshot_PersistsRow(t *testing.T) {
	ctx := context.Background()
	svc, docID, userID := setupSnapshotService(t, []string{"drafter"})

	label := "v1 awal"
	sn, err := svc.CreateSnapshot(ctx, docID, userID, document.CreateSnapshotInput{
		Kind: "manual", Label: &label,
	})
	require.NoError(t, err)
	require.NotZero(t, sn.ID)
	require.Equal(t, "manual", sn.Kind)
	require.NotNil(t, sn.Label)
	require.Equal(t, "v1 awal", *sn.Label)
	require.Equal(t, "draft", sn.WorkflowStatus, "snapshot inherits document's current status")

	list, err := svc.ListSnapshots(ctx, docID, userID, 10)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, sn.ID, list[0].ID)
}

func TestService_GetPublished_HidesUnapprovedDoc(t *testing.T) {
	ctx := context.Background()
	svc, docID, userID := setupSnapshotService(t, []string{"drafter"})

	_, err := svc.CreateSnapshot(ctx, docID, userID, document.CreateSnapshotInput{Kind: "manual"})
	require.NoError(t, err)

	_, err = svc.GetPublished(ctx, docID, userID)
	require.True(t, errors.Is(err, document.ErrNotFound),
		"GetPublished should return ErrNotFound when no approved snapshot exists, got: %v", err)
}

func TestService_RestoreFromSnapshot_CreatesNewSnapshot(t *testing.T) {
	ctx := context.Background()
	svc, docID, userID := setupSnapshotService(t, []string{"drafter"})

	original, err := svc.CreateSnapshot(ctx, docID, userID, document.CreateSnapshotInput{Kind: "manual"})
	require.NoError(t, err)

	restored, err := svc.RestoreFromSnapshot(ctx, original.ID, userID)
	require.NoError(t, err)
	require.NotEqual(t, original.ID, restored.ID, "restore creates a new snapshot, not rewrites")

	list, err := svc.ListSnapshots(ctx, docID, userID, 10)
	require.NoError(t, err)
	require.Len(t, list, 2)
}
