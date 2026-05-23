package user

import "time"

type User struct {
	ID                 int64
	PartnerID           int64
	Username           string
	PasswordHash       string
	Active             bool
	MustChangePassword bool
	LastLoginAt        *time.Time
	FailedAttempts     int
	LockedUntil        *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// PublicView strips secrets — what gets serialized to API responses.
type PublicView struct {
	ID                 int64      `json:"id"`
	PartnerID           int64      `json:"partner_id"`
	Username           string     `json:"username"`
	Active             bool       `json:"active"`
	MustChangePassword bool       `json:"must_change_password"`
	LastLoginAt        *time.Time `json:"last_login_at,omitempty"`
}

func (u *User) Public() PublicView {
	return PublicView{
		ID: u.ID, PartnerID: u.PartnerID, Username: u.Username,
		Active: u.Active, MustChangePassword: u.MustChangePassword,
		LastLoginAt: u.LastLoginAt,
	}
}

type CreateInput struct {
	PartnerID int64  `json:"partner_id" validate:"required"`
	Username  string `json:"username" validate:"required,min=3,max=64,alphanumunicode"`
	Password  string `json:"password" validate:"required,min=10,max=128"`
}
