package group

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound  = errors.New("group: not found")
	ErrCodeTaken = errors.New("group: code already used")
	ErrIsSystem  = errors.New("group: cannot modify system group")
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, in CreateInput) (*Group, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO core_groups (code, name, description) VALUES ($1,$2,$3)
		RETURNING id, code, name, description, is_system, created_at, updated_at
	`, in.Code, in.Name, in.Description)
	g, err := scan(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrCodeTaken
		}
		return nil, err
	}
	return g, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Group, error) {
	return r.queryOne(ctx, "id=$1", id)
}
func (r *Repository) GetByCode(ctx context.Context, code string) (*Group, error) {
	return r.queryOne(ctx, "code=$1", code)
}

func (r *Repository) queryOne(ctx context.Context, where string, args ...any) (*Group, error) {
	row := r.db.QueryRow(ctx,
		`SELECT id, code, name, description, is_system, created_at, updated_at FROM core_groups WHERE `+where, args...)
	g, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return g, err
}

func (r *Repository) List(ctx context.Context) ([]*Group, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, code, name, description, is_system, created_at, updated_at FROM core_groups ORDER BY code`)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Group
	for rows.Next() {
		g, err := scan(rows); if err != nil { return nil, err }
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Group, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE core_groups SET
			name        = COALESCE($2, name),
			description = COALESCE($3, description),
			updated_at  = NOW()
		WHERE id = $1
		RETURNING id, code, name, description, is_system, created_at, updated_at
	`, id, in.Name, in.Description)
	g, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return g, err
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	var isSystem bool
	if err := r.db.QueryRow(ctx, `SELECT is_system FROM core_groups WHERE id=$1`, id).Scan(&isSystem); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return ErrNotFound }
		return err
	}
	if isSystem { return ErrIsSystem }
	tag, err := r.db.Exec(ctx, `DELETE FROM core_groups WHERE id=$1`, id)
	if err != nil { return err }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

func (r *Repository) AssignUser(ctx context.Context, userID, groupID, grantedBy int64) error {
	var gbArg any = grantedBy
	if grantedBy == 0 { gbArg = nil }
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_user_groups (user_id, group_id, granted_by) VALUES ($1,$2,$3)
		ON CONFLICT DO NOTHING
	`, userID, groupID, gbArg)
	return err
}

func (r *Repository) RevokeUser(ctx context.Context, userID, groupID int64) error {
	_, err := r.db.Exec(ctx, `DELETE FROM core_user_groups WHERE user_id=$1 AND group_id=$2`, userID, groupID)
	return err
}

func (r *Repository) ListUserGroups(ctx context.Context, userID int64) ([]*Group, error) {
	rows, err := r.db.Query(ctx, `
		SELECT g.id, g.code, g.name, g.description, g.is_system, g.created_at, g.updated_at
		FROM core_groups g JOIN core_user_groups ug ON g.id=ug.group_id WHERE ug.user_id=$1
		ORDER BY g.code
	`, userID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Group
	for rows.Next() {
		g, err := scan(rows); if err != nil { return nil, err }
		out = append(out, g)
	}
	return out, rows.Err()
}

type rowScanner interface{ Scan(...any) error }

func scan(r rowScanner) (*Group, error) {
	var g Group
	err := r.Scan(&g.ID, &g.Code, &g.Name, &g.Description, &g.IsSystem, &g.CreatedAt, &g.UpdatedAt)
	if err != nil { return nil, err }
	return &g, nil
}
