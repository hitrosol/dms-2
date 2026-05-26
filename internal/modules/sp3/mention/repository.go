package mention

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("mention: not found")

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// Apply reconciles the desired set of mentioned users for (sourceType, sourceID)
// against the current active rows. Returns lists of (added, removed) user IDs.
//
// Implementation: one round-trip to load current actives, then two batched
// statements — INSERT ... ON CONFLICT DO UPDATE revoked_at=NULL for additions,
// UPDATE ... SET revoked_at = now() for removals.
func (r *Repository) Apply(ctx context.Context, docID int64, sourceType SourceType, sourceID int64, wantedUsers []int64, mentionedBy *int64) (added, removed []int64, err error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx)

	// FOR UPDATE locks existing rows so concurrent Apply on the same
	// (source_type, source_id) serializes — prevents lost-update where two
	// callers each "revoke" rows the other just inserted.
	rows, err := tx.Query(ctx, `
		SELECT mentioned_user FROM sp3_mention
		 WHERE source_type = $1 AND source_id = $2 AND revoked_at IS NULL
		 FOR UPDATE`,
		string(sourceType), sourceID)
	if err != nil {
		return nil, nil, fmt.Errorf("load current: %w", err)
	}
	current := make(map[int64]struct{})
	for rows.Next() {
		var u int64
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return nil, nil, err
		}
		current[u] = struct{}{}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	want := make(map[int64]struct{}, len(wantedUsers))
	for _, u := range wantedUsers {
		want[u] = struct{}{}
	}

	for u := range want {
		if _, ok := current[u]; !ok {
			added = append(added, u)
		}
	}
	for u := range current {
		if _, ok := want[u]; !ok {
			removed = append(removed, u)
		}
	}

	for _, u := range added {
		_, err = tx.Exec(ctx, `
			INSERT INTO sp3_mention (document_id, source_type, source_id, mentioned_user, mentioned_by)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (source_type, source_id, mentioned_user)
			DO UPDATE SET revoked_at = NULL, mentioned_by = EXCLUDED.mentioned_by`,
			docID, string(sourceType), sourceID, u, mentionedBy)
		if err != nil {
			return nil, nil, fmt.Errorf("upsert mention: %w", err)
		}
	}
	for _, u := range removed {
		_, err = tx.Exec(ctx, `
			UPDATE sp3_mention SET revoked_at = now()
			 WHERE source_type = $1 AND source_id = $2 AND mentioned_user = $3 AND revoked_at IS NULL`,
			string(sourceType), sourceID, u)
		if err != nil {
			return nil, nil, fmt.Errorf("revoke mention: %w", err)
		}
	}
	return added, removed, tx.Commit(ctx)
}

// RevokeAllForSource is used when the source row itself is deleted (e.g.,
// comment hard-deleted). Sets revoked_at = now() for any still-active rows.
func (r *Repository) RevokeAllForSource(ctx context.Context, sourceType SourceType, sourceID int64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE sp3_mention SET revoked_at = now()
		 WHERE source_type = $1 AND source_id = $2 AND revoked_at IS NULL`,
		string(sourceType), sourceID)
	return err
}

// ListForUser returns active mention rows for one user on one document. When
// unseenOnly is true, only rows with seen_at IS NULL are returned.
func (r *Repository) ListForUser(ctx context.Context, docID, userID int64, unseenOnly bool) ([]ForMeItem, error) {
	q := `
		SELECT m.id,
		       CASE WHEN m.source_type='comment' THEN m.source_id END AS comment_id,
		       m.source_type,
		       u.username AS mentioned_by_username,
		       ''::text AS snippet, -- placeholder; service layer will render via mention.ExtractSnippet against body_json
		       m.created_at, m.seen_at
		  FROM sp3_mention m
		  LEFT JOIN core_user u ON u.id = m.mentioned_by
		 WHERE m.document_id = $1
		   AND m.mentioned_user = $2
		   AND m.revoked_at IS NULL`
	args := []any{docID, userID}
	if unseenOnly {
		q += ` AND m.seen_at IS NULL`
	}
	q += ` ORDER BY m.created_at DESC LIMIT 500`
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list for user: %w", err)
	}
	defer rows.Close()
	var out []ForMeItem
	for rows.Next() {
		var it ForMeItem
		if err := rows.Scan(&it.ID, &it.CommentID, &it.SourceType, &it.MentionedByUsername, &it.Snippet, &it.CreatedAt, &it.SeenAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *Repository) MarkSeen(ctx context.Context, mentionID, userID int64) error {
	_, err := r.db.Exec(ctx,
		`UPDATE sp3_mention SET seen_at = now()
		  WHERE id = $1 AND mentioned_user = $2 AND seen_at IS NULL`,
		mentionID, userID)
	return err
}

// ActiveByCommentsInDoc returns a map comment_id → []user_id for ALL active
// mentions in one document (used by the frontend "Untuk saya" filter to
// determine which comments are mention-tagged for current user).
func (r *Repository) ActiveByCommentsInDoc(ctx context.Context, docID int64) (map[int64][]int64, error) {
	rows, err := r.db.Query(ctx, `
		SELECT source_id, mentioned_user
		  FROM sp3_mention
		 WHERE document_id = $1
		   AND source_type = 'comment'
		   AND revoked_at IS NULL`,
		docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64][]int64)
	for rows.Next() {
		var cid, uid int64
		if err := rows.Scan(&cid, &uid); err != nil {
			return nil, err
		}
		out[cid] = append(out[cid], uid)
	}
	return out, rows.Err()
}
