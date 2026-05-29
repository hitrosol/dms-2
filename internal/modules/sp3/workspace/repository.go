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
		INSERT INTO sp3_workspace (name, slug, description, numbering_pattern, dept_code)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, name, slug, description, numbering_pattern, dept_code, settings_json,
		          created_at, created_by, updated_at, updated_by`,
		in.Name, in.Slug, in.Description, pattern, in.DeptCode,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Description,
		&ws.NumberingPattern, &ws.DeptCode, &ws.Settings,
		&ws.CreatedAt, &ws.CreatedBy, &ws.UpdatedAt, &ws.UpdatedBy)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrSlugTaken
		}
		return nil, fmt.Errorf("create workspace: %w", err)
	}
	ws.IsFavorite = false
	ws.MemberCount = 0
	return &ws, nil
}

// Get fetches a workspace and includes the current user's favorite flag
// and the workspace's member count.
// Pass userID=0 to skip the favorite lookup (always false).
func (r *Repository) Get(ctx context.Context, id, userID int64) (*Workspace, error) {
	var ws Workspace
	err := r.db.QueryRow(ctx, `
		SELECT w.id, w.name, w.slug, w.description, w.numbering_pattern, w.dept_code, w.settings_json,
		       w.created_at, w.created_by, w.updated_at, w.updated_by,
		       (f.user_id IS NOT NULL) AS is_favorite,
		       (SELECT COUNT(*) FROM sp3_workspace_member m WHERE m.workspace_id = w.id) AS member_count,
		       EXISTS(SELECT 1 FROM sp3_document d WHERE d.workspace_id = w.id AND d.document_number IS NOT NULL) AS numbering_used
		  FROM sp3_workspace w
		  LEFT JOIN sp3_workspace_favorite f
		         ON f.workspace_id = w.id AND f.user_id = $2
		 WHERE w.id = $1`, id, userID,
	).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.Description,
		&ws.NumberingPattern, &ws.DeptCode, &ws.Settings,
		&ws.CreatedAt, &ws.CreatedBy, &ws.UpdatedAt, &ws.UpdatedBy,
		&ws.IsFavorite, &ws.MemberCount, &ws.NumberingUsed)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get workspace: %w", err)
	}
	return &ws, nil
}

func (r *Repository) Update(ctx context.Context, id, userID int64, in UpdateInput) (*Workspace, error) {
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
	if in.DeptCode != nil {
		sets = append(sets, fmt.Sprintf("dept_code = $%d", idx))
		// Empty string normalized to NULL — keeps {DEPT} rendering predictable.
		if *in.DeptCode == "" {
			args = append(args, nil)
		} else {
			args = append(args, *in.DeptCode)
		}
		idx++
	}
	if len(sets) == 0 {
		return r.Get(ctx, id, userID)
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
	return r.Get(ctx, id, userID)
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

// ListForUser returns workspaces where the user is a member, with is_favorite
// flag and total member_count populated.
func (r *Repository) ListForUser(ctx context.Context, userID int64) ([]*Workspace, error) {
	rows, err := r.db.Query(ctx, `
		SELECT w.id, w.name, w.slug, w.description, w.numbering_pattern, w.dept_code, w.settings_json,
		       w.created_at, w.created_by, w.updated_at, w.updated_by,
		       (f.user_id IS NOT NULL) AS is_favorite,
		       (SELECT COUNT(*) FROM sp3_workspace_member mc WHERE mc.workspace_id = w.id) AS member_count,
		       EXISTS(SELECT 1 FROM sp3_document d WHERE d.workspace_id = w.id AND d.document_number IS NOT NULL) AS numbering_used
		  FROM sp3_workspace w
		  JOIN sp3_workspace_member m ON m.workspace_id = w.id
		  LEFT JOIN sp3_workspace_favorite f
		         ON f.workspace_id = w.id AND f.user_id = $1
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
			&ws.NumberingPattern, &ws.DeptCode, &ws.Settings,
			&ws.CreatedAt, &ws.CreatedBy, &ws.UpdatedAt, &ws.UpdatedBy,
			&ws.IsFavorite, &ws.MemberCount, &ws.NumberingUsed); err != nil {
			return nil, err
		}
		out = append(out, &ws)
	}
	return out, rows.Err()
}

// AddFavorite idempotently marks workspace as favorite for the user.
func (r *Repository) AddFavorite(ctx context.Context, workspaceID, userID int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sp3_workspace_favorite (workspace_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, workspaceID, userID)
	return err
}

// RemoveFavorite idempotently removes a favorite (no-op if not present).
func (r *Repository) RemoveFavorite(ctx context.Context, workspaceID, userID int64) error {
	_, err := r.db.Exec(ctx,
		"DELETE FROM sp3_workspace_favorite WHERE workspace_id=$1 AND user_id=$2",
		workspaceID, userID)
	return err
}

