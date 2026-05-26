package comment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/sp3/mention"
)

var ErrNotFound = errors.New("comment: not found")

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

const baseSelectCols = `
  c.id, c.document_id, c.parent_id, c.anchor_id, c.anchor_quote,
  c.author_id, u.username,
  c.body_json, c.resolved_at, c.resolved_by, c.edited_at, c.deleted_at, c.created_at`

// scanComment scans the baseSelectCols projection into c. Also populates
// BodyText with a plaintext rendering of BodyJSON (best-effort; on error
// BodyText stays empty rather than failing the read).
func scanComment(row interface{ Scan(...any) error }, c *Comment) error {
	var body json.RawMessage
	if err := row.Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AnchorID, &c.AnchorQuote,
		&c.AuthorID, &c.AuthorUsername,
		&body, &c.ResolvedAt, &c.ResolvedBy, &c.EditedAt, &c.DeletedAt, &c.CreatedAt); err != nil {
		return err
	}
	c.BodyJSON = body
	if txt, err := mention.ExtractSnippet(body, 5000); err == nil {
		c.BodyText = txt
	}
	return nil
}

func (r *Repository) Create(ctx context.Context, docID, authorID int64, in CreateInput) (*Comment, error) {
	var c Comment
	row := r.db.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO sp3_comment (document_id, parent_id, anchor_id, anchor_quote, author_id, body_json)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, document_id, parent_id, anchor_id, anchor_quote,
			          author_id, body_json, resolved_at, resolved_by, edited_at, deleted_at, created_at
		)
		SELECT i.id, i.document_id, i.parent_id, i.anchor_id, i.anchor_quote,
		       i.author_id, u.username,
		       i.body_json, i.resolved_at, i.resolved_by, i.edited_at, i.deleted_at, i.created_at
		FROM inserted i JOIN core_user u ON u.id = i.author_id`,
		docID, in.ParentID, in.AnchorID, in.AnchorQuote, authorID, []byte(in.BodyJSON))
	if err := scanComment(row, &c); err != nil {
		return nil, fmt.Errorf("create comment: %w", err)
	}
	return &c, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Comment, error) {
	var c Comment
	row := r.db.QueryRow(ctx, `
		SELECT `+baseSelectCols+`
		FROM sp3_comment c JOIN core_user u ON u.id = c.author_id
		WHERE c.id = $1`, id)
	if err := scanComment(row, &c); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get comment: %w", err)
	}
	return &c, nil
}

// deletedBodyJSON is the JSONB body written on soft-delete so clients receive
// a well-formed ProseMirror doc with the redaction text.
const deletedBodyJSON = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"[dihapus]"}]}]}`

// SoftDelete sets deleted_at + redacts body_json. Returns ErrNotFound when
// the row is already missing or already soft-deleted.
func (r *Repository) SoftDelete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE sp3_comment
		   SET deleted_at = NOW(), edited_at = NOW(), body_json = $2::jsonb
		 WHERE id = $1 AND deleted_at IS NULL`, id, deletedBodyJSON)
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

// UpdateBody sets body_json + edited_at. Caller must have already verified
// author and not-deleted.
func (r *Repository) UpdateBody(ctx context.Context, id int64, body json.RawMessage) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE sp3_comment
		   SET body_json = $2, edited_at = NOW()
		 WHERE id = $1 AND deleted_at IS NULL`, id, []byte(body))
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
// replies under each parent sorted ASC. Each row carries an aggregated
// reactions array (count + reacted_by_me from the caller's perspective).
func (r *Repository) ListByDoc(ctx context.Context, docID, viewerID int64) ([]Comment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+baseSelectCols+`,
		  COALESCE((
		    SELECT json_agg(t ORDER BY t.first_at)
		    FROM (
		      SELECT r.emoji,
		             COUNT(*)::int AS count,
		             bool_or(r.user_id = $2) AS reacted_by_me,
		             MIN(r.created_at) AS first_at,
		             json_agg(json_build_object('user_id', r.user_id, 'username', cu.username)
		                      ORDER BY r.created_at) AS users
		      FROM sp3_comment_reaction r
		      JOIN core_user cu ON cu.id = r.user_id
		      WHERE r.comment_id = c.id
		      GROUP BY r.emoji
		    ) t
		  ), '[]'::json) AS reactions
		FROM sp3_comment c JOIN core_user u ON u.id = c.author_id
		WHERE c.document_id = $1
		ORDER BY (c.parent_id IS NULL) DESC, c.parent_id NULLS FIRST,
		         CASE WHEN c.parent_id IS NULL THEN c.created_at END DESC,
		         CASE WHEN c.parent_id IS NOT NULL THEN c.created_at END ASC`,
		docID, viewerID)
	if err != nil { return nil, fmt.Errorf("list comments: %w", err) }
	defer rows.Close()

	all := []Comment{}
	for rows.Next() {
		var c Comment
		var body json.RawMessage
		var reactionsJSON []byte
		if err := rows.Scan(&c.ID, &c.DocumentID, &c.ParentID, &c.AnchorID, &c.AnchorQuote,
			&c.AuthorID, &c.AuthorUsername,
			&body, &c.ResolvedAt, &c.ResolvedBy, &c.EditedAt, &c.DeletedAt, &c.CreatedAt,
			&reactionsJSON); err != nil {
			return nil, err
		}
		c.BodyJSON = body
		if txt, err := mention.ExtractSnippet(body, 5000); err == nil {
			c.BodyText = txt
		}
		// The aggregation always returns at least '[]'; unmarshal is safe.
		var rx []Reaction
		if err := json.Unmarshal(reactionsJSON, &rx); err != nil {
			return nil, fmt.Errorf("unmarshal reactions: %w", err)
		}
		c.Reactions = rx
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
	return tops, nil
}

// ToggleReaction adds (emoji,user) on this comment if absent, removes it if
// present. Returns the new state (added=true means it now exists).
func (r *Repository) ToggleReaction(ctx context.Context, commentID, userID int64, emoji string) (bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil { return false, fmt.Errorf("toggle reaction begin: %w", err) }
	defer tx.Rollback(ctx)

	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM sp3_comment_reaction
			WHERE comment_id = $1 AND user_id = $2 AND emoji = $3
		)`, commentID, userID, emoji).Scan(&exists); err != nil {
		return false, fmt.Errorf("toggle reaction check: %w", err)
	}

	if exists {
		if _, err := tx.Exec(ctx,
			`DELETE FROM sp3_comment_reaction
			 WHERE comment_id = $1 AND user_id = $2 AND emoji = $3`,
			commentID, userID, emoji); err != nil {
			return false, fmt.Errorf("toggle reaction remove: %w", err)
		}
		return false, tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO sp3_comment_reaction (comment_id, user_id, emoji)
		 VALUES ($1, $2, $3)`,
		commentID, userID, emoji); err != nil {
		return false, fmt.Errorf("toggle reaction add: %w", err)
	}
	return true, tx.Commit(ctx)
}
