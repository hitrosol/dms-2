package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// Insert writes a single audit row. Errors return; caller decides whether
// to swallow (audit.Service does).
func (r *Repository) Insert(ctx context.Context, e Entry, actorUserID *int64, actorUsername *string, ip *net.IP, ua *string) error {
	var meta []byte
	if e.Metadata != nil {
		b, err := json.Marshal(e.Metadata)
		if err != nil {
			return fmt.Errorf("audit marshal metadata: %w", err)
		}
		meta = b
	}
	var ipStr any
	if ip != nil {
		ipStr = ip.String()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO sp3_audit_log
			(actor_user_id, actor_username, workspace_id, document_id, action,
			 target_kind, target_id, metadata, ip_address, user_agent, success, error_message)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	`, actorUserID, actorUsername, e.WorkspaceID, e.DocumentID, e.Action,
		nullIfEmpty(e.TargetKind), e.TargetID, meta, ipStr, ua, e.Success, nullIfEmpty(e.ErrorMessage))
	if err != nil {
		return fmt.Errorf("audit insert: %w", err)
	}
	return nil
}

// List returns rows matching params, ordered by id DESC, with cursor pagination.
func (r *Repository) List(ctx context.Context, p ListParams) ([]Row, error) {
	limit := p.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	var conds []string
	var args []any
	add := func(cond string, val any) {
		args = append(args, val)
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}
	if p.WorkspaceID != nil {
		add("workspace_id = $%d", *p.WorkspaceID)
	}
	if len(p.WorkspaceIDs) > 0 {
		add("workspace_id = ANY($%d)", p.WorkspaceIDs)
	}
	if p.DocumentID != nil {
		add("document_id = $%d", *p.DocumentID)
	}
	if p.ActorUserID != nil {
		add("actor_user_id = $%d", *p.ActorUserID)
	}
	if p.Action != "" {
		add("action = $%d", p.Action)
	}
	if p.ActionPrefix != "" {
		add("action LIKE $%d", p.ActionPrefix+"%")
	}
	if p.From != nil {
		add("occurred_at >= $%d", *p.From)
	}
	if p.To != nil {
		add("occurred_at < $%d", *p.To)
	}
	if p.Cursor > 0 {
		add("id < $%d", p.Cursor)
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	q := fmt.Sprintf(`
		SELECT id, occurred_at, actor_user_id, actor_username, workspace_id, document_id,
		       action, target_kind, target_id, metadata, host(ip_address)::text, user_agent,
		       success, error_message
		FROM sp3_audit_log
		%s
		ORDER BY id DESC
		LIMIT $%d
	`, where, len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("audit list: %w", err)
	}
	defer rows.Close()

	var out []Row
	for rows.Next() {
		var rec Row
		var ipStr *string
		var meta []byte
		if err := rows.Scan(&rec.ID, &rec.OccurredAt, &rec.ActorUserID, &rec.ActorUsername,
			&rec.WorkspaceID, &rec.DocumentID, &rec.Action, &rec.TargetKind, &rec.TargetID,
			&meta, &ipStr, &rec.UserAgent, &rec.Success, &rec.ErrorMessage); err != nil {
			return nil, err
		}
		if ipStr != nil {
			ip := net.ParseIP(*ipStr)
			rec.IPAddress = &ip
		}
		if len(meta) > 0 {
			rec.Metadata = json.RawMessage(meta)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
