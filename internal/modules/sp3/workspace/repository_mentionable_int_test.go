//go:build integration

package workspace_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

func TestRepo_ListMentionableMembers(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Seed: 3 users, 1 workspace, 2 are members (caller + alice), 1 is not (bob)
	var pid1, pid2, pid3, callerID, aliceID, bobID, wsID int64
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','Caller One') RETURNING id`).Scan(&pid1))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','Alice Wijaya') RETURNING id`).Scan(&pid2))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','Bob Tanaka') RETURNING id`).Scan(&pid3))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'caller','x',false) RETURNING id`, pid1).Scan(&callerID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'alice','x',false) RETURNING id`, pid2).Scan(&aliceID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'bob','x',false) RETURNING id`, pid3).Scan(&bobID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('ws','ws') RETURNING id`).Scan(&wsID))
	_, err := pool.Exec(ctx, `INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1,$2),($1,$3)`, wsID, callerID, aliceID)
	require.NoError(t, err)

	repo := workspace.NewRepository(pool)

	// Prefix 'al' should match Alice, exclude caller
	out, err := repo.ListMentionableMembers(ctx, wsID, "al", callerID, 8)
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, aliceID, out[0].UserID)
	require.Equal(t, "alice", out[0].Username)
	require.Equal(t, "Alice Wijaya", out[0].FullName)

	// Empty prefix returns all members except caller
	out, err = repo.ListMentionableMembers(ctx, wsID, "", callerID, 8)
	require.NoError(t, err)
	require.Len(t, out, 1, "should only contain alice (bob is not a member, caller is excluded)")
	require.Equal(t, aliceID, out[0].UserID)

	// Match full name (partner.name) case-insensitive
	out, err = repo.ListMentionableMembers(ctx, wsID, "Alice", callerID, 8)
	require.NoError(t, err)
	require.Len(t, out, 1)

	// Bob is not a workspace member - won't appear
	out, err = repo.ListMentionableMembers(ctx, wsID, "bob", callerID, 8)
	require.NoError(t, err)
	require.Empty(t, out)
}
