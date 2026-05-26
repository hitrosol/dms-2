//go:build integration

package analytics_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/analytics"
	"dms-2/internal/platform/testdb"
)

// seedUserWs creates a partner+user+workspace+membership; returns (uid, wsID).
func seedUserWs(t *testing.T, pool *pgxpool.Pool) (int64, int64) {
	t.Helper()
	ctx := context.Background()
	var pid, uid, wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1,$2)`, wsID, uid)
	require.NoError(t, err)
	return uid, wsID
}

func insertDoc(t *testing.T, pool *pgxpool.Pool, wsID int64, title, docType, status string) int64 {
	t.Helper()
	var id int64
	require.NoError(t, pool.QueryRow(context.Background(),
		`INSERT INTO sp3_document (workspace_id, title, type, status, created_at)
		 VALUES ($1,$2,$3,$4, now()) RETURNING id`, wsID, title, docType, status).Scan(&id))
	return id
}

func TestRepo_LoadCounts(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	_, wsID := seedUserWs(t, pool)
	insertDoc(t, pool, wsID, "A", "sop", "draft")
	insertDoc(t, pool, wsID, "B", "sop", "approved")
	insertDoc(t, pool, wsID, "C", "kebijakan", "approved")
	insertDoc(t, pool, wsID, "D", "juknis", "archived")

	repo := analytics.NewRepository(pool)
	c, err := repo.LoadCounts(ctx, analytics.QueryParams{WorkspaceIDs: []int64{wsID}})
	require.NoError(t, err)
	require.Equal(t, 3, c.TotalActive) // archived excluded
	require.Equal(t, 2, c.ByType["sop"])
	require.Equal(t, 1, c.ByType["kebijakan"])
	require.Equal(t, 1, c.ByStatus["draft"])
	require.Equal(t, 2, c.ByStatus["approved"])
	require.Equal(t, 1, c.ByStatus["archived"])
}
