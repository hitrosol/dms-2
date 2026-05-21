//go:build integration

package person_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/person"
	"dms-2/internal/platform/testdb"
)

func TestRepository_CreateGetList(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := person.NewRepository(pool)

	p, err := repo.Create(ctx, person.CreateInput{
		FullName: "Andi Wijaya", Email: "andi@example.com",
	})
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, "andi@example.com", p.Email)

	got, err := repo.Get(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, "Andi Wijaya", got.FullName)

	list, total, err := repo.List(ctx, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, list, 1)
}

func TestRepository_Create_DuplicateEmail(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := person.NewRepository(pool)

	_, err := repo.Create(ctx, person.CreateInput{FullName: "A", Email: "dup@x.com"})
	require.NoError(t, err)
	_, err = repo.Create(ctx, person.CreateInput{FullName: "B", Email: "dup@x.com"})
	assert.ErrorIs(t, err, person.ErrEmailTaken)
}
