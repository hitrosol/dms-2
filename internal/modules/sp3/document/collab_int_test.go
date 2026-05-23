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
