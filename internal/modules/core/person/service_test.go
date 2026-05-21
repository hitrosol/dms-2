package person

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct {
	created []CreateInput
	people  map[int64]*Person
	emails  map[string]int64
	nextID  int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{people: map[int64]*Person{}, emails: map[string]int64{}, nextID: 1}
}

func (f *fakeRepo) Create(_ context.Context, in CreateInput) (*Person, error) {
	if _, ok := f.emails[in.Email]; ok {
		return nil, ErrEmailTaken
	}
	p := &Person{ID: f.nextID, FullName: in.FullName, Email: in.Email, Lang: "id", Timezone: "Asia/Jakarta", Active: true}
	f.people[p.ID] = p
	f.emails[p.Email] = p.ID
	f.created = append(f.created, in)
	f.nextID++
	return p, nil
}

func (f *fakeRepo) Get(_ context.Context, id int64) (*Person, error) {
	if p, ok := f.people[id]; ok {
		return p, nil
	}
	return nil, ErrNotFound
}
func (f *fakeRepo) GetByEmail(_ context.Context, email string) (*Person, error) {
	if id, ok := f.emails[email]; ok {
		return f.people[id], nil
	}
	return nil, ErrNotFound
}
func (f *fakeRepo) List(_ context.Context, limit, offset int) ([]*Person, int64, error) {
	var out []*Person
	for _, p := range f.people {
		out = append(out, p)
	}
	return out, int64(len(out)), nil
}
func (f *fakeRepo) Update(_ context.Context, id int64, _ UpdateInput) (*Person, error) {
	if p, ok := f.people[id]; ok {
		return p, nil
	}
	return nil, ErrNotFound
}
func (f *fakeRepo) Delete(_ context.Context, id int64) error {
	if _, ok := f.people[id]; !ok {
		return ErrNotFound
	}
	delete(f.people, id)
	return nil
}

func TestService_Create_ValidatesInput(t *testing.T) {
	svc := NewService(newFakeRepo())
	_, err := svc.Create(context.Background(), CreateInput{FullName: "x", Email: "not-an-email"})
	require.Error(t, err)
	var vErr *ValidationError
	assert.True(t, errors.As(err, &vErr))
}

func TestService_Create_Success(t *testing.T) {
	svc := NewService(newFakeRepo())
	p, err := svc.Create(context.Background(), CreateInput{FullName: "Andi", Email: "andi@x.com"})
	require.NoError(t, err)
	assert.Equal(t, "andi@x.com", p.Email)
}

func TestService_Create_DuplicateEmailPropagates(t *testing.T) {
	repo := newFakeRepo()
	_, _ = repo.Create(context.Background(), CreateInput{FullName: "Alice", Email: "dup@x.com"})
	svc := NewService(repo)
	_, err := svc.Create(context.Background(), CreateInput{FullName: "Bob", Email: "dup@x.com"})
	assert.ErrorIs(t, err, ErrEmailTaken)
}
