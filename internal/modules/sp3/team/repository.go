package team

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sentinel errors returned by the repository. Handlers and services should
// use errors.Is to detect these.
var (
	ErrNotFound  = errors.New("team: not found")
	ErrNameTaken = errors.New("team: name already used in workspace")
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, workspaceID int64, in CreateInput) (*Team, error) {
	var t Team
	err := r.db.QueryRow(ctx, `
		INSERT INTO sp3_team (workspace_id, name, description)
		VALUES ($1, $2, $3)
		RETURNING id, workspace_id, name, description,
		          created_at, created_by, updated_at, updated_by`,
		workspaceID, in.Name, in.Description,
	).Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Description,
		&t.CreatedAt, &t.CreatedBy, &t.UpdatedAt, &t.UpdatedBy)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrNameTaken
		}
		return nil, fmt.Errorf("create team: %w", err)
	}
	return &t, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Team, error) {
	var t Team
	err := r.db.QueryRow(ctx, `
		SELECT id, workspace_id, name, description,
		       created_at, created_by, updated_at, updated_by
		  FROM sp3_team WHERE id = $1`, id,
	).Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Description,
		&t.CreatedAt, &t.CreatedBy, &t.UpdatedAt, &t.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get team: %w", err)
	}
	return &t, nil
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Team, error) {
	sets := []string{}
	args := []any{}
	idx := 1
	if in.Name != nil {
		sets = append(sets, fmt.Sprintf("name = $%d", idx))
		args = append(args, *in.Name)
		idx++
	}
	if in.Description != nil {
		sets = append(sets, fmt.Sprintf("description = $%d", idx))
		args = append(args, *in.Description)
		idx++
	}
	if len(sets) == 0 {
		return r.Get(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf("UPDATE sp3_team SET %s WHERE id = $%d", strings.Join(sets, ", "), idx)
	tag, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrNameTaken
		}
		return nil, fmt.Errorf("update team: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.Get(ctx, id)
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, "DELETE FROM sp3_team WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete team: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) ListByWorkspace(ctx context.Context, workspaceID int64) ([]*Team, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, workspace_id, name, description,
		       created_at, created_by, updated_at, updated_by
		  FROM sp3_team WHERE workspace_id = $1
		 ORDER BY name`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	defer rows.Close()
	out := []*Team{}
	for rows.Next() {
		var t Team
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Description,
			&t.CreatedAt, &t.CreatedBy, &t.UpdatedAt, &t.UpdatedBy); err != nil {
			return nil, err
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

// --- Member operations ---

func (r *Repository) AddMember(ctx context.Context, teamID, userID int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sp3_team_member (team_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, teamID, userID)
	return err
}

func (r *Repository) RemoveMember(ctx context.Context, teamID, userID int64) error {
	_, err := r.db.Exec(ctx,
		"DELETE FROM sp3_team_member WHERE team_id=$1 AND user_id=$2",
		teamID, userID)
	return err
}

func (r *Repository) ListMembers(ctx context.Context, teamID int64) ([]Member, error) {
	rows, err := r.db.Query(ctx, `
		SELECT team_id, user_id, added_at, added_by
		  FROM sp3_team_member WHERE team_id = $1`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.TeamID, &m.UserID, &m.AddedAt, &m.AddedBy); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// isUniqueViolation reports whether err is a Postgres unique-constraint
// violation (SQLSTATE 23505). Detection uses typed pgconn.PgError rather
// than string matching so constraint name changes don't silently break us.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
