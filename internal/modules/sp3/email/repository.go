package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository wraps sp3_email_outbox. Enqueue is coalesce-aware; ClaimBatch +
// MarkSent / MarkFailed feed the Worker loop.
type Repository struct {
	db             *pgxpool.Pool
	coalesceWindow time.Duration
}

func NewRepository(db *pgxpool.Pool, coalesceWindow time.Duration) *Repository {
	return &Repository{db: db, coalesceWindow: coalesceWindow}
}

// Enqueue inserts (or merges) one outbox row. When CoalesceKey is set and a
// pending row exists within the configured window, payload + subject are
// merged into that row instead.
//
// KNOWN LIMITATIONS (acceptable for v1; revisit if real-world traffic shows pain):
//
//   - First-row race: when two concurrent Enqueue calls target a brand-new
//     CoalesceKey, both see ErrNoRows (FOR UPDATE can't lock rows that don't
//     exist) and both INSERT. Result: 2 outbox rows instead of 1 → recipient
//     gets 2 emails. Mitigation if needed: add partial unique index on
//     (coalesce_key) WHERE sent_at IS NULL AND coalesce_key IS NOT NULL,
//     then convert insert to INSERT ... ON CONFLICT DO UPDATE.
//
//   - Window slide: every successful merge resets created_at = now(), which
//     shifts the holdoff window forward. Under sustained mention burst on
//     one key, the row may never satisfy ClaimBatch's holdoff filter →
//     starvation. Mitigation: track first_seen_at separately and use that
//     in holdoff.
func (r *Repository) Enqueue(ctx context.Context, in EnqueueInput, docTitle string) error {
	if in.CoalesceKey == nil {
		_, err := r.db.Exec(ctx, `
			INSERT INTO sp3_email_outbox (to_user_id, subject, body_text, body_html, payload, kind, coalesce_key)
			VALUES ($1, $2, $3, $4, $5, $6, NULL)`,
			in.ToUserID, in.Subject, in.BodyText, in.BodyHTML, []byte(in.Payload), string(in.Kind))
		if err != nil {
			return fmt.Errorf("insert outbox (no-coalesce): %w", err)
		}
		return nil
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx)

	var existingID int64
	var existingPayload json.RawMessage
	err = tx.QueryRow(ctx, `
		SELECT id, payload FROM sp3_email_outbox
		 WHERE coalesce_key = $1
		   AND sent_at IS NULL
		   AND created_at > now() - $2::interval
		 ORDER BY created_at DESC LIMIT 1
		 FOR UPDATE`,
		*in.CoalesceKey, fmt.Sprintf("%d seconds", int(r.coalesceWindow.Seconds()))).
		Scan(&existingID, &existingPayload)

	if errors.Is(err, pgx.ErrNoRows) {
		_, err = tx.Exec(ctx, `
			INSERT INTO sp3_email_outbox (to_user_id, subject, body_text, body_html, payload, kind, coalesce_key)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			in.ToUserID, in.Subject, in.BodyText, in.BodyHTML, []byte(in.Payload), string(in.Kind), *in.CoalesceKey)
		if err != nil {
			return fmt.Errorf("insert outbox: %w", err)
		}
		return tx.Commit(ctx)
	}
	if err != nil {
		return fmt.Errorf("lookup coalesce row: %w", err)
	}

	merged, count, err := mergeMentionPayload(existingPayload, in.Payload)
	if err != nil {
		return err
	}
	newSubject := mentionSubject(count, docTitle)
	_, err = tx.Exec(ctx, `
		UPDATE sp3_email_outbox
		   SET payload = $1, subject = $2, created_at = now()
		 WHERE id = $3`,
		[]byte(merged), newSubject, existingID)
	if err != nil {
		return fmt.Errorf("merge update: %w", err)
	}
	return tx.Commit(ctx)
}

// ClaimBatch returns up to `limit` pending rows ready to send (i.e., created
// at least `holdoff` ago to give coalescing a chance). Uses SKIP LOCKED so
// multiple worker goroutines (if ever added) won't double-claim.
func (r *Repository) ClaimBatch(ctx context.Context, limit int, holdoff time.Duration) ([]Outbox, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, to_user_id, subject, body_text, body_html, payload, kind, coalesce_key,
		       created_at, sent_at, attempts, last_error
		  FROM sp3_email_outbox
		 WHERE sent_at IS NULL
		   AND attempts < 5
		   AND created_at < now() - $1::interval
		 ORDER BY created_at
		 LIMIT $2
		 FOR UPDATE SKIP LOCKED`,
		fmt.Sprintf("%d seconds", int(holdoff.Seconds())), limit)
	if err != nil {
		return nil, fmt.Errorf("claim batch: %w", err)
	}
	defer rows.Close()

	var out []Outbox
	for rows.Next() {
		var o Outbox
		if err := rows.Scan(&o.ID, &o.ToUserID, &o.Subject, &o.BodyText, &o.BodyHTML,
			&o.Payload, &o.Kind, &o.CoalesceKey,
			&o.CreatedAt, &o.SentAt, &o.Attempts, &o.LastError); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *Repository) MarkSent(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, `UPDATE sp3_email_outbox SET sent_at = now() WHERE id = $1 AND sent_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("mark sent: %w", err)
	}
	return nil
}

func (r *Repository) MarkFailed(ctx context.Context, id int64, errMsg string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE sp3_email_outbox SET attempts = attempts + 1, last_error = $1
		  WHERE id = $2 AND sent_at IS NULL`,
		errMsg, id)
	if err != nil {
		return fmt.Errorf("mark failed: %w", err)
	}
	return nil
}
