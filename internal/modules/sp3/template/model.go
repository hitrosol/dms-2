// Package template implements the SP3 document template library (F12).
// Templates seed initial doc content; system templates (workspace_id NULL)
// are managed via the cmd/seed-sp3-templates seed script and are immutable
// via the app. Workspace templates are CRUD-able by drafter+ in the owning
// workspace.
package template

import (
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrNotFound        = errors.New("template: not found")
	ErrForbidden       = errors.New("template: forbidden")
	ErrSystemImmutable = errors.New("template: system template is read-only")
	ErrInvalidInput    = errors.New("template: invalid input")
)

type Template struct {
	ID          int64           `json:"id"`
	WorkspaceID *int64          `json:"workspace_id,omitempty"`
	Name        string          `json:"name"`
	Type        string          `json:"type"`
	BodyJSON    json.RawMessage `json:"body_json"`
	CreatedBy   *int64          `json:"created_by,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type CreateInput struct {
	Name     string          `json:"name" validate:"required,min=1,max=200"`
	Type     string          `json:"type" validate:"required,oneof=kebijakan sop juknis"`
	BodyJSON json.RawMessage `json:"body_json" validate:"required"`
}

type UpdateInput struct {
	Name     *string          `json:"name" validate:"omitempty,min=1,max=200"`
	Type     *string          `json:"type" validate:"omitempty,oneof=kebijakan sop juknis"`
	BodyJSON *json.RawMessage `json:"body_json"`
}
