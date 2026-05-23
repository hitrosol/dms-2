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
	Get(ctx context.Context, id int64) (*user.User, error)
	RecordLoginSuccess(ctx context.Context, id int64) error
	RecordLoginFailure(ctx context.Context, id int64, maxAttempts, lockoutMin int) error
}

type SessionRepoAPI interface {
	Create(ctx context.Context, id []byte, userID int64, ua string, ip net.IP, ttl time.Duration) (*session.Session, error)
}

type UserRepoPasswordAPI interface {
	UserRepoAPI
	UpdatePasswordHash(ctx context.Context, id int64, hash string, mustChange bool) error
}

type SessionRepoExtendedAPI interface {
	SessionRepoAPI
	Revoke(ctx context.Context, id []byte) error
	RevokeAllForUser(ctx context.Context, userID int64) error
}

type ServiceConfig struct {
	AbsoluteTimeout    time.Duration
	MaxFailedAttempts  int
	LockoutMinutes     int
}

type PasswordOps struct {
	users    UserRepoPasswordAPI
	sessions SessionRepoExtendedAPI
}

func NewPasswordOps(u UserRepoPasswordAPI, s SessionRepoExtendedAPI) *PasswordOps {
	return &PasswordOps{users: u, sessions: s}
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

func (s *Service) UsePasswordOps(p *PasswordOps) { s.passwords = p }

// PasswordsForLogout exposes the session-revoke surface for logout in handler.
func (s *Service) Sessions() SessionRepoExtendedAPI {
	if s.passwords != nil {
		return s.passwords.sessions
	}
	return nil
}

type LoginResult struct {
	UserID             int64
	SessionID          []byte
	MustChangePassword bool
}

func (s *Service) Login(ctx context.Context, username, password, ua string, ip net.IP) (*LoginResult, error) {
	u, err := s.users.GetByUsername(ctx, username)
	if err != nil {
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

// GetUser fetches the user by ID via the shared repository. Used by the
// /auth/me endpoint to populate frontend identity.
func (s *Service) GetUser(ctx context.Context, id int64) (*user.User, error) {
	return s.users.Get(ctx, id)
}

func (s *Service) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	if s.passwords == nil {
		return errors.New("auth: password ops not wired")
	}
	u, err := s.passwords.users.Get(ctx, userID)
	if err != nil {
		return err
	}
	if !crypto.VerifyPassword(u.PasswordHash, current) {
		return ErrInvalidCredentials
	}
	hash, err := crypto.HashPassword(next)
	if err != nil {
		return err
	}
	if err := s.passwords.users.UpdatePasswordHash(ctx, userID, hash, false); err != nil {
		return err
	}
	return s.passwords.sessions.RevokeAllForUser(ctx, userID)
}

func (s *Service) ResetPassword(ctx context.Context, userID int64) (string, error) {
	if s.passwords == nil {
		return "", errors.New("auth: password ops not wired")
	}
	temp, err := crypto.RandomBase64URL(9) // produces 12 chars
	if err != nil {
		return "", err
	}
	if len(temp) > 12 {
		temp = temp[:12]
	}
	hash, err := crypto.HashPassword(temp)
	if err != nil {
		return "", err
	}
	if err := s.passwords.users.UpdatePasswordHash(ctx, userID, hash, true); err != nil {
		return "", err
	}
	if err := s.passwords.sessions.RevokeAllForUser(ctx, userID); err != nil {
		return "", err
	}
	return temp, nil
}
