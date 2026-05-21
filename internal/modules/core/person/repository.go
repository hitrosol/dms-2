package person

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound   = errors.New("person: not found")
	ErrEmailTaken = errors.New("person: email already in use")
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, in CreateInput) (*Person, error) {
	lang := in.Lang
	if lang == "" {
		lang = "id"
	}
	tz := in.Timezone
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO core_persons (full_name, email, phone, lang, timezone)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
	`, in.FullName, in.Email, in.Phone, lang, tz)
	p, err := scanPerson(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrEmailTaken
		}
		return nil, err
	}
	return p, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Person, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
		FROM core_persons WHERE id = $1
	`, id)
	p, err := scanPerson(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *Repository) GetByEmail(ctx context.Context, email string) (*Person, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
		FROM core_persons WHERE email = $1
	`, email)
	p, err := scanPerson(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *Repository) List(ctx context.Context, limit, offset int) ([]*Person, int64, error) {
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM core_persons`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
		FROM core_persons
		ORDER BY id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []*Person
	for rows.Next() {
		p, err := scanPerson(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Person, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE core_persons SET
			full_name  = COALESCE($2, full_name),
			email      = COALESCE($3, email),
			phone      = COALESCE($4, phone),
			avatar_url = COALESCE($5, avatar_url),
			lang       = COALESCE($6, lang),
			timezone   = COALESCE($7, timezone),
			active     = COALESCE($8, active),
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, full_name, email, phone, avatar_url, lang, timezone, active, created_at, updated_at
	`, id, in.FullName, in.Email, in.Phone, in.AvatarURL, in.Lang, in.Timezone, in.Active)
	p, err := scanPerson(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrEmailTaken
		}
	}
	return p, err
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM core_persons WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPerson(r rowScanner) (*Person, error) {
	var p Person
	err := r.Scan(
		&p.ID, &p.FullName, &p.Email, &p.Phone, &p.AvatarURL,
		&p.Lang, &p.Timezone, &p.Active, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}
