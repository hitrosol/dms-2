//go:build integration

package document_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3" // register sp3 module so migrations run
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/platform/testdb"
)

func TestTryIncrementEditorCount_Race(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := document.NewRepository(pool)

	// Seed prerequisites: partner → user → workspace → document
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

	// Race 10 goroutines all trying to increment; only MaxConcurrentEditors (5) should succeed.
	const attempts = 10
	var wg sync.WaitGroup
	successes := make(chan bool, attempts)
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, ok, err := repo.TryIncrementEditorCount(ctx, docID)
			if err != nil { t.Errorf("incr: %v", err); return }
			successes <- ok
		}()
	}
	wg.Wait()
	close(successes)

	got := 0
	for s := range successes { if s { got++ } }
	require.Equal(t, document.MaxConcurrentEditors, got,
		"expected exactly %d successful increments", document.MaxConcurrentEditors)
}

func TestReconcileEditorCounts_AuthoritativeSnapshot(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := document.NewRepository(pool)

	var partnerID, wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'P') RETURNING id`).Scan(&partnerID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))

	// Three docs: A=stuck (leaked count), B=actively edited, C=zero (untouched).
	var docA, docB, docC int64
	for i, dst := range []*int64{&docA, &docB, &docC} {
		require.NoError(t, pool.QueryRow(ctx, `
			INSERT INTO sp3_document (workspace_id, title, type, active_editor_count)
			VALUES ($1, $2, 'sop', $3) RETURNING id`,
			wsID, []string{"a", "b", "c"}[i], []int{3, 1, 0}[i]).Scan(dst))
	}

	// Heartbeat reports only docB has 2 editors right now. docA's stuck count
	// must zero out; docB updates to 2; docC stays untouched.
	require.NoError(t, repo.ReconcileEditorCounts(ctx, map[int64]int{docB: 2}))

	readCount := func(id int64) int {
		var n int
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT active_editor_count FROM sp3_document WHERE id = $1`, id).Scan(&n))
		return n
	}
	require.Equal(t, 0, readCount(docA), "stuck count should be zeroed")
	require.Equal(t, 2, readCount(docB), "reported count should be applied")
	require.Equal(t, 0, readCount(docC), "already-zero doc stays zero")

	// Empty snapshot zeros everything (simulates sidecar startup with no docs loaded).
	_, err := pool.Exec(ctx,
		`UPDATE sp3_document SET active_editor_count = 4 WHERE id = $1`, docA)
	require.NoError(t, err)
	require.NoError(t, repo.ReconcileEditorCounts(ctx, map[int64]int{}))
	require.Equal(t, 0, readCount(docA))

	// Clamp: over-MaxConcurrentEditors gets capped, not rejected.
	require.NoError(t, repo.ReconcileEditorCounts(ctx, map[int64]int{docB: 999}))
	require.Equal(t, document.MaxConcurrentEditors, readCount(docB))
}

func TestDecrementEditorCount_FloorsAtZero(t *testing.T) {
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

	// Decrement an empty count multiple times — must not panic or go negative.
	for i := 0; i < 3; i++ {
		require.NoError(t, repo.DecrementEditorCount(ctx, docID))
	}
	var n int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT active_editor_count FROM sp3_document WHERE id = $1`, docID).Scan(&n))
	require.Equal(t, 0, n, "count should floor at 0")
}
