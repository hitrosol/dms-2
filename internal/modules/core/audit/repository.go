package audit

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Insert(ctx context.Context, e Entry) error {
	var meta []byte
	if e.Metadata != nil {
		b, _ := json.Marshal(e.Metadata)
		meta = b
	}
	var ip any
	if e.IPAddress != nil {
		ip = e.IPAddress.String()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_audit_log
			(occurred_at, user_id, module, action, resource_type, resource_id, ip_address, user_agent, metadata, success, error_message)
		VALUES (NOW(),$1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, e.UserID, e.Module, e.Action, e.ResourceType, e.ResourceID, ip, e.UserAgent, meta, e.Success, e.ErrorMessage)
	return err
}

type ListParams struct {
	UserID *int64
	Module string
	Action string
	From   *time.Time
	To     *time.Time
	Cursor string
	Limit  int
}

func (r *Repository) List(ctx context.Context, p ListParams) ([]*Entry, string, error) {
	limit := p.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	cursorClause := ""
	args := []any{p.UserID, nullIfEmpty(p.Module), nullIfEmpty(p.Action), limit}
	if p.Cursor != "" {
		cursorID, err := strconv.ParseInt(p.Cursor, 10, 64)
		if err == nil {
			cursorClause = ` AND id < $5`
			args = append(args, cursorID)
		}
	}
	q := `
		SELECT id, occurred_at, user_id, module, action, resource_type, resource_id, host(ip_address)::text, user_agent, metadata, success, error_message
		FROM core_audit_log
		WHERE ($1::BIGINT IS NULL OR user_id = $1)
		  AND ($2::TEXT IS NULL OR module = $2)
		  AND ($3::TEXT IS NULL OR action = $3)
		  ` + cursorClause + `
		ORDER BY id DESC LIMIT $4
	`
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil { return nil, "", err }
	defer rows.Close()

	var out []*Entry
	var lastID int64
	for rows.Next() {
		var e Entry
		var ipStr *string
		var meta []byte
		if err := rows.Scan(&e.ID, &e.OccurredAt, &e.UserID, &e.Module, &e.Action,
			&e.ResourceType, &e.ResourceID, &ipStr, &e.UserAgent, &meta, &e.Success, &e.ErrorMessage); err != nil {
			return nil, "", err
		}
		if ipStr != nil {
			ip := net.ParseIP(*ipStr)
			e.IPAddress = &ip
		}
		if len(meta) > 0 {
			_ = json.Unmarshal(meta, &e.Metadata)
		}
		out = append(out, &e)
		lastID = e.ID
	}
	nextCursor := ""
	if len(out) == limit {
		nextCursor = strconv.FormatInt(lastID, 10)
	}
	return out, nextCursor, rows.Err()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

var _ pgx.Rows
