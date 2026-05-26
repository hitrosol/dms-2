package email

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DBResolver looks up a user's primary email address via core_user → core_partner.
// core_user has no direct email column; the address lives on the linked partner row.
type DBResolver struct{ db *pgxpool.Pool }

func NewDBResolver(db *pgxpool.Pool) *DBResolver { return &DBResolver{db: db} }

func (r *DBResolver) ResolveEmail(ctx context.Context, userID int64) (string, error) {
	var em string
	err := r.db.QueryRow(ctx, `
		SELECT p.email
		  FROM core_user u
		  JOIN core_partner p ON p.id = u.partner_id
		 WHERE u.id = $1`, userID).Scan(&em)
	if err != nil {
		return "", err
	}
	if em == "" {
		return "", errors.New("email: user has no email address")
	}
	return em, nil
}

// ResolveUsername returns the user's username from core_user. Used by the
// workflow notifier to render "actor" name in transition email templates.
func (r *DBResolver) ResolveUsername(ctx context.Context, userID int64) (string, error) {
	var name string
	err := r.db.QueryRow(ctx, `SELECT username FROM core_user WHERE id = $1`, userID).Scan(&name)
	if err != nil {
		return "", err
	}
	return name, nil
}
