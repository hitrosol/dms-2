//go:build integration

package mention_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/mention"
	"dms-2/internal/platform/testdb"
)

func TestRepo_DiffAndApply(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Seed: 3 partners + 3 users + workspace + doc
	// Note: core_user.partner_id is UNIQUE, so each user needs its own partner row.
	var p1, p2, p3, uid1, uid2, uid3, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'p1') RETURNING id`).Scan(&p1))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'p2') RETURNING id`).Scan(&p2))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'p3') RETURNING id`).Scan(&p3))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'u1', 'x', false) RETURNING id`, p1).Scan(&uid1))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'u2', 'x', false) RETURNING id`, p2).Scan(&uid2))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'u3', 'x', false) RETURNING id`, p3).Scan(&uid3))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'd', 'sop') RETURNING id`, wsID).Scan(&docID))

	repo := mention.NewRepository(pool)

	// initial: mention uid1, uid2 in comment 100 (synthetic source_id; we don't need a real comment row)
	by := uid3
	added, removed, err := repo.Apply(ctx, docID, mention.SourceComment, 100, []int64{uid1, uid2}, &by)
	require.NoError(t, err)
	require.Len(t, added, 2)
	require.Len(t, removed, 0)

	// update: drop uid1, add uid3
	added, removed, err = repo.Apply(ctx, docID, mention.SourceComment, 100, []int64{uid2, uid3}, &by)
	require.NoError(t, err)
	require.Equal(t, []int64{uid3}, added)
	require.Equal(t, []int64{uid1}, removed)

	// no-op
	added, removed, err = repo.Apply(ctx, docID, mention.SourceComment, 100, []int64{uid2, uid3}, &by)
	require.NoError(t, err)
	require.Empty(t, added)
	require.Empty(t, removed)

	// uid2 should have 1 active mention in this doc (source_id=100 source_type=comment)
	items, err := repo.ListForUser(ctx, docID, uid2, false)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, mention.SourceComment, items[0].SourceType)

	// Test RevokeAllForSource
	require.NoError(t, repo.RevokeAllForSource(ctx, mention.SourceComment, 100))
	items, err = repo.ListForUser(ctx, docID, uid2, false)
	require.NoError(t, err)
	require.Empty(t, items, "all mentions should be revoked")

	// Re-apply mentions then test ActiveByCommentsInDoc
	_, _, err = repo.Apply(ctx, docID, mention.SourceComment, 101, []int64{uid1, uid2}, &by)
	require.NoError(t, err)
	_, _, err = repo.Apply(ctx, docID, mention.SourceComment, 102, []int64{uid1}, &by)
	require.NoError(t, err)
	mp, err := repo.ActiveByCommentsInDoc(ctx, docID)
	require.NoError(t, err)
	require.Len(t, mp[101], 2)
	require.Len(t, mp[102], 1)

	// Assert mentioned_by was persisted on insert.
	var persistedBy *int64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT mentioned_by FROM sp3_mention
		 WHERE source_type='comment' AND source_id=101 AND mentioned_user=$1`, uid1).Scan(&persistedBy))
	require.NotNil(t, persistedBy)
	require.Equal(t, uid3, *persistedBy)

	// MarkSeen flips seen_at; second call is idempotent (no-op).
	var mentionID int64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT id FROM sp3_mention
		 WHERE source_type='comment' AND source_id=101 AND mentioned_user=$1`, uid1).Scan(&mentionID))
	require.NoError(t, repo.MarkSeen(ctx, mentionID, uid1))

	var seenAt *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT seen_at::text FROM sp3_mention WHERE id=$1`, mentionID).Scan(&seenAt))
	require.NotNil(t, seenAt, "seen_at should be filled after MarkSeen")

	// Wrong user: MarkSeen no-ops, seen_at unchanged
	require.NoError(t, repo.MarkSeen(ctx, mentionID, uid2))
	var seenAt2 *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT seen_at::text FROM sp3_mention WHERE id=$1`, mentionID).Scan(&seenAt2))
	require.Equal(t, *seenAt, *seenAt2, "wrong-user MarkSeen must not modify seen_at")
}
