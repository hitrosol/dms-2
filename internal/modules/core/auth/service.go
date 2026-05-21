// Package auth orchestrates login, logout, password reset, and password change.
package auth

import (
	"context"
	"errors"
	"net"
	"time"

	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/crypto"
)

var (
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrLocked             = errors.New("auth: account locked")
)

type UserRepoAPI interface {
	GetByUsername(ctx context.Context, username string) (*user.User, error)
	RecordLoginSuccess(ctx context.Context, id int64) error
	RecordLoginFailure(ctx context.Context, id int64, maxAttempts, lockoutMin int) error
}

type SessionRepoAPI interface {
	Create(ctx context.Context, id []byte, userID int64, ua string, ip net.IP, ttl time.Duration) (*session.Session, error)
}

type ServiceConfig struct {
	AbsoluteTimeout   time.Duration
	MaxFailedAttempts int
	LockoutMinutes    int
}

type Service struct {
	users     UserRepoAPI
	sessions  SessionRepoAPI
	cfg       ServiceConfig
	passwords *PasswordOps
}

func NewService(u UserRepoAPI, s SessionRepoAPI, cfg ServiceConfig) *Service {
	return &Service{users: u, sessions: s, cfg: cfg}
}

type LoginResult struct {
	UserID             int64
	SessionID          []byte
	MustChangePassword bool
}

func (s *Service) Login(ctx context.Context, username, password, ua string, ip net.IP) (*LoginResult, error) {
	u, err := s.users.GetByUsername(ctx, username)
	if err != nil {
		// Always run a dummy bcrypt to avoid timing oracle on username
		_ = crypto.VerifyPassword("$2a$12$abcdefghijklmnopqrstuv", password)
		return nil, ErrInvalidCredentials
	}
	if u.LockedUntil != nil && time.Now().Before(*u.LockedUntil) {
		return nil, ErrLocked
	}
	if !u.Active {
		return nil, ErrInvalidCredentials
	}
	if !crypto.VerifyPassword(u.PasswordHash, password) {
		_ = s.users.RecordLoginFailure(ctx, u.ID, s.cfg.MaxFailedAttempts, s.cfg.LockoutMinutes)
		return nil, ErrInvalidCredentials
	}

	sid, err := crypto.RandomBytes(32)
	if err != nil {
		return nil, err
	}
	if _, err := s.sessions.Create(ctx, sid, u.ID, ua, ip, s.cfg.AbsoluteTimeout); err != nil {
		return nil, err
	}
	_ = s.users.RecordLoginSuccess(ctx, u.ID)

	return &LoginResult{UserID: u.ID, SessionID: sid, MustChangePassword: u.MustChangePassword}, nil
}

// PasswordOps is a forward declaration; populated in Task 26.
type PasswordOps struct{}
