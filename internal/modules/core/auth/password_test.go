package auth

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/crypto"
)

type fakeUserRepoExt struct {
	user              *user.User
	updatedHash       string
	updatedMustChange bool
	failed            int
}

func (f *fakeUserRepoExt) GetByUsername(_ context.Context, _ string) (*user.User, error) {
	if f.user == nil { return nil, user.ErrNotFound }
	return f.user, nil
}
func (f *fakeUserRepoExt) RecordLoginSuccess(_ context.Context, _ int64) error { return nil }
func (f *fakeUserRepoExt) RecordLoginFailure(_ context.Context, _ int64, _ int, _ int) error {
	f.failed++; return nil
}
func (f *fakeUserRepoExt) Get(_ context.Context, _ int64) (*user.User, error) {
	if f.user == nil { return nil, user.ErrNotFound }
	return f.user, nil
}
func (f *fakeUserRepoExt) UpdatePasswordHash(_ context.Context, _ int64, hash string, mustChange bool) error {
	f.updatedHash = hash; f.updatedMustChange = mustChange
	if f.user != nil { f.user.PasswordHash = hash }
	return nil
}

type fakeSessionRepoExt struct {
	revokedUser int64
	revokedSID  []byte
}

func (f *fakeSessionRepoExt) Create(_ context.Context, id []byte, _ int64, _ string, _ net.IP, _ time.Duration) (*session.Session, error) {
	return &session.Session{ID: id, ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (f *fakeSessionRepoExt) Revoke(_ context.Context, id []byte) error { f.revokedSID = id; return nil }
func (f *fakeSessionRepoExt) RevokeAllForUser(_ context.Context, uid int64) error {
	f.revokedUser = uid; return nil
}

func mkUserExt(t *testing.T, pwd string) *user.User {
	hash, err := crypto.HashPassword(pwd)
	require.NoError(t, err)
	return &user.User{ID: 1, Username: "andi", PasswordHash: hash, Active: true}
}

func mkSvc(t *testing.T, pwd string) (*fakeUserRepoExt, *fakeSessionRepoExt, *Service) {
	uRepo := &fakeUserRepoExt{user: mkUserExt(t, pwd)}
	sRepo := &fakeSessionRepoExt{}
	svc := NewService(uRepo, sRepo, ServiceConfig{AbsoluteTimeout: time.Hour, MaxFailedAttempts: 5, LockoutMinutes: 15})
	svc.UsePasswordOps(NewPasswordOps(uRepo, sRepo))
	return uRepo, sRepo, svc
}

func TestChangePassword_Success(t *testing.T) {
	uRepo, sRepo, svc := mkSvc(t, "currentpw1")
	err := svc.ChangePassword(context.Background(), 1, "currentpw1", "newpassword1")
	require.NoError(t, err)
	assert.True(t, crypto.VerifyPassword(uRepo.updatedHash, "newpassword1"))
	assert.False(t, uRepo.updatedMustChange)
	assert.Equal(t, int64(1), sRepo.revokedUser)
}

func TestChangePassword_WrongCurrent(t *testing.T) {
	_, _, svc := mkSvc(t, "currentpw1")
	err := svc.ChangePassword(context.Background(), 1, "wrong", "newpassword1")
	assert.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestResetPassword_GeneratesTemp(t *testing.T) {
	uRepo, sRepo, svc := mkSvc(t, "x")
	temp, err := svc.ResetPassword(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, 12, len(temp))
	assert.True(t, uRepo.updatedMustChange)
	assert.Equal(t, int64(1), sRepo.revokedUser)
}
