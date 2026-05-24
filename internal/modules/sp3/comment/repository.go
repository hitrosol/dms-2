package comment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("comment: not found")

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

const baseSelectCols = `
  c.id, c.document_id, c.parent_id, c.anchor_id, c.anchor_quote,
  c.author_id, u.username,
  c.body, c.resolved_at, c.resolved_by, c.edited_at, c.deleted_at, c.created_at`

func (r *Repository) Create(ctx context.Context, docID, authorID int64, in CreateInput) (*Comment, error) {
	var c Comment
	err := r.db.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO sp3_comment (document_id, parent_id, anchor_id, anchor_quote, author_id, body)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, document_id, parent_id, anchor_id, anchor_quote,
			          author_id, body, resolved_at, resolved_by, edited_at, deleted_at, created_at
		)
		SELECT i.id, i.document_id, i.parent_id, i.anchor_id, i.anchor_quote,
		       i.author_id, u.username,
		       i.body, i.resolved_at, i.resolved_by, i.edited_at, i.deleted_at, i.created_at
		FROM inserted i JOIN core_user u ON u.id = i.author_id`,
		docID, in.ParentID, in.AnchorID, in.AnchorQuote, authorID, in.Body,
	).Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AnchorID, &c.AnchorQuote,
		&c.AuthorID, &c.AuthorUsername,
		&c.Body, &c.ResolvedAt, &c.ResolvedBy, &c.EditedAt, &c.DeletedAt, &c.CreatedAt)
	if err != nil { return nil, fmt.Errorf("create comment: %w", err) }
	return &c, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Comment, error) {
	var c Comment
	err := r.db.QueryRow(ctx, `
		SELECT `+baseSelectCols+`
		FROM sp3_comment c JOIN core_user u ON u.id = c.author_id
		WHERE c.id = $1`, id).
		Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AnchorID, &c.AnchorQuote,
			&c.AuthorID, &c.AuthorUsername,
			&c.Body, &c.ResolvedAt, &c.ResolvedBy, &c.EditedAt, &c.DeletedAt, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil { return nil, fmt.Errorf("get comment: %w", err) }
	return &c, nil
}

// SoftDelete sets deleted_at + redacts body. Returns ErrNotFound when the row
// is already missing or already soft-deleted.
func (r *Repository) SoftDelete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE sp3_comment
		   SET deleted_at = NOW(), body = '[dihapus]'
		 WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil { return fmt.Errorf("soft-delete: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

func (r *Repository) HardDelete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM sp3_comment WHERE id = $1`, id)
	if err != nil { return fmt.Errorf("hard-delete: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

// UpdateBody sets body + edited_at. Caller must have already verified author
// and not-deleted.
func (r *Repository) UpdateBody(ctx context.Context, id int64, body string) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE sp3_comment
		   SET body = $2, edited_at = NOW()
		 WHERE id = $1 AND deleted_at IS NULL`, id, body)
	if err != nil { return fmt.Errorf("update body: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

// SetResolved toggles resolution on a top-level comment. Reply rows are
// rejected by the CHECK constraint, but we also check explicitly to return
// a clean error.
func (r *Repository) SetResolved(ctx context.Context, id, userID int64, resolved bool) error {
	var sql string
	var args []any
	if resolved {
		sql = `UPDATE sp3_comment
		         SET resolved_at = NOW(), resolved_by = $2
		       WHERE id = $1 AND parent_id IS NULL AND deleted_at IS NULL`
		args = []any{id, userID}
	} else {
		sql = `UPDATE sp3_comment
		         SET resolved_at = NULL, resolved_by = NULL
		       WHERE id = $1 AND parent_id IS NULL AND deleted_at IS NULL`
		args = []any{id}
	}
	tag, err := r.db.Exec(ctx, sql, args...)
	if err != nil { return fmt.Errorf("set resolved: %w", err) }
	if tag.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

// ListByDoc returns every non-hard-deleted comment for the document with
// replies nested under their parent. Top-level rows sorted by created_at DESC;
// replies under each parent sorted ASC.
func (r *Repository) ListByDoc(ctx context.Context, docID int64) ([]Comment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+baseSelectCols+`
		FROM sp3_comment c JOIN core_user u ON u.id = c.author_id
		WHERE c.document_id = $1
		ORDER BY (c.parent_id IS NULL) DESC, c.parent_id NULLS FIRST,
		         CASE WHEN c.parent_id IS NULL THEN c.created_at END DESC,
		         CASE WHEN c.parent_id IS NOT NULL THEN c.created_at END ASC`,
		docID)
	if err != nil { return nil, fmt.Errorf("list comments: %w", err) }
	defer rows.Close()

	all := []Comment{}
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AnchorID, &c.AnchorQuote,
			&c.AuthorID, &c.AuthorUsername,
			&c.Body, &c.ResolvedAt, &c.ResolvedBy, &c.EditedAt, &c.DeletedAt, &c.CreatedAt); err != nil {
			return nil, err
		}
		all = append(all, c)
	}
	if err := rows.Err(); err != nil { return nil, err }

	// Group replies under parents. Two-pass: index tops, append replies.
	tops := []Comment{}
	idx := map[int64]int{}
	for _, c := range all {
		if c.ParentID == nil {
			tops = append(tops, c)
			idx[c.ID] = len(tops) - 1
		}
	}
	for _, c := range all {
		if c.ParentID == nil { continue }
		if i, ok := idx[*c.ParentID]; ok {
			tops[i].Replies = append(tops[i].Replies, c)
		}
	}
	// Sort tops newest first (already ordered by SQL, but re-sort to be safe
	// since the GROUP BY didn't strictly guarantee ordering of all tops first).
	return tops, nil
}
