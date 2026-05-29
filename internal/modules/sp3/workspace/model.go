// Package workspace implements the SP3 workspace submodule: workspace CRUD,
// membership, and per-workspace role assignments (polymorphic principal:
// user or team).
package workspace

import (
	"encoding/json"
	"time"
)

type Workspace struct {
	ID               int64           `json:"id"`
	Name             string          `json:"name"`
	Slug             string          `json:"slug"`
	Description      *string         `json:"description,omitempty"`
	NumberingPattern string          `json:"numbering_pattern"`
	DeptCode         *string         `json:"dept_code,omitempty"`
	// NumberingUsed is true when at least one document in this workspace has
	// been auto-numbered (document_number IS NOT NULL). Used by the settings
	// UI to warn that changing the pattern now will produce inconsistent
	// numbers between old and new documents.
	NumberingUsed bool            `json:"numbering_used"`
	Settings      json.RawMessage `json:"settings"`
	IsFavorite       bool            `json:"is_favorite"`
	MemberCount      int             `json:"member_count"`
	CreatedAt        time.Time       `json:"created_at"`
	CreatedBy        *int64          `json:"created_by,omitempty"`
	UpdatedAt        time.Time       `json:"updated_at"`
	UpdatedBy        *int64          `json:"updated_by,omitempty"`
}

type CreateInput struct {
	Name             string  `json:"name"              validate:"required,max=255"`
	Slug             string  `json:"slug"              validate:"required,max=120,alphanumdash"`
	Description      *string `json:"description"       validate:"omitempty,max=2000"`
	NumberingPattern *string `json:"numbering_pattern" validate:"omitempty,max=255"`
	DeptCode         *string `json:"dept_code"         validate:"omitempty,max=32"`
}

type UpdateInput struct {
	Name             *string `json:"name"              validate:"omitempty,max=255"`
	Description      *string `json:"description"       validate:"omitempty,max=2000"`
	NumberingPattern *string `json:"numbering_pattern" validate:"omitempty,max=255"`
	DeptCode         *string `json:"dept_code"         validate:"omitempty,max=32"`
}

type RoleAssignment struct {
	ID            int64     `json:"id"`
	WorkspaceID   int64     `json:"workspace_id"`
	Role          string    `json:"role"`
	PrincipalType string    `json:"principal_type"` // "user" or "team"
	PrincipalID   int64     `json:"principal_id"`
	// PrincipalName is the display name resolved for the principal: the user's
	// full name (or username) for principal_type='user', or the team name for
	// 'team'. Empty if the principal can't be resolved.
	PrincipalName     string    `json:"principal_name"`
	PrincipalUsername string    `json:"principal_username,omitempty"`
	GrantedAt         time.Time `json:"granted_at"`
	GrantedBy         *int64    `json:"granted_by,omitempty"`
}

type Member struct {
	WorkspaceID int64     `json:"workspace_id"`
	UserID      int64     `json:"user_id"`
	Username    string    `json:"username"`
	FullName    string    `json:"full_name"`
	AddedAt     time.Time `json:"added_at"`
	AddedBy     *int64    `json:"added_by,omitempty"`
}

// MentionableMember is returned by ListMentionable: a workspace member with
// just enough identity info to render in a @mention suggestion popup.
type MentionableMember struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
}

// ResolvedRoles is the result of resolving a user's roles in a workspace,
// including direct user grants merged with team-based grants.
type ResolvedRoles struct {
	WorkspaceID int64    `json:"workspace_id"`
	UserID      int64    `json:"user_id"`
	Roles       []string `json:"roles"` // distinct, sorted
}
