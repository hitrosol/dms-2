package team

import "time"

// Team represents a named group of users inside a workspace. Teams are the
// "group principal" target for sp3_workspace_role_assignment when a role is
// granted to a team rather than a specific user.
type Team struct {
	ID          int64     `json:"id"`
	WorkspaceID int64     `json:"workspace_id"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	CreatedBy   *int64    `json:"created_by,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
	UpdatedBy   *int64    `json:"updated_by,omitempty"`
}

type CreateInput struct {
	Name        string  `json:"name"        validate:"required,max=150"`
	Description *string `json:"description" validate:"omitempty,max=2000"`
}

type UpdateInput struct {
	Name        *string `json:"name"        validate:"omitempty,max=150"`
	Description *string `json:"description" validate:"omitempty,max=2000"`
}

// Member is a (team, user) pair recorded in sp3_team_member. AddedAt/AddedBy
// come from the standard audit columns set by the global trigger.
type Member struct {
	TeamID  int64     `json:"team_id"`
	UserID  int64     `json:"user_id"`
	AddedAt time.Time `json:"added_at"`
	AddedBy *int64    `json:"added_by,omitempty"`
}
