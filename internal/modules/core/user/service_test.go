package user

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct {
	users    map[int64]*User
	username map[string]int64
	nextID   int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{users: map[int64]*User{}, username: map[string]int64{}, nextID: 1}
}

func (f *fakeRepo) Create(_ context.Context, personID int64, username, hash string) (*User, error) {
	if _, ok := f.username[username]; ok {
		return nil, ErrUsernameTaken
	}
	u := &User{ID: f.nextID, PartnerID: personID, Username: username, PasswordHash: hash, Active: true}
	f.users[u.ID] = u
	f.username[username] = u.ID
	f.nextID++
	return u, nil
}
func (f *fakeRepo) Get(_ context.Context, id int64) (*User, error) {
	if u, ok := f.users[id]; ok { return u, nil }
	return nil, ErrNotFound
}
func (f *fakeRepo) GetByUsername(_ context.Context, username string) (*User, error) {
	if id, ok := f.username[username]; ok { return f.users[id], nil }
	return nil, ErrNotFound
}
func (f *fakeRepo) UpdatePasswordHash(_ context.Context, id int64, hash string, mustChange bool) error {
	u, ok := f.users[id]
	if !ok { return ErrNotFound }
	u.PasswordHash = hash; u.MustChangePassword = mustChange
	return nil
}
func (f *fakeRepo) List(_ context.Context, limit, offset int) ([]*User, int64, error) {
	var out []*User; for _, u := range f.users { out = append(out, u) }
	return out, int64(len(out)), nil
}
func (f *fakeRepo) SetActive(_ context.Context, id int64, active bool) error {
	u, ok := f.users[id]; if !ok { return ErrNotFound }
	u.Active = active; return nil
}
func (f *fakeRepo) Delete(_ context.Context, id int64) error {
	if _, ok := f.users[id]; !ok { return ErrNotFound }
	delete(f.users, id); return nil
}

func TestUserService_Create_PasswordHashed(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	u, err := svc.Create(context.Background(), CreateInput{PartnerID: 1, Username: "andi", Password: "longenoughpw"})
	require.NoError(t, err)
	assert.NotEqual(t, "longenoughpw", u.PasswordHash)
	assert.NotEmpty(t, u.PasswordHash)
}

func TestUserService_Create_ValidationError(t *testing.T) {
	svc := NewService(newFakeRepo())
	_, err := svc.Create(context.Background(), CreateInput{PartnerID: 1, Username: "ab", Password: "short"})
	var vErr *ValidationError
	assert.True(t, errors.As(err, &vErr))
}
