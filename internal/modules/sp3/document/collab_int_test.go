//go:build integration

package document_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3" // register sp3 module so migrations run
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/platform/testdb"
)

func TestClaimEditorSlot_DedupesPerUser(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := document.NewRepository(pool)

	var partnerID, userID, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'U') RETURNING id`).Scan(&partnerID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'u1', 'x', false) RETURNING id`, partnerID).Scan(&userID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'd', 'sop') RETURNING id`, wsID).Scan(&docID))

	// First connection from this user → claims a slot.
	ok, err := repo.ClaimEditorSlot(ctx, docID, userID)
	require.NoError(t, err)
	require.True(t, ok)

	var count, connCount int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT active_editor_count FROM sp3_document WHERE id = $1`, docID).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT conn_count FROM sp3_document_editor_session WHERE doc_id = $1 AND user_id = $2`,
		docID, userID).Scan(&connCount))
	require.Equal(t, 1, connCount)

	// Same user opens 4 more tabs — counter must NOT grow.
	for i := 0; i < 4; i++ {
		ok, err := repo.ClaimEditorSlot(ctx, docID, userID)
		require.NoError(t, err)
		require.True(t, ok)
	}
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT active_editor_count FROM sp3_document WHERE id = $1`, docID).Scan(&count))
	require.Equal(t, 1, count, "5 tabs same user should still be 1 slot")
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT conn_count FROM sp3_document_editor_session WHERE doc_id = $1 AND user_id = $2`,
		docID, userID).Scan(&connCount))
	require.Equal(t, 5, connCount, "conn_count tracks tabs")

	// Releasing 4 of those tabs leaves the slot held by the last connection.
	for i := 0; i < 4; i++ {
		require.NoError(t, repo.ReleaseEditorSlot(ctx, docID, userID))
	}
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT active_editor_count FROM sp3_document WHERE id = $1`, docID).Scan(&count))
	require.Equal(t, 1, count)

	// Last tab close → slot freed, session row deleted.
	require.NoError(t, repo.ReleaseEditorSlot(ctx, docID, userID))
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT active_editor_count FROM sp3_document WHERE id = $1`, docID).Scan(&count))
	require.Equal(t, 0, count)
	var sessionRows int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM sp3_document_editor_session WHERE doc_id = $1`, docID).Scan(&sessionRows))
	require.Equal(t, 0, sessionRows)

	// Extra release after zero is a no-op.
	require.NoError(t, repo.ReleaseEditorSlot(ctx, docID, userID))
}

func TestClaimEditorSlot_QuotaRace(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := document.NewRepository(pool)

	var partnerID, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'P') RETURNING id`).Scan(&partnerID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'd', 'sop') RETURNING id`, wsID).Scan(&docID))

	// Spin up 10 distinct users; only MaxConcurrentEditors should succeed.
	const attempts = 10
	userIDs := make([]int64, attempts)
	for i := 0; i < attempts; i++ {
		var pid int64
		require.NoError(t, pool.QueryRow(ctx,
			`INSERT INTO core_partner (kind, name) VALUES ('person', $1) RETURNING id`,
			fmt.Sprintf("P%d", i)).Scan(&pid))
		require.NoError(t, pool.QueryRow(ctx, `
			INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
			VALUES ($1, $2, 'x', false) RETURNING id`,
			pid, fmt.Sprintf("u%d", i)).Scan(&userIDs[i]))
	}

	var wg sync.WaitGroup
	successes := make(chan bool, attempts)
	for i := 0; i < attempts; i++ {
		uid := userIDs[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := repo.ClaimEditorSlot(ctx, docID, uid)
			if err != nil { t.Errorf("claim: %v", err); return }
			successes <- ok
		}()
	}
	wg.Wait()
	close(successes)

	got := 0
	for s := range successes { if s { got++ } }
	require.Equal(t, document.MaxConcurrentEditors, got,
		"expected exactly %d successful claims", document.MaxConcurrentEditors)
}

func TestReconcileEditorSessions_AuthoritativeSnapshot(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := document.NewRepository(pool)

	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))

	user := func(name string) int64 {
		var pid, id int64
		require.NoError(t, pool.QueryRow(ctx,
			`INSERT INTO core_partner (kind, name) VALUES ('person', $1) RETURNING id`,
			"P-"+name).Scan(&pid))
		require.NoError(t, pool.QueryRow(ctx, `
			INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
			VALUES ($1, $2, 'x', false) RETURNING id`, pid, name).Scan(&id))
		return id
	}
	uA, uB, uC := user("a"), user("b"), user("c")

	doc := func(idx int) int64 {
		var id int64
		require.NoError(t, pool.QueryRow(ctx, `
			INSERT INTO sp3_document (workspace_id, title, type)
			VALUES ($1, $2, 'sop') RETURNING id`, wsID, []string{"a", "b", "c"}[idx]).Scan(&id))
		return id
	}
	docA, docB, docC := doc(0), doc(1), doc(2)

	// Pre-populate stale state: docA has 2 stuck sessions, docB has 1 fresh,
	// docC has 1 stuck (will be dropped because not reported).
	pre := func(d, u int64, conn int) {
		_, err := pool.Exec(ctx, `
			INSERT INTO sp3_document_editor_session (doc_id, user_id, conn_count)
			VALUES ($1, $2, $3)`, d, u, conn)
		require.NoError(t, err)
		_, err = pool.Exec(ctx,
			`UPDATE sp3_document SET active_editor_count = (
			   SELECT COUNT(*) FROM sp3_document_editor_session WHERE doc_id = $1
			 ) WHERE id = $1`, d)
		require.NoError(t, err)
	}
	pre(docA, uA, 1)
	pre(docA, uB, 2) // 2 tabs
	pre(docB, uA, 1)
	pre(docC, uC, 3)

	// Heartbeat reports the actual world: docA only uA still here (1 tab),
	// docB still has uA + new uC joined (1 tab each). docC silent → wiped.
	err := repo.ReconcileEditorSessions(ctx, map[int64]map[int64]int{
		docA: {uA: 1},
		docB: {uA: 1, uC: 1},
	})
	require.NoError(t, err)

	readCount := func(id int64) int {
		var n int
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT active_editor_count FROM sp3_document WHERE id = $1`, id).Scan(&n))
		return n
	}
	readSessionUsers := func(id int64) int {
		var n int
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM sp3_document_editor_session WHERE doc_id = $1`, id).Scan(&n))
		return n
	}

	require.Equal(t, 1, readCount(docA), "docA should have 1 user after uB dropped")
	require.Equal(t, 1, readSessionUsers(docA))
	require.Equal(t, 2, readCount(docB), "docB now has 2 unique users")
	require.Equal(t, 2, readSessionUsers(docB))
	require.Equal(t, 0, readCount(docC), "docC stale → wiped")
	require.Equal(t, 0, readSessionUsers(docC))

	// Empty snapshot wipes everything.
	require.NoError(t, repo.ReconcileEditorSessions(ctx, map[int64]map[int64]int{}))
	require.Equal(t, 0, readCount(docA))
	require.Equal(t, 0, readCount(docB))
	require.Equal(t, 0, readSessionUsers(docA))
	require.Equal(t, 0, readSessionUsers(docB))
}
