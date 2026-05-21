package user

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound      = errors.New("user: not found")
	ErrUsernameTaken = errors.New("user: username already in use")
	ErrPersonHasUser = errors.New("user: person already has a user")
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, personID int64, username, passwordHash string) (*User, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO core_users (person_id, username, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, person_id, username, password_hash, active, must_change_password,
		          last_login_at, failed_attempts, locked_until, created_at, updated_at
	`, personID, username, passwordHash)
	u, err := scanUser(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "core_users_username_key" {
				return nil, ErrUsernameTaken
			}
			if pgErr.ConstraintName == "core_users_person_id_key" {
				return nil, ErrPersonHasUser
			}
		}
		return nil, err
	}
	return u, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*User, error) {
	return r.queryOne(ctx, `WHERE id = $1`, id)
}
func (r *Repository) GetByUsername(ctx context.Context, username string) (*User, error) {
	return r.queryOne(ctx, `WHERE username = $1`, username)
}

func (r *Repository) queryOne(ctx context.Context, where string, args ...any) (*User, error) {
	q := `SELECT id, person_id, username, password_hash, active, must_change_password,
	             last_login_at, failed_attempts, locked_until, created_at, updated_at
	      FROM core_users ` + where
	row := r.db.QueryRow(ctx, q, args...)
	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *Repository) UpdatePasswordHash(ctx context.Context, id int64, hash string, mustChange bool) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE core_users SET password_hash=$2, must_change_password=$3, updated_at=NOW()
		WHERE id=$1
	`, id, hash, mustChange)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) RecordLoginSuccess(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE core_users SET last_login_at=NOW(), failed_attempts=0, locked_until=NULL
		WHERE id=$1`, id)
	return err
}

func (r *Repository) RecordLoginFailure(ctx context.Context, id int64, maxAttempts int, lockoutMin int) error {
	_, err := r.db.Exec(ctx, `
		UPDATE core_users SET
			failed_attempts = failed_attempts + 1,
			locked_until = CASE WHEN failed_attempts + 1 >= $2 THEN NOW() + ($3 || ' minutes')::INTERVAL ELSE locked_until END
		WHERE id=$1`, id, maxAttempts, lockoutMin)
	return err
}

func (r *Repository) SetActive(ctx context.Context, id int64, active bool) error {
	tag, err := r.db.Exec(ctx, `UPDATE core_users SET active=$2, updated_at=NOW() WHERE id=$1`, id, active)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) List(ctx context.Context, limit, offset int) ([]*User, int64, error) {
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM core_users`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, person_id, username, password_hash, active, must_change_password,
		       last_login_at, failed_attempts, locked_until, created_at, updated_at
		FROM core_users ORDER BY id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM core_users WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface{ Scan(dest ...any) error }

func scanUser(r rowScanner) (*User, error) {
	var u User
	err := r.Scan(&u.ID, &u.PersonID, &u.Username, &u.PasswordHash, &u.Active,
		&u.MustChangePassword, &u.LastLoginAt, &u.FailedAttempts, &u.LockedUntil,
		&u.CreatedAt, &u.UpdatedAt)
	return &u, err
}
