package person

import "time"

type Person struct {
	ID        int64
	FullName  string
	Email     string
	Phone     *string
	AvatarURL *string
	Lang      string
	Timezone  string
	Active    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type CreateInput struct {
	FullName string  `validate:"required,min=2,max=255"`
	Email    string  `validate:"required,email,max=255"`
	Phone    *string `validate:"omitempty,max=50"`
	Lang     string  `validate:"omitempty,oneof=id en"`
	Timezone string  `validate:"omitempty,max=50"`
}

type UpdateInput struct {
	FullName  *string `validate:"omitempty,min=2,max=255"`
	Email     *string `validate:"omitempty,email,max=255"`
	Phone     *string `validate:"omitempty,max=50"`
	AvatarURL *string
	Lang      *string `validate:"omitempty,oneof=id en"`
	Timezone  *string `validate:"omitempty,max=50"`
	Active    *bool
}
