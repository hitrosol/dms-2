package workspace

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
	ErrNotFound  = errors.New("workspace: not found")
	ErrSlugTaken = errors.New("workspace: slug already used")
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, in CreateInput) (*Workspace, error) {
	pattern := "{TYPE}/{DEPT}/{YYYY}/{NNN}"
	if in.NumberingPattern != nil && *in.NumberingPattern != "" {
		pattern = *in.NumberingPattern
	}
	var ws Workspace
	err := r.db.QueryRow(ctx, `
		INSERT INTO sp3_workspace (name, slug, description, numbering_pattern)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, slug, description, numbering_pattern, settings_json,
		          created_at, created_by, updated_at, updated_by`,
		in.Name, in.Slug, in.Description, pattern,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Description,
		&ws.NumberingPattern, &ws.Settings,
		&ws.CreatedAt, &ws.CreatedBy, &ws.UpdatedAt, &ws.UpdatedBy)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrSlugTaken
		}
		return nil, fmt.Errorf("create workspace: %w", err)
	}
	return &ws, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Workspace, error) {
	var ws Workspace
	err := r.db.QueryRow(ctx, `
		SELECT id, name, slug, description, numbering_pattern, settings_json,
		       created_at, created_by, updated_at, updated_by
		  FROM sp3_workspace WHERE id = $1`, id,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Description,
		&ws.NumberingPattern, &ws.Settings,
		&ws.CreatedAt, &ws.CreatedBy, &ws.UpdatedAt, &ws.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get workspace: %w", err)
	}
	return &ws, nil
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Workspace, error) {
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
	if in.NumberingPattern != nil {
		sets = append(sets, fmt.Sprintf("numbering_pattern = $%d", idx))
		args = append(args, *in.NumberingPattern)
		idx++
	}
	if len(sets) == 0 {
		return r.Get(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf("UPDATE sp3_workspace SET %s WHERE id = $%d", strings.Join(sets, ", "), idx)
	tag, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("update workspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.Get(ctx, id)
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, "DELETE FROM sp3_workspace WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete workspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListForUser returns workspaces where the user is a member.
func (r *Repository) ListForUser(ctx context.Context, userID int64) ([]*Workspace, error) {
	rows, err := r.db.Query(ctx, `
		SELECT w.id, w.name, w.slug, w.description, w.numbering_pattern, w.settings_json,
		       w.created_at, w.created_by, w.updated_at, w.updated_by
		  FROM sp3_workspace w
		  JOIN sp3_workspace_member m ON m.workspace_id = w.id
		 WHERE m.user_id = $1
		 ORDER BY w.name`, userID)
	if err != nil {
		return nil, fmt.Errorf("list workspaces for user: %w", err)
	}
	defer rows.Close()
	out := []*Workspace{}
	for rows.Next() {
		var ws Workspace
		if err := rows.Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Description,
			&ws.NumberingPattern, &ws.Settings,
			&ws.CreatedAt, &ws.CreatedBy, &ws.UpdatedAt, &ws.UpdatedBy); err != nil {
			return nil, err
		}
		out = append(out, &ws)
	}
	return out, rows.Err()
}

// --- Member operations ---

func (r *Repository) AddMember(ctx context.Context, workspaceID, userID int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sp3_workspace_member (workspace_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, workspaceID, userID)
	return err
}

func (r *Repository) RemoveMember(ctx context.Context, workspaceID, userID int64) error {
	_, err := r.db.Exec(ctx,
		"DELETE FROM sp3_workspace_member WHERE workspace_id=$1 AND user_id=$2",
		workspaceID, userID)
	return err
}

func (r *Repository) ListMembers(ctx context.Context, workspaceID int64) ([]Member, error) {
	rows, err := r.db.Query(ctx, `
		SELECT workspace_id, user_id, added_at, added_by
		  FROM sp3_workspace_member WHERE workspace_id = $1`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.WorkspaceID, &m.UserID, &m.AddedAt, &m.AddedBy); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *Repository) IsMember(ctx context.Context, workspaceID, userID int64) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM sp3_workspace_member WHERE workspace_id=$1 AND user_id=$2)",
		workspaceID, userID).Scan(&exists)
	return exists, err
}

// --- Role assignment operations ---

func (r *Repository) GrantRole(ctx context.Context, workspaceID int64, role string,
	principalType string, principalID int64) (*RoleAssignment, error) {
	var ra RoleAssignment
	err := r.db.QueryRow(ctx, `
		INSERT INTO sp3_workspace_role_assignment
			(workspace_id, role, principal_type, principal_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (workspace_id, role, principal_type, principal_id) DO UPDATE
		SET workspace_id = EXCLUDED.workspace_id
		RETURNING id, workspace_id, role::text, principal_type::text, principal_id,
		          granted_at, granted_by`,
		workspaceID, role, principalType, principalID,
	).Scan(&ra.ID, &ra.WorkspaceID, &ra.Role, &ra.PrincipalType,
		&ra.PrincipalID, &ra.GrantedAt, &ra.GrantedBy)
	if err != nil {
		return nil, fmt.Errorf("grant role: %w", err)
	}
	return &ra, nil
}

func (r *Repository) RevokeRole(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, "DELETE FROM sp3_workspace_role_assignment WHERE id=$1", id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) ListRoleAssignments(ctx context.Context, workspaceID int64) ([]RoleAssignment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, workspace_id, role::text, principal_type::text, principal_id,
		       granted_at, granted_by
		  FROM sp3_workspace_role_assignment WHERE workspace_id = $1
		 ORDER BY role, principal_type, principal_id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoleAssignment{}
	for rows.Next() {
		var ra RoleAssignment
		if err := rows.Scan(&ra.ID, &ra.WorkspaceID, &ra.Role, &ra.PrincipalType,
			&ra.PrincipalID, &ra.GrantedAt, &ra.GrantedBy); err != nil {
			return nil, err
		}
		out = append(out, ra)
	}
	return out, rows.Err()
}

// ResolveUserRoles returns the set of roles the user holds in this workspace,
// merging direct user grants with team-based grants.
func (r *Repository) ResolveUserRoles(ctx context.Context, workspaceID, userID int64) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT role::text FROM sp3_workspace_role_assignment
		 WHERE workspace_id = $1
		   AND principal_type = 'user'
		   AND principal_id = $2
		UNION
		SELECT DISTINCT ra.role::text
		  FROM sp3_workspace_role_assignment ra
		  JOIN sp3_team_member tm ON tm.team_id = ra.principal_id
		 WHERE ra.workspace_id = $1
		   AND ra.principal_type = 'team'
		   AND tm.user_id = $2
		 ORDER BY 1`, workspaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("resolve user roles: %w", err)
	}
	defer rows.Close()
	roles := []string{}
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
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
