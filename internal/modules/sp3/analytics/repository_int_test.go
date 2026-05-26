//go:build integration

package analytics_test

import (
	"context"
	"testing"
	"time"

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

func TestRepo_LoadWorkflow(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedUserWs(t, pool)

	docID := insertDoc(t, pool, wsID, "A", "sop", "approved")
	// transition snapshot 5 days ago marks "doc A approved"
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_document_snapshot
			(document_id, taken_by, taken_at, kind, workflow_status, yjs_state, content_json)
		VALUES ($1,$2, now() - interval '5 days', 'transition', 'approved', E'\\x00', '{}')
	`, docID, uid)
	require.NoError(t, err)

	repo := analytics.NewRepository(pool)
	w, err := repo.LoadWorkflow(ctx, analytics.QueryParams{
		WorkspaceIDs: []int64{wsID},
		From:         time.Now().Add(-30 * 24 * time.Hour),
		To:           time.Now(),
	})
	require.NoError(t, err)
	require.NotNil(t, w.AvgDaysToApproval)
	require.Len(t, w.ApprovedPerDay, 1)
	require.Equal(t, 1, w.ApprovedPerDay[0].Count)
	require.Len(t, w.TopApprovers, 1)
	require.Equal(t, uid, w.TopApprovers[0].UserID)
	require.Equal(t, 1, w.TopApprovers[0].Count)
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

func TestRepo_LoadAck(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedUserWs(t, pool)

	// Second member so ack rate isn't trivially 100%.
	var pid2, u2 int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u2') RETURNING id`).Scan(&pid2))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u2','x',false) RETURNING id`, pid2).Scan(&u2))
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1, $2)`, wsID, u2)
	require.NoError(t, err)

	docID := insertDoc(t, pool, wsID, "A", "sop", "approved")
	var snapID int64
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document_snapshot
			(document_id, taken_by, taken_at, kind, workflow_status, yjs_state, content_json)
		VALUES ($1,$2, now(), 'transition', 'approved', E'\\x00', '{}')
		RETURNING id
	`, docID, uid).Scan(&snapID))
	// Only uid acks → 1/2 = 50% rate
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_acknowledgement (user_id, snapshot_id) VALUES ($1,$2)`, uid, snapID)
	require.NoError(t, err)

	repo := analytics.NewRepository(pool)
	a, err := repo.LoadAck(ctx, analytics.QueryParams{
		WorkspaceIDs:        []int64{wsID},
		From:                time.Now().Add(-30 * 24 * time.Hour),
		To:                  time.Now(),
		IncludePerWorkspace: true,
	})
	require.NoError(t, err)
	require.InDelta(t, 0.5, a.WorkspaceAvgRate, 0.001)
	require.Len(t, a.TopPendingDocs, 1)
	require.Equal(t, 1, a.TopPendingDocs[0].Pending)
	require.Equal(t, 2, a.TopPendingDocs[0].Eligible)
	require.Len(t, a.PerWorkspace, 1)
	require.Equal(t, wsID, a.PerWorkspace[0].WorkspaceID)
	require.Equal(t, 1, a.PerWorkspace[0].DocCount)
}

func TestRepo_LoadActivity(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedUserWs(t, pool)

	// Seed 3 audit rows: 2 doc.create, 1 comment.create
	for _, action := range []string{"doc.create", "doc.create", "comment.create"} {
		_, err := pool.Exec(ctx, `
			INSERT INTO sp3_audit_log (actor_user_id, actor_username, workspace_id, action, success)
			VALUES ($1, 'u', $2, $3, true)
		`, uid, wsID, action)
		require.NoError(t, err)
	}

	repo := analytics.NewRepository(pool)
	a, err := repo.LoadActivity(ctx, analytics.QueryParams{
		WorkspaceIDs: []int64{wsID},
		From:         time.Now().Add(-1 * time.Hour),
		To:           time.Now().Add(1 * time.Hour),
	})
	require.NoError(t, err)
	require.Equal(t, 2, a.ByCategory["doc"])
	require.Equal(t, 1, a.ByCategory["comment"])
	require.Len(t, a.PerDay, 1)
	require.Equal(t, 3, a.PerDay[0].Count)
	require.Len(t, a.TopContributors, 1)
	require.Equal(t, 3, a.TopContributors[0].Count)
}
