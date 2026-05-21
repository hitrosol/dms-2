package group

import "time"

type Group struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	IsSystem    bool      `json:"is_system"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreateInput struct {
	Code        string  `validate:"required,min=2,max=100"`
	Name        string  `validate:"required,min=2,max=255"`
	Description *string `validate:"omitempty,max=1000"`
}

type UpdateInput struct {
	Name        *string `validate:"omitempty,min=2,max=255"`
	Description *string `validate:"omitempty,max=1000"`
}
