//go:build integration

package group_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/group"
	"dms-2/internal/platform/testdb"
)

func TestImplication_CycleDetected(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := group.NewRepository(pool)
	impl := group.NewImplicationRepo(pool)

	a, _ := repo.Create(ctx, group.CreateInput{Code: "a", Name: "A"})
	b, _ := repo.Create(ctx, group.CreateInput{Code: "b", Name: "B"})

	require.NoError(t, impl.Add(ctx, a.ID, b.ID))
	err := impl.Add(ctx, b.ID, a.ID)
	assert.ErrorIs(t, err, group.ErrImplicationCycle)
}

func TestEffectiveGroups_Transitive(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	gRepo := group.NewRepository(pool)
	impl := group.NewImplicationRepo(pool)

	// existing seed: admin implies user already
	adminG, err := gRepo.GetByCode(ctx, "core.admin")
	require.NoError(t, err)
	userG, err := gRepo.GetByCode(ctx, "core.user")
	require.NoError(t, err)

	// Create partner+user via raw SQL to avoid circular imports
	var pid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name, email) VALUES ('person','Test','test_impl@x.com') RETURNING id`,
	).Scan(&pid))
	var uid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash) VALUES ($1,'tuser','x') RETURNING id`,
		pid,
	).Scan(&uid))

	require.NoError(t, gRepo.AssignUser(ctx, uid, adminG.ID, 0))

	got, err := impl.EffectiveGroups(ctx, uid)
	require.NoError(t, err)
	assert.Contains(t, got, adminG.ID)
	assert.Contains(t, got, userG.ID)
}
