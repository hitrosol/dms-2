package auth

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/crypto"
)

type fakeUserRepo struct {
	user   *user.User
	failed int
}

func (f *fakeUserRepo) GetByUsername(_ context.Context, _ string) (*user.User, error) {
	if f.user == nil {
		return nil, user.ErrNotFound
	}
	return f.user, nil
}
func (f *fakeUserRepo) Get(_ context.Context, _ int64) (*user.User, error) {
	if f.user == nil {
		return nil, user.ErrNotFound
	}
	return f.user, nil
}
func (f *fakeUserRepo) RecordLoginSuccess(_ context.Context, _ int64) error { return nil }
func (f *fakeUserRepo) RecordLoginFailure(_ context.Context, _ int64, _ int, _ int) error {
	f.failed++
	return nil
}

type fakeSessionRepo struct {
	created bool
	id      []byte
}

func (f *fakeSessionRepo) Create(_ context.Context, id []byte, _ int64, _ string, _ net.IP, _ time.Duration) (*session.Session, error) {
	f.created = true
	f.id = id
	return &session.Session{ID: id, UserID: 1, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func mkUser(t *testing.T, password string) *user.User {
	hash, err := crypto.HashPassword(password)
	require.NoError(t, err)
	return &user.User{ID: 1, Username: "andi", PasswordHash: hash, Active: true}
}

func TestLogin_Success(t *testing.T) {
	uRepo := &fakeUserRepo{user: mkUser(t, "longenoughpw")}
	sRepo := &fakeSessionRepo{}
	svc := NewService(uRepo, sRepo, ServiceConfig{
		AbsoluteTimeout: time.Hour, MaxFailedAttempts: 5, LockoutMinutes: 15,
	})
	res, err := svc.Login(context.Background(), "andi", "longenoughpw", "agent", nil)
	require.NoError(t, err)
	assert.True(t, sRepo.created)
	assert.NotEmpty(t, res.SessionID)
}

func TestLogin_BadPassword(t *testing.T) {
	uRepo := &fakeUserRepo{user: mkUser(t, "longenoughpw")}
	sRepo := &fakeSessionRepo{}
	svc := NewService(uRepo, sRepo, ServiceConfig{AbsoluteTimeout: time.Hour, MaxFailedAttempts: 5, LockoutMinutes: 15})
	_, err := svc.Login(context.Background(), "andi", "wrong", "", nil)
	assert.ErrorIs(t, err, ErrInvalidCredentials)
	assert.Equal(t, 1, uRepo.failed)
}

func TestLogin_UserNotFoundReturnsGeneric(t *testing.T) {
	svc := NewService(&fakeUserRepo{}, &fakeSessionRepo{}, ServiceConfig{AbsoluteTimeout: time.Hour})
	_, err := svc.Login(context.Background(), "nobody", "x", "", nil)
	assert.True(t, errors.Is(err, ErrInvalidCredentials))
}

func TestLogin_LockedReturnsLocked(t *testing.T) {
	u := mkUser(t, "longenoughpw")
	until := time.Now().Add(15 * time.Minute)
	u.LockedUntil = &until
	svc := NewService(&fakeUserRepo{user: u}, &fakeSessionRepo{}, ServiceConfig{AbsoluteTimeout: time.Hour})
	_, err := svc.Login(context.Background(), "andi", "longenoughpw", "", nil)
	assert.ErrorIs(t, err, ErrLocked)
}

func TestLogin_InactiveReturnsInactive(t *testing.T) {
	u := mkUser(t, "longenoughpw")
	u.Active = false
	svc := NewService(&fakeUserRepo{user: u}, &fakeSessionRepo{}, ServiceConfig{AbsoluteTimeout: time.Hour})
	_, err := svc.Login(context.Background(), "andi", "longenoughpw", "", nil)
	assert.ErrorIs(t, err, ErrInvalidCredentials)
}