// WorkspaceExists returns true if the row exists. Used by favorite handler
// to return 404 before touching the favorite table.
func (r *Repository) WorkspaceExists(ctx context.Context, id int64) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM sp3_workspace WHERE id = $1)", id).Scan(&exists)
	return exists, err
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
		SELECT m.workspace_id, m.user_id, m.added_at, m.added_by,
		       COALESCE(u.username, ''), COALESCE(p.name, u.username, '')
		  FROM sp3_workspace_member m
		  LEFT JOIN core_user u ON u.id = m.user_id
		  LEFT JOIN core_partner p ON p.id = u.partner_id
		 WHERE m.workspace_id = $1
		 ORDER BY COALESCE(p.name, u.username, '')`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.WorkspaceID, &m.UserID, &m.AddedAt, &m.AddedBy,
			&m.Username, &m.FullName); err != nil {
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

// ListMentionableMembers returns workspace members matching prefix `q`
// (prefix match on username and full_name, case-insensitive), capped at
// `limit`. Used by the @mention suggestion popup.
//
// q may be empty (returns top `limit` members by username, alphabetically).
// full_name is sourced from core_partner.name (the person partner linked to
// core_user). excludeUserID is excluded from results (typically the caller,
// so you don't mention yourself).
func (r *Repository) ListMentionableMembers(ctx context.Context, workspaceID int64, q string, excludeUserID int64, limit int) ([]MentionableMember, error) {
	if limit <= 0 {
		limit = 8
	}
	pat := q + "%" // prefix match — typeahead semantics, also enables btree index later
	rows, err := r.db.Query(ctx, `
		SELECT u.id, u.username, COALESCE(p.name, '') AS full_name
		  FROM sp3_workspace_member m
		  JOIN core_user u   ON u.id = m.user_id
		  LEFT JOIN core_partner p ON p.id = u.partner_id
		 WHERE m.workspace_id = $1
		   AND u.id <> $4
		   AND (u.username ILIKE $2 OR COALESCE(p.name, '') ILIKE $2)
		 ORDER BY u.username
		 LIMIT $3`,
		workspaceID, pat, limit, excludeUserID)
	if err != nil {
		return nil, fmt.Errorf("list mentionable: %w", err)
	}
	defer rows.Close()
	var out []MentionableMember
	for rows.Next() {
		var m MentionableMember
		if err := rows.Scan(&m.UserID, &m.Username, &m.FullName); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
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
		SELECT ra.id, ra.workspace_id, ra.role::text, ra.principal_type::text, ra.principal_id,
		       ra.granted_at, ra.granted_by,
		       CASE ra.principal_type
		         WHEN 'user' THEN COALESCE(p.name, u.username, '')
		         WHEN 'team' THEN COALESCE(t.name, '')
		         ELSE ''
		       END AS principal_name,
		       COALESCE(u.username, '') AS principal_username
		  FROM sp3_workspace_role_assignment ra
		  LEFT JOIN core_user u ON ra.principal_type = 'user' AND u.id = ra.principal_id
		  LEFT JOIN core_partner p ON p.id = u.partner_id
		  LEFT JOIN sp3_team t ON ra.principal_type = 'team' AND t.id = ra.principal_id
		 WHERE ra.workspace_id = $1
		 ORDER BY ra.role, ra.principal_type, principal_name`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoleAssignment{}
	for rows.Next() {
		var ra RoleAssignment
		if err := rows.Scan(&ra.ID, &ra.WorkspaceID, &ra.Role, &ra.PrincipalType,
			&ra.PrincipalID, &ra.GrantedAt, &ra.GrantedBy,
			&ra.PrincipalName, &ra.PrincipalUsername); err != nil {
			return nil, err
		}
		out = append(out, ra)
	}
	return out, rows.Err()
}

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

// ListRoleMembers returns distinct user_ids that have `role` in the workspace,
// expanding `principal_type='team'` grants to their members. Used by the
// F15 workflow notifier and other recipient-fanout flows.
func (r *Repository) ListRoleMembers(ctx context.Context, workspaceID int64, role string) ([]int64, error) {
	rows, err := r.db.Query(ctx, `
		SELECT principal_id AS user_id
		  FROM sp3_workspace_role_assignment
		 WHERE workspace_id = $1 AND role = $2 AND principal_type = 'user'
		UNION
		SELECT tm.user_id
		  FROM sp3_workspace_role_assignment ra
		  JOIN sp3_team_member tm ON tm.team_id = ra.principal_id
		 WHERE ra.workspace_id = $1 AND ra.role = $2 AND ra.principal_type = 'team'`,
		workspaceID, role)
	if err != nil {
		return nil, fmt.Errorf("list role members: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var u int64
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
