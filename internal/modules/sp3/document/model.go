// Package document implements the SP3 document submodule: document
// metadata, working content (TipTap JSON), and revision history.
package document

import (
	"encoding/json"
	"time"
)

type Document struct {
	ID                 int64           `json:"id"`
	WorkspaceID        int64           `json:"workspace_id"`
	Title              string          `json:"title"`
	Type               string          `json:"type"`
	DocumentNumber     *string         `json:"document_number,omitempty"`
	Status             string          `json:"status"`
	WorkingContentJSON json.RawMessage `json:"working_content"`
	CreatedAt          time.Time       `json:"created_at"`
	CreatedBy          *int64          `json:"created_by,omitempty"`
	UpdatedAt          time.Time       `json:"updated_at"`
	UpdatedBy          *int64          `json:"updated_by,omitempty"`
}

type CreateInput struct {
	Title string `json:"title" validate:"required,min=1,max=500"`
	Type  string `json:"type"  validate:"required,oneof=kebijakan sop juknis"`
}

type UpdateInput struct {
	Title    *string          `json:"title,omitempty"   validate:"omitempty,min=1,max=500"`
	Content  *json.RawMessage `json:"content,omitempty"`
	SaveType *string          `json:"save_type,omitempty" validate:"omitempty,oneof=autosave manual"`
}

type RevisionSummary struct {
	ID             int64     `json:"id"`
	DocumentID     int64     `json:"document_id"`
	SavedBy        int64     `json:"saved_by"`
	SavedAt        time.Time `json:"saved_at"`
	SaveType       string    `json:"save_type"`
	WorkflowStatus string    `json:"workflow_status"`
}

type Revision struct {
	RevisionSummary
	ContentJSON json.RawMessage `json:"content"`
}
