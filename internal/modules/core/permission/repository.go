package permission

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Upsert(ctx context.Context, p Permission) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_permissions (code, module, resource, action, description)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (code) DO UPDATE SET
			module = EXCLUDED.module,
			resource = EXCLUDED.resource,
			action = EXCLUDED.action,
			description = EXCLUDED.description
	`, p.Code, p.Module, p.Resource, p.Action, p.Description)
	return err
}

func (r *Repository) List(ctx context.Context) ([]Permission, error) {
	rows, err := r.db.Query(ctx, `SELECT code, module, resource, action, description, created_at FROM core_permissions ORDER BY code`)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Permission
	for rows.Next() {
		var p Permission
		if err := rows.Scan(&p.Code, &p.Module, &p.Resource, &p.Action, &p.Description, &p.CreatedAt); err != nil { return nil, err }
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repository) GrantToGroup(ctx context.Context, groupID int64, code string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO core_group_permissions (group_id, permission_code) VALUES ($1,$2) ON CONFLICT DO NOTHING`, groupID, code)
	return err
}

func (r *Repository) RevokeFromGroup(ctx context.Context, groupID int64, code string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM core_group_permissions WHERE group_id=$1 AND permission_code=$2`, groupID, code)
	return err
}

func (r *Repository) ListForGroup(ctx context.Context, groupID int64) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT permission_code FROM core_group_permissions WHERE group_id=$1 ORDER BY permission_code`, groupID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil { return nil, err }
		out = append(out, c)
	}
	return out, rows.Err()
}
