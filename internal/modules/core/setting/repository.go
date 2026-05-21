package setting

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("setting: not found")

type Setting struct {
	Key         string  `json:"key"`
	Module      string  `json:"module"`
	Value       string  `json:"value"`
	ValueType   string  `json:"value_type"`
	Description *string `json:"description,omitempty"`
	IsPublic    bool    `json:"is_public"`
}

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Get(ctx context.Context, key string) (*Setting, error) {
	row := r.db.QueryRow(ctx, `
		SELECT key, module, value, value_type, description, is_public
		FROM core_settings WHERE key=$1`, key)
	s, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

// InsertIfAbsent inserts default value if no row exists for that key.
func (r *Repository) InsertIfAbsent(ctx context.Context, s Setting) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_settings (key, module, value, value_type, description, is_public)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (key) DO NOTHING
	`, s.Key, s.Module, s.Value, s.ValueType, s.Description, s.IsPublic)
	return err
}

func (r *Repository) Set(ctx context.Context, key, value string, updatedBy int64) error {
	var ubArg any = updatedBy
	if updatedBy == 0 { ubArg = nil }
	tag, err := r.db.Exec(ctx, `UPDATE core_settings SET value=$2, updated_at=NOW(), updated_by=$3 WHERE key=$1`, key, value, ubArg)
	if err != nil { return err }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

func (r *Repository) List(ctx context.Context, module string) ([]*Setting, error) {
	var rows pgx.Rows
	var err error
	if module != "" {
		rows, err = r.db.Query(ctx, `SELECT key,module,value,value_type,description,is_public FROM core_settings WHERE module=$1 ORDER BY key`, module)
	} else {
		rows, err = r.db.Query(ctx, `SELECT key,module,value,value_type,description,is_public FROM core_settings ORDER BY key`)
	}
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Setting
	for rows.Next() {
		s, err := scan(rows); if err != nil { return nil, err }
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) ListPublic(ctx context.Context) ([]*Setting, error) {
	rows, err := r.db.Query(ctx, `SELECT key,module,value,value_type,description,is_public FROM core_settings WHERE is_public=TRUE ORDER BY key`)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Setting
	for rows.Next() {
		s, err := scan(rows); if err != nil { return nil, err }
		out = append(out, s)
	}
	return out, rows.Err()
}

type rowScanner interface{ Scan(...any) error }

func scan(r rowScanner) (*Setting, error) {
	var s Setting
	err := r.Scan(&s.Key, &s.Module, &s.Value, &s.ValueType, &s.Description, &s.IsPublic)
	return &s, err
}
