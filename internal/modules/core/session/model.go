package session

import (
	"net"
	"time"
)

type Session struct {
	ID          []byte // 32 random bytes
	UserID      int64
	UserAgent   *string
	IPAddress   *net.IP
	CreatedAt   time.Time
	LastSeenAt  time.Time
	ExpiresAt   time.Time
	RevokedAt   *time.Time
}

func (s *Session) IsActive(now time.Time) bool {
	return s.RevokedAt == nil && now.Before(s.ExpiresAt)
}
