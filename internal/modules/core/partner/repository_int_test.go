//go:build integration

package partner_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/partner"
	"dms-2/internal/platform/testdb"
)

func ptr[T any](v T) *T { return &v }

func setupRepo(t *testing.T) *partner.Repository {
	t.Helper()
	pool := testdb.New(t)
	return partner.NewRepository(pool)
}

func TestCreatePerson(t *testing.T) {
	repo := setupRepo(t)
	p, err := repo.Create(context.Background(), partner.CreateInput{
		Kind: partner.KindPerson, Name: "Budi", Email: ptr("b@x.com"),
		Person: &partner.PersonFieldsInput{Gender: ptr("male"), BirthDate: ptr("1985-03-15")},
	})
	require.NoError(t, err)
	assert.NotZero(t, p.ID)
	assert.Equal(t, partner.KindPerson, p.Kind)
	assert.Equal(t, "male", *p.Gender)
}

func TestCreateOrg(t *testing.T) {
	repo := setupRepo(t)
	p, err := repo.Create(context.Background(), partner.CreateInput{
		Kind: partner.KindOrganization, Name: "PT Maju",
		Org:  &partner.OrgFieldsInput{LegalForm: ptr("PT")},
	})
	require.NoError(t, err)
	assert.Equal(t, "PT", *p.LegalForm)
}

func TestListFilterKind(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	_, _ = repo.Create(ctx, partner.CreateInput{Kind: partner.KindPerson, Name: "A"})
	_, _ = repo.Create(ctx, partner.CreateInput{Kind: partner.KindPerson, Name: "B"})
	_, _ = repo.Create(ctx, partner.CreateInput{Kind: partner.KindOrganization, Name: "PT X", Org: &partner.OrgFieldsInput{}})

	kp := partner.KindPerson
	list, err := repo.List(ctx, partner.ListFilter{Kind: &kp})
	require.NoError(t, err)
	assert.Len(t, list, 2)
}

func TestUpdatePartial(t *testing.T) {
	repo := setupRepo(t)
	ctx := context.Background()
	p, _ := repo.Create(ctx, partner.CreateInput{Kind: partner.KindPerson, Name: "Budi"})

	updated, err := repo.Update(ctx, p.ID, partner.UpdateInput{Email: ptr("new@x.com")})
	require.NoError(t, err)
	assert.Equal(t, "new@x.com", *updated.Email)
	assert.Equal(t, "Budi", updated.Name) // unchanged
}

