//go:build integration

package workspace_test

import (
	"context"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

// Seeds workspace W with user1 directly granted reviewer + team T1 (containing
// user1, user2, user3) granted reviewer. Expects distinct {user1, user2, user3}.
func TestRepo_ListRoleMembers_DirectAndTeamUnion(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid1, pid2, pid3, u1, u2, u3, wsID, teamID int64
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','U1') RETURNING id`).Scan(&pid1))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','U2') RETURNING id`).Scan(&pid2))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','U3') RETURNING id`).Scan(&pid3))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'u1','x',false) RETURNING id`, pid1).Scan(&u1))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'u2','x',false) RETURNING id`, pid2).Scan(&u2))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'u3','x',false) RETURNING id`, pid3).Scan(&u3))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	_, err := pool.Exec(ctx, `INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1,$2),($1,$3),($1,$4)`, wsID, u1, u2, u3)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_team (workspace_id, name) VALUES ($1,'T1') RETURNING id`, wsID).Scan(&teamID))
	_, err = pool.Exec(ctx, `INSERT INTO sp3_team_member (team_id, user_id) VALUES ($1,$2),($1,$3),($1,$4)`, teamID, u1, u2, u3)
	require.NoError(t, err)

	// Direct grant: user1 → reviewer
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id) VALUES ($1,'reviewer','user',$2)`,
		wsID, u1)
	require.NoError(t, err)
	// Team grant: T1 → reviewer
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id) VALUES ($1,'reviewer','team',$2)`,
		wsID, teamID)
	require.NoError(t, err)

	repo := workspace.NewRepository(pool)
	got, err := repo.ListRoleMembers(ctx, wsID, "reviewer")
	require.NoError(t, err)
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	want := []int64{u1, u2, u3}
	sort.Slice(want, func(i, j int) bool { return want[i] < want[j] })
	require.Equal(t, want, got)
}

func TestRepo_ListRoleMembers_NoMembers(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('empty','empty') RETURNING id`).Scan(&wsID))

	repo := workspace.NewRepository(pool)
	got, err := repo.ListRoleMembers(ctx, wsID, "reviewer")
	require.NoError(t, err)
	require.Empty(t, got)
}
