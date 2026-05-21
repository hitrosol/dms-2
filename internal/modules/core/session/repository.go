package session

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("session: not found")

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, id []byte, userID int64, ua string, ip net.IP, ttl time.Duration) (*Session, error) {
	expires := time.Now().Add(ttl)
	var uaArg any = ua
	if ua == "" { uaArg = nil }
	var ipArg any = nil
	if ip != nil { ipArg = ip.String() }
	row := r.db.QueryRow(ctx, `
		INSERT INTO core_sessions (id, user_id, user_agent, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, user_id, user_agent, host(ip_address)::text, created_at, last_seen_at, expires_at, revoked_at
	`, id, userID, uaArg, ipArg, expires)
	return scan(row)
}

func (r *Repository) Get(ctx context.Context, id []byte) (*Session, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, user_id, user_agent, host(ip_address)::text, created_at, last_seen_at, expires_at, revoked_at
		FROM core_sessions WHERE id=$1
	`, id)
	s, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

// TouchSeen updates last_seen_at if more than 60s have passed (cheap throttle).
func (r *Repository) TouchSeen(ctx context.Context, id []byte) error {
	_, err := r.db.Exec(ctx, `
		UPDATE core_sessions SET last_seen_at = NOW()
		WHERE id=$1 AND last_seen_at < NOW() - INTERVAL '60 seconds'
	`, id)
	return err
}

func (r *Repository) Revoke(ctx context.Context, id []byte) error {
	_, err := r.db.Exec(ctx, `UPDATE core_sessions SET revoked_at = NOW() WHERE id=$1 AND revoked_at IS NULL`, id)
	return err
}

func (r *Repository) RevokeAllForUser(ctx context.Context, userID int64) error {
	_, err := r.db.Exec(ctx, `UPDATE core_sessions SET revoked_at = NOW() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
	return err
}

func (r *Repository) ListForUser(ctx context.Context, userID int64) ([]*Session, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, user_id, user_agent, host(ip_address)::text, created_at, last_seen_at, expires_at, revoked_at
		FROM core_sessions WHERE user_id=$1 ORDER BY created_at DESC
	`, userID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Session
	for rows.Next() {
		s, err := scan(rows); if err != nil { return nil, err }
		out = append(out, s)
	}
	return out, rows.Err()
}

type rowScanner interface{ Scan(...any) error }

func scan(r rowScanner) (*Session, error) {
	var s Session
	var ipStr *string
	err := r.Scan(&s.ID, &s.UserID, &s.UserAgent, &ipStr, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &s.RevokedAt)
	if err != nil { return nil, err }
	if ipStr != nil {
		ip := net.ParseIP(*ipStr)
		s.IPAddress = &ip
	}
	return &s, nil
}
