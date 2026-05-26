package template

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func scanTemplate(row interface{ Scan(...any) error }, t *Template) error {
	var body json.RawMessage
	if err := row.Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Type, &body,
		&t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return err
	}
	t.BodyJSON = body
	return nil
}

const baseCols = `id, workspace_id, name, type, body_json, created_by, created_at, updated_at`

// ListForWorkspace returns the union of system templates (workspace_id IS NULL)
// and templates owned by `workspaceID`, optionally filtered by type.
func (r *Repository) ListForWorkspace(ctx context.Context, workspaceID int64, typeFilter *string) ([]Template, error) {
	q := `SELECT ` + baseCols + `
		 FROM sp3_document_template
		WHERE (workspace_id IS NULL OR workspace_id = $1)`
	args := []any{workspaceID}
	if typeFilter != nil {
		q += ` AND type = $2`
		args = append(args, *typeFilter)
	}
	q += ` ORDER BY workspace_id NULLS FIRST, name`
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	defer rows.Close()
	var out []Template
	for rows.Next() {
		var t Template
		if err := scanTemplate(rows, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id int64) (*Template, error) {
	var t Template
	row := r.db.QueryRow(ctx,
		`SELECT `+baseCols+` FROM sp3_document_template WHERE id = $1`, id)
	if err := scanTemplate(row, &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get template: %w", err)
	}
	return &t, nil
}

func (r *Repository) Create(ctx context.Context, workspaceID *int64, createdBy int64, in CreateInput) (*Template, error) {
	var t Template
	row := r.db.QueryRow(ctx, `
		INSERT INTO sp3_document_template (workspace_id, name, type, body_json, created_by)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+baseCols,
		workspaceID, in.Name, in.Type, []byte(in.BodyJSON), createdBy)
	if err := scanTemplate(row, &t); err != nil {
		return nil, fmt.Errorf("create template: %w", err)
	}
	return &t, nil
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Template, error) {
	set := ""
	args := []any{id}
	add := func(col string, val any) {
		if set != "" {
			set += ", "
		}
		args = append(args, val)
		set += fmt.Sprintf("%s = $%d", col, len(args))
	}
	if in.Name != nil {
		add("name", *in.Name)
	}
	if in.Type != nil {
		add("type", *in.Type)
	}
	if in.BodyJSON != nil {
		add("body_json", []byte(*in.BodyJSON))
	}
	if set == "" {
		return r.Get(ctx, id)
	}
	set += ", updated_at = now()"
	var t Template
	row := r.db.QueryRow(ctx,
		`UPDATE sp3_document_template SET `+set+` WHERE id = $1 RETURNING `+baseCols, args...)
	if err := scanTemplate(row, &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update template: %w", err)
	}
	return &t, nil
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM sp3_document_template WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete template: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpsertSystem inserts or updates a system template (workspace_id IS NULL)
// keyed by (name, type). Used by cmd/seed-sp3-templates.
func (r *Repository) UpsertSystem(ctx context.Context, name, typ string, body json.RawMessage) (*Template, error) {
	var t Template
	row := r.db.QueryRow(ctx, `
		INSERT INTO sp3_document_template (workspace_id, name, type, body_json)
		VALUES (NULL, $1, $2, $3)
		ON CONFLICT DO NOTHING
		RETURNING `+baseCols,
		name, typ, []byte(body))
	err := scanTemplate(row, &t)
	if err == nil {
		return &t, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("upsert system: %w", err)
	}
	row = r.db.QueryRow(ctx, `
		UPDATE sp3_document_template
		   SET body_json = $3, updated_at = now()
		 WHERE workspace_id IS NULL AND name = $1 AND type = $2
		 RETURNING `+baseCols,
		name, typ, []byte(body))
	if err := scanTemplate(row, &t); err != nil {
		return nil, fmt.Errorf("upsert system update: %w", err)
	}
	return &t, nil
}
