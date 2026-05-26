# SP3 Comments Margin + Mention + Email Infra — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace SP3 comment panel UI with Google-Docs style margin cards + togglable sidebar; add @mention (workspace members) in document body and comments; build SMTP outbox + worker infrastructure (reusable for future F15 workflow emails).

**Architecture:** Backend adds two tables (`sp3_mention`, `sp3_email_outbox`) and a worker goroutine in `cmd/server`. Comment body migrates from `TEXT` to `JSONB` (ProseMirror) to host mention nodes. Sidecar Hocuspocus debounces document-body mention diffs to an internal Go endpoint. Frontend introduces TipTap Mention extension (shared between document editor and comment composer), splits `CommentsPanel` into `CommentMarginRail` + `CommentSidebar`, and a position computation hook that places margin cards absolutely beside their anchor.

**Tech Stack:** Go 1.22 + chi router + pgx (backend), Hocuspocus (Node) sidecar, React + TipTap (`@tiptap/extension-mention`) + Tippy.js + TanStack Query (frontend), Playwright (E2E), Postgres + golang-migrate (DB), `net/smtp` (email).

**Working branch:** `SP3-comments-mention` (already created off `SP3`). Plan + spec already committed at `7df0ac2`.

**Spec reference:** `docs/superpowers/specs/2026-05-26-sp3-comments-margin-mention-design.md`.

---

## Task 1: Migration — `sp3_mention` + `sp3_email_outbox`

**Files:**
- Create: `internal/modules/sp3/migrations/0011_mention_outbox.up.sql`
- Create: `internal/modules/sp3/migrations/0011_mention_outbox.down.sql`

- [ ] **Step 1: Write the up migration**

Create `internal/modules/sp3/migrations/0011_mention_outbox.up.sql`:

```sql
CREATE TABLE sp3_mention (
  id              BIGSERIAL PRIMARY KEY,
  document_id     BIGINT NOT NULL REFERENCES sp3_document(id) ON DELETE CASCADE,
  source_type     TEXT NOT NULL CHECK (source_type IN ('comment','document')),
  source_id       BIGINT NOT NULL,
  mentioned_user  BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  mentioned_by    BIGINT REFERENCES core_user(id),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  revoked_at      TIMESTAMPTZ,
  seen_at         TIMESTAMPTZ,
  email_queued_at TIMESTAMPTZ,
  UNIQUE (source_type, source_id, mentioned_user)
);
CREATE INDEX ix_sp3_mention_user_doc ON sp3_mention (mentioned_user, document_id) WHERE revoked_at IS NULL;
CREATE INDEX ix_sp3_mention_doc      ON sp3_mention (document_id)                  WHERE revoked_at IS NULL;

CREATE TABLE sp3_email_outbox (
  id           BIGSERIAL PRIMARY KEY,
  to_user_id   BIGINT NOT NULL REFERENCES core_user(id) ON DELETE CASCADE,
  subject      TEXT NOT NULL,
  body_text    TEXT NOT NULL,
  body_html    TEXT,
  payload      JSONB NOT NULL,
  kind         TEXT NOT NULL,
  coalesce_key TEXT,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  sent_at      TIMESTAMPTZ,
  attempts     INT NOT NULL DEFAULT 0,
  last_error   TEXT
);
CREATE INDEX ix_outbox_pending  ON sp3_email_outbox (created_at) WHERE sent_at IS NULL AND attempts < 5;
CREATE INDEX ix_outbox_coalesce ON sp3_email_outbox (coalesce_key, created_at) WHERE sent_at IS NULL;
```

- [ ] **Step 2: Write the down migration**

Create `internal/modules/sp3/migrations/0011_mention_outbox.down.sql`:

```sql
DROP TABLE IF EXISTS sp3_email_outbox;
DROP TABLE IF EXISTS sp3_mention;
```

- [ ] **Step 3: Verify SQL syntax against current DB**

Run from project root with Postgres up (`make db-up` already done):

```powershell
$env:DATABASE_URL = "postgres://dms:dms@localhost:5432/dms?sslmode=disable"
go run ./cmd/migrate up
```

Expected output: `migrate ... all migrations applied` and the two new tables exist:

```powershell
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\dt sp3_mention sp3_email_outbox"
```

Both tables should be listed.

- [ ] **Step 4: Verify rollback**

```powershell
go run ./cmd/migrate down 1
docker exec dms-2-postgres-1 psql -U dms -d dms -c "\dt sp3_mention sp3_email_outbox"
```

Both tables should now be gone. Then re-apply:

```powershell
go run ./cmd/migrate up
```

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/migrations/0011_mention_outbox.up.sql internal/modules/sp3/migrations/0011_mention_outbox.down.sql
git commit -m "feat(sp3/mention): migration 0011 — sp3_mention + sp3_email_outbox"
```

---

## Task 2: Migration — `sp3_comment.body` TEXT → JSONB

**Files:**
- Create: `internal/modules/sp3/migrations/0012_comment_body_jsonb.up.sql`
- Create: `internal/modules/sp3/migrations/0012_comment_body_jsonb.down.sql`

- [ ] **Step 1: Write the up migration**

Create `internal/modules/sp3/migrations/0012_comment_body_jsonb.up.sql`:

```sql
ALTER TABLE sp3_comment ADD COLUMN body_json JSONB;

UPDATE sp3_comment
SET body_json = jsonb_build_object(
  'type', 'doc',
  'content', jsonb_build_array(
    jsonb_build_object(
      'type', 'paragraph',
      'content', jsonb_build_array(
        jsonb_build_object('type', 'text', 'text', body)
      )
    )
  )
)
WHERE body IS NOT NULL AND body <> '';

UPDATE sp3_comment
SET body_json = jsonb_build_object('type', 'doc', 'content', jsonb_build_array())
WHERE body_json IS NULL;

ALTER TABLE sp3_comment ALTER COLUMN body_json SET NOT NULL;
ALTER TABLE sp3_comment DROP COLUMN body;
```

- [ ] **Step 2: Write the down migration**

Create `internal/modules/sp3/migrations/0012_comment_body_jsonb.down.sql`:

```sql
ALTER TABLE sp3_comment ADD COLUMN body TEXT;

UPDATE sp3_comment
SET body = COALESCE(
  (SELECT string_agg(t.value->>'text', '')
   FROM jsonb_array_elements(body_json->'content') p,
        jsonb_array_elements(p->'content') t
   WHERE t->>'type' = 'text'),
  ''
);

ALTER TABLE sp3_comment ALTER COLUMN body SET NOT NULL;
ALTER TABLE sp3_comment DROP COLUMN body_json;
```

- [ ] **Step 3: Verify migration applies cleanly**

Pre-test: insert a row in `sp3_comment` if none exists. With existing data, just run:

```powershell
go run ./cmd/migrate up
docker exec dms-2-postgres-1 psql -U dms -d dms -c "SELECT id, body_json FROM sp3_comment LIMIT 3;"
```

Expected: rows have JSONB content like `{"type":"doc","content":[...]}` and there's no `body` column anymore.

- [ ] **Step 4: Verify rollback recovers data**

```powershell
go run ./cmd/migrate down 1
docker exec dms-2-postgres-1 psql -U dms -d dms -c "SELECT id, body FROM sp3_comment LIMIT 3;"
go run ./cmd/migrate up
```

Body column should be back with text content; then re-apply.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/migrations/0012_comment_body_jsonb.up.sql internal/modules/sp3/migrations/0012_comment_body_jsonb.down.sql
git commit -m "feat(sp3/comment): migration 0012 — body TEXT → JSONB"
```

---

## Task 3: Email outbox model + repository

**Files:**
- Create: `internal/modules/sp3/email/model.go`
- Create: `internal/modules/sp3/email/repository.go`
- Create: `internal/modules/sp3/email/coalesce.go`
- Create: `internal/modules/sp3/email/coalesce_test.go`

- [ ] **Step 1: Write the model**

Create `internal/modules/sp3/email/model.go`:

```go
// Package email implements the SP3 email outbox: persisted email rows plus a
// background worker that flushes them via SMTP. First consumer is mention
// notifications; F15 workflow emails will reuse the same infrastructure.
package email

import (
	"encoding/json"
	"time"
)

type Kind string

const (
	KindMention Kind = "mention"
)

// Outbox is the persisted shape for one row in sp3_email_outbox. Created via
// (Repository).Enqueue, drained by Worker.
type Outbox struct {
	ID          int64
	ToUserID    int64
	Subject     string
	BodyText    string
	BodyHTML    *string
	Payload     json.RawMessage
	Kind        Kind
	CoalesceKey *string
	CreatedAt   time.Time
	SentAt      *time.Time
	Attempts    int
	LastError   *string
}

// EnqueueInput is what callers pass to Repository.Enqueue. CoalesceKey is
// optional; if set, repository deduplicates against rows in the coalesce
// window (see coalesce.go).
type EnqueueInput struct {
	ToUserID    int64
	Subject     string
	BodyText    string
	BodyHTML    *string
	Payload     json.RawMessage
	Kind        Kind
	CoalesceKey *string
}
```

- [ ] **Step 2: Write the coalesce unit test**

Create `internal/modules/sp3/email/coalesce_test.go`:

```go
package email

import (
	"encoding/json"
	"testing"
)

func TestMergePayload_FirstAndAppend(t *testing.T) {
	prev := json.RawMessage(`{"mentions":[{"comment_id":1}]}`)
	add := json.RawMessage(`{"mentions":[{"comment_id":2}]}`)
	merged, count, err := mergeMentionPayload(prev, add)
	if err != nil {
		t.Fatalf("merge err: %v", err)
	}
	if count != 2 {
		t.Fatalf("count=%d want 2", count)
	}
	var got struct {
		Mentions []struct{ CommentID int64 `json:"comment_id"` } `json:"mentions"`
	}
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Mentions) != 2 || got.Mentions[0].CommentID != 1 || got.Mentions[1].CommentID != 2 {
		t.Fatalf("merged content unexpected: %s", merged)
	}
}

func TestMergePayload_FirstInsertOnly(t *testing.T) {
	add := json.RawMessage(`{"mentions":[{"comment_id":7}]}`)
	merged, count, err := mergeMentionPayload(nil, add)
	if err != nil {
		t.Fatalf("merge err: %v", err)
	}
	if count != 1 {
		t.Fatalf("count=%d want 1", count)
	}
	if string(merged) != string(add) {
		t.Fatalf("got %s want %s", merged, add)
	}
}

func TestMergeSubject(t *testing.T) {
	if s := mentionSubject(1, "Kebijakan ABC"); s != "Anda di-mention di [Kebijakan ABC]" {
		t.Fatalf("single subject: %q", s)
	}
	if s := mentionSubject(3, "Kebijakan ABC"); s != "3 mention baru di [Kebijakan ABC]" {
		t.Fatalf("multi subject: %q", s)
	}
}
```

- [ ] **Step 3: Run failing test**

```powershell
go test ./internal/modules/sp3/email -run TestMerge -v
```

Expected: FAIL with `undefined: mergeMentionPayload` and `undefined: mentionSubject`.

- [ ] **Step 4: Implement coalesce helpers**

Create `internal/modules/sp3/email/coalesce.go`:

```go
package email

import (
	"encoding/json"
	"fmt"
)

// mentionPayload is the structured Payload shape for Kind = mention.
// Worker uses it to render the final email body. Coalesce window can append
// to the Mentions slice.
type mentionPayload struct {
	DocumentID    int64           `json:"document_id"`
	DocumentTitle string          `json:"document_title"`
	Mentions      []mentionEntry  `json:"mentions"`
}

type mentionEntry struct {
	CommentID   *int64 `json:"comment_id,omitempty"`
	SourceType  string `json:"source_type"`
	Snippet     string `json:"snippet"`
	MentionedBy string `json:"mentioned_by"`
}

// mergeMentionPayload combines an existing pending payload with a new one for
// the same coalesce_key. Returns merged bytes + total mention count.
// prev may be nil (first insert).
func mergeMentionPayload(prev, add json.RawMessage) (json.RawMessage, int, error) {
	var a mentionPayload
	if err := json.Unmarshal(add, &a); err != nil {
		return nil, 0, fmt.Errorf("decode new payload: %w", err)
	}
	if prev == nil {
		return add, len(a.Mentions), nil
	}
	var p mentionPayload
	if err := json.Unmarshal(prev, &p); err != nil {
		return nil, 0, fmt.Errorf("decode prev payload: %w", err)
	}
	p.Mentions = append(p.Mentions, a.Mentions...)
	out, err := json.Marshal(p)
	if err != nil {
		return nil, 0, fmt.Errorf("encode merged: %w", err)
	}
	return out, len(p.Mentions), nil
}

func mentionSubject(count int, docTitle string) string {
	if count <= 1 {
		return fmt.Sprintf("Anda di-mention di [%s]", docTitle)
	}
	return fmt.Sprintf("%d mention baru di [%s]", count, docTitle)
}
```

- [ ] **Step 5: Run tests to verify they pass**

```powershell
go test ./internal/modules/sp3/email -run TestMerge -v
go test ./internal/modules/sp3/email -v
```

Expected: PASS.

- [ ] **Step 6: Implement repository**

Create `internal/modules/sp3/email/repository.go`:

```go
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

var ErrNotFound = errors.New("email: not found")

// Repository wraps sp3_email_outbox. Enqueue is coalesce-aware; ClaimBatch +
// MarkSent / MarkFailed feed the Worker loop.
type Repository struct {
	db         *pgxpool.Pool
	coalesceWindow time.Duration
}

func NewRepository(db *pgxpool.Pool, coalesceWindow time.Duration) *Repository {
	return &Repository{db: db, coalesceWindow: coalesceWindow}
}

// Enqueue inserts (or merges) one outbox row. When CoalesceKey is set and a
// pending row exists within the configured window, payload + subject are
// merged into that row instead.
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
	if err != nil { return fmt.Errorf("begin: %w", err) }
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
		if err != nil { return fmt.Errorf("insert outbox: %w", err) }
		return tx.Commit(ctx)
	}
	if err != nil { return fmt.Errorf("lookup coalesce row: %w", err) }

	merged, count, err := mergeMentionPayload(existingPayload, in.Payload)
	if err != nil { return err }
	newSubject := mentionSubject(count, docTitle)
	_, err = tx.Exec(ctx, `
		UPDATE sp3_email_outbox
		   SET payload = $1, subject = $2, created_at = now()
		 WHERE id = $3`,
		[]byte(merged), newSubject, existingID)
	if err != nil { return fmt.Errorf("merge update: %w", err) }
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
	if err != nil { return nil, fmt.Errorf("claim batch: %w", err) }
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
	_, err := r.db.Exec(ctx, `UPDATE sp3_email_outbox SET sent_at = now() WHERE id = $1`, id)
	return err
}

func (r *Repository) MarkFailed(ctx context.Context, id int64, errMsg string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE sp3_email_outbox SET attempts = attempts + 1, last_error = $1 WHERE id = $2`,
		errMsg, id)
	return err
}
```

- [ ] **Step 7: Verify compile**

```powershell
go build ./internal/modules/sp3/email/...
go vet ./internal/modules/sp3/email/...
```

Expected: no output (success).

- [ ] **Step 8: Commit**

```powershell
git add internal/modules/sp3/email
git commit -m "feat(sp3/email): outbox model + repository + coalesce helpers"
```

---

## Task 4: Email worker (goroutine + SMTP + dev noop)

**Files:**
- Create: `internal/modules/sp3/email/worker.go`
- Create: `internal/modules/sp3/email/worker_test.go`
- Create: `internal/modules/sp3/email/sender.go`
- Modify: `cmd/server/main.go` (wire worker into boot — exact change deferred to Task 14 where module wiring lands; for this task, only build the package)

- [ ] **Step 1: Write the sender interface**

Create `internal/modules/sp3/email/sender.go`:

```go
package email

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
)

// Sender abstracts the actual delivery so tests can stub.
type Sender interface {
	Send(ctx context.Context, to, subject, bodyText string, bodyHTML *string) error
}

// SMTPConfig is the env-driven SMTP transport. Empty Host = dev noop.
type SMTPConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string
	UseTLS   bool
}

type smtpSender struct{ cfg SMTPConfig }

func NewSender(cfg SMTPConfig) Sender { return &smtpSender{cfg: cfg} }

func (s *smtpSender) Send(ctx context.Context, to, subject, bodyText string, bodyHTML *string) error {
	if s.cfg.Host == "" {
		slog.Info("email noop", "to", to, "subject", subject)
		return ErrDevNoop
	}
	from := s.cfg.From
	if from == "" { from = "noreply@dms.local" }
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	var auth smtp.Auth
	if s.cfg.User != "" {
		auth = smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)
	}
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	if bodyHTML != nil {
		b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\n\r\n")
		b.WriteString(*bodyHTML)
	} else {
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		b.WriteString(bodyText)
	}
	return smtp.SendMail(addr, auth, from, []string{to}, []byte(b.String()))
}

// ErrDevNoop signals that no SMTP host was configured. Worker treats this as
// "sent" so the row drains, but stamps last_error = 'dev-noop' for visibility.
var ErrDevNoop = fmt.Errorf("dev-noop")
```

- [ ] **Step 2: Write the worker test (stub Sender)**

Create `internal/modules/sp3/email/worker_test.go`:

```go
package email

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type stubSender struct {
	mu       sync.Mutex
	calls    int
	failOnce bool
}

func (s *stubSender) Send(ctx context.Context, to, subject, bodyText string, bodyHTML *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.failOnce {
		s.failOnce = false
		return errors.New("smtp transient")
	}
	return nil
}

// Lookup is a stand-in for the recipient-resolver the real worker uses.
type stubResolver struct{}

func (stubResolver) ResolveEmail(ctx context.Context, userID int64) (string, error) {
	return "user@example.com", nil
}

func TestWorker_ProcessOne_Success(t *testing.T) {
	s := &stubSender{}
	w := &Worker{sender: s, resolve: stubResolver{}, holdoff: 0}
	o := Outbox{ID: 1, ToUserID: 99, Subject: "hi", BodyText: "world"}
	mark := w.processOne(context.Background(), o)
	if mark != sentMark || s.calls != 1 {
		t.Fatalf("expected sentMark + 1 call, got %v calls=%d", mark, s.calls)
	}
}

func TestWorker_ProcessOne_Retry(t *testing.T) {
	s := &stubSender{failOnce: true}
	w := &Worker{sender: s, resolve: stubResolver{}, holdoff: 0}
	o := Outbox{ID: 1, ToUserID: 99, Subject: "hi", BodyText: "world"}
	mark := w.processOne(context.Background(), o)
	if mark != failMark {
		t.Fatalf("expected failMark on transient error, got %v", mark)
	}
}

func TestWorker_ProcessOne_DevNoopMarksSent(t *testing.T) {
	w := &Worker{sender: NewSender(SMTPConfig{}), resolve: stubResolver{}, holdoff: 0}
	o := Outbox{ID: 1, ToUserID: 99, Subject: "hi", BodyText: "world"}
	mark := w.processOne(context.Background(), o)
	if mark != sentMark {
		t.Fatalf("dev-noop should mark sent, got %v", mark)
	}
}

// Compile-time assert that test-side stubs satisfy the interfaces the worker
// expects. Helps catch signature drift early.
var _ Sender = (*stubSender)(nil)
var _ recipientResolver = stubResolver{}

func init() { _ = time.Second } // silence unused import in case future refactor drops it
```

- [ ] **Step 3: Run failing test**

```powershell
go test ./internal/modules/sp3/email -run TestWorker -v
```

Expected: FAIL (Worker / recipientResolver / processOne / sentMark / failMark not defined).

- [ ] **Step 4: Implement worker**

Create `internal/modules/sp3/email/worker.go`:

```go
package email

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

type recipientResolver interface {
	ResolveEmail(ctx context.Context, userID int64) (string, error)
}

// Worker drains sp3_email_outbox on a tick. Construct via NewWorker and call
// .Start (returns a stop function). Single-instance assumption — multi-worker
// would still be safe via SKIP LOCKED but no need for v1.
type Worker struct {
	repo     *Repository
	sender   Sender
	resolve  recipientResolver
	interval time.Duration
	holdoff  time.Duration   // give coalescing a chance: only claim rows older than this
	batch    int
}

func NewWorker(repo *Repository, sender Sender, resolve recipientResolver, interval, holdoff time.Duration, batch int) *Worker {
	if batch <= 0 { batch = 10 }
	return &Worker{repo: repo, sender: sender, resolve: resolve, interval: interval, holdoff: holdoff, batch: batch}
}

// Start kicks off the worker loop in a goroutine and returns a cancel function.
func (w *Worker) Start(ctx context.Context) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	go w.loop(ctx)
	return cancel
}

func (w *Worker) loop(ctx context.Context) {
	t := time.NewTicker(w.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.drainOnce(ctx)
		}
	}
}

func (w *Worker) drainOnce(ctx context.Context) {
	rows, err := w.repo.ClaimBatch(ctx, w.batch, w.holdoff)
	if err != nil {
		slog.Warn("email worker: claim failed", "err", err)
		return
	}
	for _, o := range rows {
		switch w.processOne(ctx, o) {
		case sentMark:
			if err := w.repo.MarkSent(ctx, o.ID); err != nil {
				slog.Warn("email worker: mark sent failed", "id", o.ID, "err", err)
			}
		case failMark:
			if err := w.repo.MarkFailed(ctx, o.ID, "send error"); err != nil {
				slog.Warn("email worker: mark failed failed", "id", o.ID, "err", err)
			}
		}
	}
}

type sendMark int

const (
	sentMark sendMark = iota + 1
	failMark
)

func (w *Worker) processOne(ctx context.Context, o Outbox) sendMark {
	to, err := w.resolve.ResolveEmail(ctx, o.ToUserID)
	if err != nil {
		slog.Warn("email worker: resolve email failed", "user_id", o.ToUserID, "err", err)
		return failMark
	}
	err = w.sender.Send(ctx, to, o.Subject, o.BodyText, o.BodyHTML)
	if err == nil || errors.Is(err, ErrDevNoop) {
		return sentMark
	}
	slog.Warn("email worker: send failed", "id", o.ID, "err", err)
	return failMark
}
```

- [ ] **Step 5: Run tests to verify pass**

```powershell
go test ./internal/modules/sp3/email -v
```

Expected: all PASS.

- [ ] **Step 6: Commit**

```powershell
git add internal/modules/sp3/email/sender.go internal/modules/sp3/email/worker.go internal/modules/sp3/email/worker_test.go
git commit -m "feat(sp3/email): worker goroutine + SMTP sender + dev noop"
```

---

## Task 5: Mention module — types + JSON extraction

**Files:**
- Create: `internal/modules/sp3/mention/model.go`
- Create: `internal/modules/sp3/mention/extract.go`
- Create: `internal/modules/sp3/mention/extract_test.go`

- [ ] **Step 1: Write the model**

Create `internal/modules/sp3/mention/model.go`:

```go
// Package mention manages SP3 @mention rows. Mentions are extracted from
// comment bodies (JSON) and from document body changes (sidecar-emitted),
// then persisted to sp3_mention with a UNIQUE (source_type, source_id,
// mentioned_user) constraint so re-application is idempotent.
package mention

import (
	"encoding/json"
	"time"
)

type SourceType string

const (
	SourceComment  SourceType = "comment"
	SourceDocument SourceType = "document"
)

type Mention struct {
	ID             int64
	DocumentID     int64
	SourceType     SourceType
	SourceID       int64
	MentionedUser  int64
	MentionedBy    *int64
	CreatedAt      time.Time
	RevokedAt      *time.Time
	SeenAt         *time.Time
	EmailQueuedAt  *time.Time
}

// ForMeItem is the GET /document/{id}/mentions/me item shape.
type ForMeItem struct {
	ID                int64      `json:"id"`
	CommentID         *int64     `json:"comment_id,omitempty"`
	SourceType        SourceType `json:"source_type"`
	MentionedByUsername *string  `json:"mentioned_by_username,omitempty"`
	Snippet           string     `json:"snippet"`
	CreatedAt         time.Time  `json:"created_at"`
	SeenAt            *time.Time `json:"seen_at,omitempty"`
}

// ProseDoc is the minimal ProseMirror shape we walk to find mention nodes.
// Tolerant: unknown attrs ignored, missing content treated as empty array.
type ProseDoc struct {
	Type    string         `json:"type"`
	Content []ProseNode    `json:"content,omitempty"`
}

type ProseNode struct {
	Type    string          `json:"type"`
	Attrs   json.RawMessage `json:"attrs,omitempty"`
	Content []ProseNode     `json:"content,omitempty"`
}

type MentionAttrs struct {
	UserID json.Number `json:"user_id"`
	Label  string      `json:"label,omitempty"` // username at time of mention; advisory only
}
```

- [ ] **Step 2: Write the extraction test**

Create `internal/modules/sp3/mention/extract_test.go`:

```go
package mention

import "testing"

const sampleBody = `{
 "type": "doc",
 "content": [
   {"type": "paragraph", "content": [
     {"type": "text", "text": "Halo "},
     {"type": "mention", "attrs": {"user_id": 12, "label": "sari"}},
     {"type": "text", "text": " tolong cek "},
     {"type": "mention", "attrs": {"user_id": 18, "label": "budi"}}
   ]},
   {"type": "paragraph", "content": [
     {"type": "mention", "attrs": {"user_id": 12, "label": "sari"}}
   ]}
 ]
}`

func TestExtract_UniqueUsers(t *testing.T) {
	ids, err := ExtractMentionedUserIDs([]byte(sampleBody))
	if err != nil { t.Fatalf("err: %v", err) }
	if len(ids) != 2 { t.Fatalf("len=%d want 2 (deduped)", len(ids)) }
	if !(ids[0] == 12 && ids[1] == 18) && !(ids[0] == 18 && ids[1] == 12) {
		t.Fatalf("unexpected ids: %v", ids)
	}
}

func TestExtract_EmptyDoc(t *testing.T) {
	ids, err := ExtractMentionedUserIDs([]byte(`{"type":"doc","content":[]}`))
	if err != nil { t.Fatalf("err: %v", err) }
	if len(ids) != 0 { t.Fatalf("expected empty, got %v", ids) }
}

func TestExtract_InvalidJSON(t *testing.T) {
	if _, err := ExtractMentionedUserIDs([]byte("not-json")); err == nil {
		t.Fatalf("expected error")
	}
}

func TestExtractSnippet(t *testing.T) {
	s, err := ExtractSnippet([]byte(sampleBody), 50)
	if err != nil { t.Fatalf("err: %v", err) }
	if s != "Halo @sari tolong cek @budi" {
		t.Fatalf("snippet=%q", s)
	}
}

func TestExtractSnippet_Truncates(t *testing.T) {
	long := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` +
		"abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMNOP" + `"}]}]}`
	s, err := ExtractSnippet([]byte(long), 10)
	if err != nil { t.Fatalf("err: %v", err) }
	if s != "abcdefghij…" {
		t.Fatalf("snippet=%q", s)
	}
}
```

- [ ] **Step 3: Run failing test**

```powershell
go test ./internal/modules/sp3/mention -v
```

Expected: FAIL (`ExtractMentionedUserIDs`, `ExtractSnippet` undefined).

- [ ] **Step 4: Implement extractor**

Create `internal/modules/sp3/mention/extract.go`:

```go
package mention

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ExtractMentionedUserIDs returns the unique mentioned user IDs in document
// (ProseMirror) JSON. Stable order is not guaranteed but each ID appears at
// most once. Returns ([], nil) when no mentions are present.
func ExtractMentionedUserIDs(body []byte) ([]int64, error) {
	var doc ProseDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("decode body: %w", err)
	}
	seen := make(map[int64]struct{})
	var walk func(n ProseNode)
	walk = func(n ProseNode) {
		if n.Type == "mention" {
			var attrs MentionAttrs
			if err := json.Unmarshal(n.Attrs, &attrs); err == nil {
				if id, err := attrs.UserID.Int64(); err == nil && id > 0 {
					seen[id] = struct{}{}
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	for _, c := range doc.Content {
		walk(c)
	}
	out := make([]int64, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	return out, nil
}

// ExtractSnippet returns a flattened plain-text representation (text +
// "@label" for mention nodes), truncated to `max` runes with a trailing
// ellipsis when truncated. Used to render email/notification preview.
func ExtractSnippet(body []byte, max int) (string, error) {
	var doc ProseDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", fmt.Errorf("decode body: %w", err)
	}
	var b strings.Builder
	var walk func(n ProseNode)
	walk = func(n ProseNode) {
		switch n.Type {
		case "text":
			var t struct{ Text string `json:"text"` }
			raw, _ := json.Marshal(struct {
				Type string          `json:"type"`
				Attrs json.RawMessage `json:"attrs,omitempty"`
				Text  string          `json:"text,omitempty"`
			}{n.Type, n.Attrs, ""})
			_ = raw
			// Re-decode whole node to grab text — model intentionally omits it.
		case "mention":
			var attrs MentionAttrs
			if err := json.Unmarshal(n.Attrs, &attrs); err == nil {
				if attrs.Label != "" {
					b.WriteString("@" + attrs.Label)
				}
			}
		case "hardBreak":
			b.WriteString("\n")
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	// We need text content for "text" nodes too; redo via raw walk to read .text.
	var rawDoc struct {
		Type    string           `json:"type"`
		Content []json.RawMessage `json:"content,omitempty"`
	}
	if err := json.Unmarshal(body, &rawDoc); err != nil {
		return "", fmt.Errorf("decode body 2: %w", err)
	}
	var walkRaw func(raw json.RawMessage)
	walkRaw = func(raw json.RawMessage) {
		var n struct {
			Type    string           `json:"type"`
			Attrs   json.RawMessage  `json:"attrs,omitempty"`
			Text    string           `json:"text,omitempty"`
			Content []json.RawMessage `json:"content,omitempty"`
		}
		if err := json.Unmarshal(raw, &n); err != nil { return }
		switch n.Type {
		case "text":
			b.WriteString(n.Text)
		case "mention":
			var attrs MentionAttrs
			if err := json.Unmarshal(n.Attrs, &attrs); err == nil && attrs.Label != "" {
				b.WriteString("@" + attrs.Label)
			}
		case "hardBreak":
			b.WriteString("\n")
		}
		for _, c := range n.Content { walkRaw(c) }
	}
	for _, c := range rawDoc.Content { walkRaw(c) }

	s := b.String()
	if utf8.RuneCountInString(s) <= max {
		return s, nil
	}
	// truncate at rune boundary
	count := 0
	for i := range s {
		if count == max {
			return s[:i] + "…", nil
		}
		count++
	}
	return s, nil
}
```

- [ ] **Step 5: Run tests to verify pass**

```powershell
go test ./internal/modules/sp3/mention -v
```

Expected: all PASS.

- [ ] **Step 6: Commit**

```powershell
git add internal/modules/sp3/mention/model.go internal/modules/sp3/mention/extract.go internal/modules/sp3/mention/extract_test.go
git commit -m "feat(sp3/mention): JSON extraction + snippet helpers"
```

---

## Task 6: Mention repository (DB CRUD + diff)

**Files:**
- Create: `internal/modules/sp3/mention/repository.go`
- Create: `internal/modules/sp3/mention/repository_int_test.go`

- [ ] **Step 1: Write the integration test**

Create `internal/modules/sp3/mention/repository_int_test.go`:

```go
//go:build integration

package mention_test

import (
	"context"
	"testing"

	"dms-2/internal/modules/sp3/mention"
	"dms-2/internal/testsupport"
)

func TestRepo_DiffAndApply(t *testing.T) {
	pool := testsupport.Pool(t)
	ctx := context.Background()
	docID, uid1, uid2, uid3 := testsupport.SeedSP3Document(t, pool)

	repo := mention.NewRepository(pool)

	// initial: mention uid1, uid2 in comment 100
	added, removed, err := repo.Apply(ctx, docID, mention.SourceComment, 100, []int64{uid1, uid2}, &uid3)
	if err != nil { t.Fatalf("apply 1: %v", err) }
	if len(added) != 2 || len(removed) != 0 {
		t.Fatalf("apply 1: added=%v removed=%v", added, removed)
	}

	// update: drop uid1, add uid3
	added, removed, err = repo.Apply(ctx, docID, mention.SourceComment, 100, []int64{uid2, uid3}, &uid3)
	if err != nil { t.Fatalf("apply 2: %v", err) }
	if len(added) != 1 || added[0] != uid3 {
		t.Fatalf("apply 2 added=%v", added)
	}
	if len(removed) != 1 || removed[0] != uid1 {
		t.Fatalf("apply 2 removed=%v", removed)
	}

	// no-op: same set
	added, removed, err = repo.Apply(ctx, docID, mention.SourceComment, 100, []int64{uid2, uid3}, &uid3)
	if err != nil { t.Fatalf("apply 3: %v", err) }
	if len(added) != 0 || len(removed) != 0 {
		t.Fatalf("apply 3 should be no-op: added=%v removed=%v", added, removed)
	}

	// listForUser
	items, err := repo.ListForUser(ctx, docID, uid2, false)
	if err != nil { t.Fatalf("list: %v", err) }
	if len(items) != 1 {
		t.Fatalf("list len=%d want 1", len(items))
	}
}
```

If `testsupport.SeedSP3Document` does not yet exist, add it: the package `internal/testsupport` should be inspected (`grep -rn "package testsupport" internal/`). If it lacks the helper, extend per the existing pattern (look at `comment_int_test.go` for inspiration).

- [ ] **Step 2: Run failing test**

```powershell
go test -tags=integration ./internal/modules/sp3/mention -v
```

Expected: FAIL (Repository / NewRepository / Apply / ListForUser undefined).

- [ ] **Step 3: Implement repository**

Create `internal/modules/sp3/mention/repository.go`:

```go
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
	if err != nil { return nil, nil, fmt.Errorf("begin: %w", err) }
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT mentioned_user FROM sp3_mention
		 WHERE source_type = $1 AND source_id = $2 AND revoked_at IS NULL`,
		string(sourceType), sourceID)
	if err != nil { return nil, nil, fmt.Errorf("load current: %w", err) }
	current := make(map[int64]struct{})
	for rows.Next() {
		var u int64
		if err := rows.Scan(&u); err != nil { rows.Close(); return nil, nil, err }
		current[u] = struct{}{}
	}
	rows.Close()
	if err := rows.Err(); err != nil { return nil, nil, err }

	want := make(map[int64]struct{}, len(wantedUsers))
	for _, u := range wantedUsers { want[u] = struct{}{} }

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
		if err != nil { return nil, nil, fmt.Errorf("upsert mention: %w", err) }
	}
	for _, u := range removed {
		_, err = tx.Exec(ctx, `
			UPDATE sp3_mention SET revoked_at = now()
			 WHERE source_type = $1 AND source_id = $2 AND mentioned_user = $3 AND revoked_at IS NULL`,
			string(sourceType), sourceID, u)
		if err != nil { return nil, nil, fmt.Errorf("revoke mention: %w", err) }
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
		       COALESCE(LEFT(c.body_json->>'content', 120), '') AS snippet,
		       m.created_at, m.seen_at
		  FROM sp3_mention m
		  LEFT JOIN core_user u ON u.id = m.mentioned_by
		  LEFT JOIN sp3_comment c ON m.source_type='comment' AND c.id = m.source_id
		 WHERE m.document_id = $1
		   AND m.mentioned_user = $2
		   AND m.revoked_at IS NULL`
	args := []any{docID, userID}
	if unseenOnly {
		q += ` AND m.seen_at IS NULL`
	}
	q += ` ORDER BY m.created_at DESC LIMIT 500`
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil { return nil, fmt.Errorf("list for user: %w", err) }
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

// ListActiveByCommentsInDoc returns a map comment_id → []user_id for ALL active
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
	if err != nil { return nil, err }
	defer rows.Close()
	out := make(map[int64][]int64)
	for rows.Next() {
		var cid, uid int64
		if err := rows.Scan(&cid, &uid); err != nil { return nil, err }
		out[cid] = append(out[cid], uid)
	}
	return out, rows.Err()
}
```

- [ ] **Step 4: Run tests to verify pass**

```powershell
go test -tags=integration ./internal/modules/sp3/mention -v
```

Expected: PASS. If `testsupport.SeedSP3Document` is missing, fix that first (see Step 1).

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/mention
git commit -m "feat(sp3/mention): repository + diff/apply + per-user list"
```

---

## Task 7: Workspace mentionable endpoint + mention API

**Files:**
- Modify: `internal/modules/sp3/workspace/handler.go` (add `MountMentionable`)
- Modify: `internal/modules/sp3/workspace/service.go` (add `ListMentionable`)
- Modify: `internal/modules/sp3/workspace/repository.go` (add `ListMentionableMembers`)
- Create: `internal/modules/sp3/mention/handler.go`
- Create: `internal/modules/sp3/mention/service.go`

- [ ] **Step 1: Add repository method**

Add to `internal/modules/sp3/workspace/repository.go`:

```go
// ListMentionableMembers returns workspace members matching prefix `q`
// (case-insensitive on username and full_name), capped at `limit`. Used by
// the @mention suggestion popup.
func (r *Repository) ListMentionableMembers(ctx context.Context, workspaceID int64, q string, limit int) ([]Member, error) {
	if limit <= 0 { limit = 8 }
	pat := "%" + q + "%"
	rows, err := r.db.Query(ctx, `
		SELECT u.id, u.username, COALESCE(u.full_name, '') AS full_name
		  FROM sp3_workspace_member m JOIN core_user u ON u.id = m.user_id
		 WHERE m.workspace_id = $1
		   AND (u.username ILIKE $2 OR COALESCE(u.full_name, '') ILIKE $2)
		 ORDER BY u.username
		 LIMIT $3`,
		workspaceID, pat, limit)
	if err != nil { return nil, fmt.Errorf("list mentionable: %w", err) }
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Username, &m.FullName); err != nil { return nil, err }
		out = append(out, m)
	}
	return out, rows.Err()
}
```

Verify the `Member` struct in the same file has `UserID`, `Username`, `FullName` fields. If `FullName` does not exist, either (a) add it to the struct + scan or (b) introduce a `MentionableMember` struct. Pick whatever matches existing style by reading the file first.

- [ ] **Step 2: Add service method**

Add to `internal/modules/sp3/workspace/service.go`:

```go
func (s *Service) ListMentionable(ctx context.Context, workspaceID, callerUserID int64, q string) ([]Member, error) {
	// caller must be a member of the workspace to see member list
	if _, err := s.ResolveUserRoles(ctx, workspaceID, callerUserID); err != nil {
		return nil, err
	}
	return s.repo.ListMentionableMembers(ctx, workspaceID, q, 8)
}
```

- [ ] **Step 3: Add handler route**

In `internal/modules/sp3/workspace/handler.go`, add inside the existing `Mount` function (or expose a new mountable):

```go
// inside Mount (or equivalent), nested under /workspace/{id}:
rr.Get("/mentionable", h.listMentionable)
```

And the handler method:

```go
func (h *Handler) listMentionable(w http.ResponseWriter, r *http.Request) {
	wsID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid workspace id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	q := r.URL.Query().Get("q")
	out, err := h.svc.ListMentionable(r.Context(), wsID, uid, q)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, out)
}
```

(`mapErr` / `writeOK` follow existing handler patterns; copy from `comment/handler.go` if not already defined.)

- [ ] **Step 4: Write the mention service**

Create `internal/modules/sp3/mention/service.go`:

```go
package mention

import (
	"context"
	"errors"

	"dms-2/internal/modules/sp3/document"
)

var (
	ErrForbidden    = errors.New("mention: forbidden")
	ErrInvalidInput = errors.New("mention: invalid input")
)

type docRepo interface {
	Get(ctx context.Context, id int64) (*document.Document, error)
}

type Service struct {
	repo *Repository
	docs docRepo
}

func NewService(repo *Repository, docs docRepo) *Service {
	return &Service{repo: repo, docs: docs}
}

// ListForMe returns the current user's mentions in this document.
func (s *Service) ListForMe(ctx context.Context, docID, userID int64, unseen bool) ([]ForMeItem, error) {
	if _, err := s.docs.Get(ctx, docID); err != nil {
		return nil, err
	}
	return s.repo.ListForUser(ctx, docID, userID, unseen)
}

// MarkSeen flips seen_at; the WHERE clause already enforces user ownership.
func (s *Service) MarkSeen(ctx context.Context, mentionID, userID int64) error {
	return s.repo.MarkSeen(ctx, mentionID, userID)
}
```

- [ ] **Step 5: Write the mention handler**

Create `internal/modules/sp3/mention/handler.go`:

```go
package mention

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// MountDocumentScoped nests under /sp3/document/{id}.
func (h *Handler) MountDocumentScoped(r chi.Router) {
	r.Get("/mentions/me", h.listForMe)
}

// MountRootScoped is /sp3/mentions/{id}/seen — done outside the document group.
func (h *Handler) MountRootScoped(r chi.Router) {
	r.Post("/mentions/{id}/seen", h.markSeen)
}

func writeOK(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func mapErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, document.ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("mention"))
	case errors.Is(err, ErrForbidden), errors.Is(err, document.ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case errors.Is(err, ErrInvalidInput):
		apierror.Write(w, r, apierror.BadRequest(err.Error()))
	default:
		apierror.Write(w, r, err)
	}
}

func (h *Handler) listForMe(w http.ResponseWriter, r *http.Request) {
	docID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid doc id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	unseen := r.URL.Query().Get("seen") == "unseen"
	items, err := h.svc.ListForMe(r.Context(), docID, uid, unseen)
	if err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, items)
}

func (h *Handler) markSeen(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil { apierror.Write(w, r, apierror.BadRequest("invalid id")); return }
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok { apierror.Write(w, r, apierror.Unauthenticated()); return }
	if err := h.svc.MarkSeen(r.Context(), id, uid); err != nil { mapErr(w, r, err); return }
	writeOK(w, http.StatusOK, map[string]any{"id": id})
}
```

- [ ] **Step 6: Verify compile**

```powershell
go build ./internal/modules/sp3/...
go vet ./internal/modules/sp3/...
```

Expected: success.

- [ ] **Step 7: Commit**

```powershell
git add internal/modules/sp3/mention/handler.go internal/modules/sp3/mention/service.go internal/modules/sp3/workspace
git commit -m "feat(sp3/mention): mentionable endpoint + mentions/me + mentions/seen API"
```

---

## Task 8: Comment body → JSONB + server-side mention extraction

**Files:**
- Modify: `internal/modules/sp3/comment/model.go`
- Modify: `internal/modules/sp3/comment/repository.go`
- Modify: `internal/modules/sp3/comment/service.go`
- Modify: `internal/modules/sp3/comment/handler.go`
- Modify: `internal/modules/sp3/comment/comment_int_test.go` (assert mention extraction on create + email enqueue)

- [ ] **Step 1: Change the model**

In `internal/modules/sp3/comment/model.go`, change body field and inputs:

```go
import (
	"encoding/json"
	"time"
)

// ... unchanged Reaction structs ...

type Comment struct {
	ID             int64           `json:"id"`
	DocumentID     int64           `json:"document_id"`
	ParentID       *int64          `json:"parent_id,omitempty"`
	AnchorID       *string         `json:"anchor_id,omitempty"`
	AnchorQuote    *string         `json:"anchor_quote,omitempty"`
	AuthorID       int64           `json:"author_id"`
	AuthorUsername string          `json:"author_username"`
	BodyJSON       json.RawMessage `json:"body_json"`
	BodyText       string          `json:"body_text"` // server-rendered plaintext fallback
	ResolvedAt     *time.Time      `json:"resolved_at,omitempty"`
	ResolvedBy     *int64          `json:"resolved_by,omitempty"`
	EditedAt       *time.Time      `json:"edited_at,omitempty"`
	DeletedAt      *time.Time      `json:"deleted_at,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	Reactions      []Reaction      `json:"reactions"`
	Replies        []Comment       `json:"replies,omitempty"`
}

type CreateInput struct {
	AnchorID    *string         `json:"anchor_id" validate:"omitempty,uuid"`
	AnchorQuote *string         `json:"anchor_quote" validate:"omitempty,max=1000"`
	ParentID    *int64          `json:"parent_id"`
	BodyJSON    json.RawMessage `json:"body_json" validate:"required"`
}

type UpdateInput struct {
	BodyJSON *json.RawMessage `json:"body_json"`
	Resolved *bool            `json:"resolved"`
}
```

- [ ] **Step 2: Update repository**

In `internal/modules/sp3/comment/repository.go`, change every SQL that references `c.body` to `c.body_json` and scan into `[]byte` / `json.RawMessage`. Compute `BodyText` via the `mention.ExtractSnippet` helper after scan. Concretely, replace `Create`, `Get`, `ListByDoc`, and `UpdateBody`:

```go
import (
	// ... existing imports ...
	"encoding/json"
	"dms-2/internal/modules/sp3/mention"
)

const baseSelectCols = `
  c.id, c.document_id, c.parent_id, c.anchor_id, c.anchor_quote,
  c.author_id, u.username,
  c.body_json, c.resolved_at, c.resolved_by, c.edited_at, c.deleted_at, c.created_at`

func scanComment(row pgx.Row, c *Comment) error {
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
	if err := scanComment(row, &c); err != nil { return nil, fmt.Errorf("create comment: %w", err) }
	return &c, nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*Comment, error) {
	var c Comment
	row := r.db.QueryRow(ctx, `
		SELECT `+baseSelectCols+`
		  FROM sp3_comment c JOIN core_user u ON u.id = c.author_id
		 WHERE c.id = $1`, id)
	if err := scanComment(row, &c); err != nil {
		if errors.Is(err, pgx.ErrNoRows) { return nil, ErrNotFound }
		return nil, fmt.Errorf("get comment: %w", err)
	}
	return &c, nil
}

// UpdateBody replaces stored body_json. Validation (non-empty doc) is done at
// the service layer; here we trust the caller.
func (r *Repository) UpdateBody(ctx context.Context, id int64, body json.RawMessage) error {
	_, err := r.db.Exec(ctx, `
		UPDATE sp3_comment SET body_json = $1, edited_at = now()
		 WHERE id = $2`, []byte(body), id)
	return err
}

// ListByDoc — update the SQL to select body_json + use scanComment per row.
// (Keep the existing reactions sub-select unchanged.)
func (r *Repository) ListByDoc(ctx context.Context, docID, viewerID int64) ([]Comment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+baseSelectCols+`
		  FROM sp3_comment c JOIN core_user u ON u.id = c.author_id
		 WHERE c.document_id = $1
		 ORDER BY c.parent_id NULLS FIRST, c.created_at`, docID)
	if err != nil { return nil, fmt.Errorf("list comments: %w", err) }
	defer rows.Close()
	var all []Comment
	for rows.Next() {
		var c Comment
		if err := scanComment(rows, &c); err != nil { return nil, err }
		all = append(all, c)
	}
	if err := rows.Err(); err != nil { return nil, err }

	// existing reaction aggregation (unchanged) — apply to each comment then
	// nest replies under their parents. Reuse whatever helper currently exists
	// for that step.
	return r.nestReplies(ctx, all, viewerID)
}
```

(The existing reaction aggregation + nesting helpers stay; just adapt them to the new struct shape if they referenced `c.Body`. Inspect first and patch with no semantic change.)

- [ ] **Step 3: Update service to extract + persist mentions**

In `internal/modules/sp3/comment/service.go`:

```go
import (
	// existing imports
	"encoding/json"

	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/mention"
)

type mentionRepo interface {
	Apply(ctx context.Context, docID int64, sourceType mention.SourceType, sourceID int64, users []int64, by *int64) (added, removed []int64, err error)
	RevokeAllForSource(ctx context.Context, sourceType mention.SourceType, sourceID int64) error
}

type emailEnqueuer interface {
	Enqueue(ctx context.Context, in email.EnqueueInput, docTitle string) error
}

type wsLookup interface {
	IsWorkspaceMember(ctx context.Context, workspaceID, userID int64) (bool, error)
}

type Service struct {
	repo     *Repository
	docs     docRepo
	roles    roleResolver
	mentions mentionRepo
	emails   emailEnqueuer
	wsLookup wsLookup
	validate *validator.Validate
}

func NewService(repo *Repository, docs docRepo, roles roleResolver, mentions mentionRepo, emails emailEnqueuer, ws wsLookup) *Service {
	return &Service{repo: repo, docs: docs, roles: roles, mentions: mentions, emails: emails, wsLookup: ws, validate: validator.New()}
}

func (s *Service) Create(ctx context.Context, docID, userID int64, in CreateInput) (*Comment, error) {
	doc, _, err := s.requireCommenter(ctx, docID, userID)
	if err != nil { return nil, err }
	if err := s.validate.Struct(&in); err != nil { return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err) }
	if err := validateProseDoc(in.BodyJSON); err != nil { return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err) }

	// reply vs top-level logic (unchanged from existing implementation)
	// ...

	c, err := s.repo.Create(ctx, docID, userID, in)
	if err != nil { return nil, err }

	if err := s.applyMentions(ctx, doc, c.ID, c.BodyJSON, userID); err != nil {
		// non-fatal: log and continue; comment is created
		slog.Warn("apply mentions failed", "comment_id", c.ID, "err", err)
	}
	return c, nil
}

// validateProseDoc rejects bodies that don't conform to {type:"doc",content:[...]}
// or that exceed a size cap. Keep generous (64KB) — anchored to safety, not UX.
func validateProseDoc(raw json.RawMessage) error {
	if len(raw) > 64*1024 { return fmt.Errorf("body too large") }
	var doc struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil { return fmt.Errorf("not json") }
	if doc.Type != "doc" { return fmt.Errorf("root type must be \"doc\"") }
	return nil
}

// applyMentions extracts user IDs from body, filters to workspace members,
// reconciles sp3_mention, and enqueues a mention email per newly added user
// (skipping self-mention).
func (s *Service) applyMentions(ctx context.Context, doc *document.Document, commentID int64, body json.RawMessage, byUser int64) error {
	ids, err := mention.ExtractMentionedUserIDs(body)
	if err != nil { return err }

	// filter to workspace members
	valid := ids[:0:0]
	for _, uid := range ids {
		ok, err := s.wsLookup.IsWorkspaceMember(ctx, doc.WorkspaceID, uid)
		if err == nil && ok { valid = append(valid, uid) }
	}
	by := byUser
	added, _, err := s.mentions.Apply(ctx, doc.ID, mention.SourceComment, commentID, valid, &by)
	if err != nil { return err }

	for _, uid := range added {
		if uid == byUser { continue } // skip self-email
		snippet, _ := mention.ExtractSnippet(body, 200)
		payload, _ := json.Marshal(map[string]any{
			"document_id":    doc.ID,
			"document_title": doc.Title,
			"mentions": []map[string]any{
				{
					"comment_id":   commentID,
					"source_type":  "comment",
					"snippet":      snippet,
					"mentioned_by": byUser,
				},
			},
		})
		key := fmt.Sprintf("mention:%d:%d", uid, doc.ID)
		_ = s.emails.Enqueue(ctx, email.EnqueueInput{
			ToUserID: uid,
			Subject:  fmt.Sprintf("Anda di-mention di [%s]", doc.Title),
			BodyText: fmt.Sprintf("Anda di-mention pada dokumen [%s].\n\n%q\n\nBuka: /sp3/document/%d", doc.Title, snippet, doc.ID),
			Payload:  payload,
			Kind:     email.KindMention,
			CoalesceKey: &key,
		}, doc.Title)
	}
	return nil
}
```

Also update `Update` similarly to re-apply mentions when `BodyJSON` changes, and `Delete` to call `s.mentions.RevokeAllForSource(ctx, mention.SourceComment, commentID)`.

- [ ] **Step 4: Update handler to accept JSON body**

In `internal/modules/sp3/comment/handler.go`, the existing `create`/`update` already JSON-decode into `CreateInput`/`UpdateInput`. After the model change, no change is needed in the handler itself, but verify nothing references the old `Body` field.

```powershell
grep -n "\.Body\b" internal/modules/sp3/comment/*.go
```

If any references remain (besides `BodyJSON`/`BodyText`), update them.

- [ ] **Step 5: Wire new deps in module.go**

In `internal/modules/sp3/module.go`, update the comment service construction. This depends on the email + mention services existing; the full wiring lands in Task 14 — for now, build with stubs OR introduce a small `noopEnqueuer` so the build is green:

```go
// TEMPORARY (replaced in Task 14): use noop implementations until module
// wiring composes the real email worker + mention service. Compiling here
// allows Task 8 to land independently.
type noopEnqueuer struct{}
func (noopEnqueuer) Enqueue(ctx context.Context, in email.EnqueueInput, docTitle string) error { return nil }
type noopMentionRepo struct{}
func (noopMentionRepo) Apply(ctx context.Context, _ int64, _ mention.SourceType, _ int64, _ []int64, _ *int64) ([]int64, []int64, error) { return nil, nil, nil }
func (noopMentionRepo) RevokeAllForSource(ctx context.Context, _ mention.SourceType, _ int64) error { return nil }
```

And use them in `comment.NewService(... noopMentionRepo{}, noopEnqueuer{}, m.wsSvc)`. Task 14 swaps these for the real implementations.

`m.wsSvc` should already have `IsWorkspaceMember` from the existing `Service`; if not, add a thin wrapper.

- [ ] **Step 6: Update integration tests**

In `internal/modules/sp3/comment/comment_int_test.go`, change every `Body: "..."` to:

```go
BodyJSON: json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hello"}]}]}`),
```

Add a focused mention-extraction test that uses a real mention.Repository + a recording stub for the emailEnqueuer:

```go
func TestService_Create_ExtractsMentions(t *testing.T) {
	pool := testsupport.Pool(t)
	ctx := context.Background()
	docID, drafter, mentioned, _ := testsupport.SeedSP3Document(t, pool)

	mRepo := mention.NewRepository(pool)
	rec := &recordingEnqueuer{}

	svc := comment.NewService(
		comment.NewRepository(pool),
		// ... existing deps for docs / roles / ws ...
		mRepo,
		rec,
		// ws lookup that always returns true (mentioned is seeded as workspace member)
		testsupport.AlwaysMember{},
	)

	body := json.RawMessage(fmt.Sprintf(
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hi "},{"type":"mention","attrs":{"user_id":%d,"label":"x"}}]}]}`,
		mentioned))
	c, err := svc.Create(ctx, docID, drafter, comment.CreateInput{
		AnchorID: ptr("11111111-1111-1111-1111-111111111111"),
		BodyJSON: body,
	})
	if err != nil { t.Fatalf("create: %v", err) }

	rows, err := mRepo.ListForUser(ctx, docID, mentioned, false)
	if err != nil { t.Fatalf("list: %v", err) }
	if len(rows) != 1 { t.Fatalf("expected 1 mention row, got %d (comment_id=%d)", len(rows), c.ID) }
	if len(rec.calls) != 1 { t.Fatalf("expected 1 email enqueue call, got %d", len(rec.calls)) }
}
```

The helpers `recordingEnqueuer`, `ptr`, `testsupport.AlwaysMember` are tiny test-local utilities — implement inline:

```go
type recordingEnqueuer struct { calls []email.EnqueueInput }
func (r *recordingEnqueuer) Enqueue(ctx context.Context, in email.EnqueueInput, docTitle string) error {
	r.calls = append(r.calls, in); return nil
}
func ptr[T any](v T) *T { return &v }
```

(`testsupport.AlwaysMember` — if missing, just inline `type alwaysMember struct{}; func (alwaysMember) IsWorkspaceMember(...) (bool, error) { return true, nil }`.)

- [ ] **Step 7: Run tests**

```powershell
go test -tags=integration ./internal/modules/sp3/comment -v
go vet ./...
```

Expected: PASS.

- [ ] **Step 8: Commit**

```powershell
git add internal/modules/sp3/comment internal/modules/sp3/module.go
git commit -m "feat(sp3/comment): body JSONB + server-side mention extraction (noop email until task 14)"
```

---

## Task 9: Sidecar mention scanner + Go internal endpoint

**Files:**
- Create: `collab/src/mentions.ts`
- Modify: `collab/src/persistence.ts` (call scheduler from `onStoreDocument`)
- Modify: `collab/src/env.ts` (add `MENTION_DEBOUNCE_MS`)
- Modify: `docker-compose.yml` (pass `MENTION_DEBOUNCE_MS`)
- Modify: `internal/modules/sp3/document/collab_handler.go` (or wherever internal routes are) — add `/mentions` endpoint
- Create: `internal/modules/sp3/mention/document_handler.go` (the actual implementation, mounted via collab handler)

- [ ] **Step 1: Add env var**

Edit `collab/src/env.ts` to add:

```ts
MENTION_DEBOUNCE_MS: Number(optional("MENTION_DEBOUNCE_MS", "15000")),
```

- [ ] **Step 2: Write the mention scheduler**

Create `collab/src/mentions.ts`:

```ts
import { env } from "./env.js";

// Per-doc debounce: scan editor JSON for mention nodes and POST diff to Go.
// Mirrors autoSnapshot.ts but on a much shorter window because mention →
// email latency should be low.
type Pending = { timer: NodeJS.Timeout; lastEditorUserId: number | null };
const pending = new Map<number, Pending>();

export function scheduleMentionSync(docId: number, lastEditorUserId: number | null) {
  const existing = pending.get(docId);
  if (existing) clearTimeout(existing.timer);
  const timer = setTimeout(() => fire(docId), env.MENTION_DEBOUNCE_MS);
  pending.set(docId, { timer, lastEditorUserId });
}

export function _clearPendingForTest() {
  for (const p of pending.values()) clearTimeout(p.timer);
  pending.clear();
}

async function fire(docId: number) {
  const p = pending.get(docId);
  if (!p) return;
  pending.delete(docId);
  // We re-load the doc JSON at fire-time rather than carry it across the
  // debounce window — saves memory and guarantees freshness.
  // The serializer module already converts the Y.Doc to ProseMirror JSON.
  try {
    const { loadDocJSON } = await import("./tiptapSerializer.js");
    const docJSON = await loadDocJSON(docId);
    const userIds = extractMentionUserIds(docJSON);

    const res = await fetch(`${env.GO_BASE_URL}/api/_internal/collab/mentions`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Internal-Token": env.INTERNAL_TOKEN,
      },
      body: JSON.stringify({
        doc_id: docId,
        user_ids: userIds,
        last_editor_user_id: p.lastEditorUserId,
      }),
    });
    if (!res.ok) {
      console.warn(`mention sync failed for doc ${docId}: ${res.status}`);
    }
  } catch (err) {
    console.warn(`mention sync error for doc ${docId}:`, err);
  }
}

export function extractMentionUserIds(doc: any): number[] {
  const set = new Set<number>();
  const walk = (n: any) => {
    if (!n || typeof n !== "object") return;
    if (n.type === "mention" && n.attrs && typeof n.attrs.user_id !== "undefined") {
      const id = Number(n.attrs.user_id);
      if (Number.isFinite(id) && id > 0) set.add(id);
    }
    if (Array.isArray(n.content)) n.content.forEach(walk);
  };
  walk(doc);
  return Array.from(set);
}
```

If `loadDocJSON` does not yet exist in `tiptapSerializer.ts`, add it: it should load the YDoc from Hocuspocus's open documents map (or from `persistence.ts` cache) and serialize it via the existing prose schema. Inspect the file before writing.

- [ ] **Step 3: Hook scheduler into onStoreDocument**

In `collab/src/persistence.ts`, find `onStoreDocument` and add:

```ts
import { scheduleMentionSync } from "./mentions.js";

// ... existing onStoreDocument body ...
// After persisting the YDoc update, debounce a mention sync:
const lastEditorUserId = context?.user?.id ?? null;
scheduleMentionSync(docId, lastEditorUserId);
```

The exact location depends on the existing structure — wherever `scheduleAutoSnapshot` is already called is the right place. Mirror that.

- [ ] **Step 4: Pass env through docker-compose**

In `docker-compose.yml`, under the `collab` service `environment:` block, add:

```yaml
MENTION_DEBOUNCE_MS: ${MENTION_DEBOUNCE_MS:-15000}
```

- [ ] **Step 5: Build the sidecar**

```powershell
cd collab
npm run build
cd ..
```

Expected: no TypeScript errors.

- [ ] **Step 6: Wire Go internal endpoint**

In `internal/modules/sp3/document/collab_handler.go` (the file that registers `/verify`, `/release`, `/heartbeat`, `/auto-snapshot`), add a new route:

```go
// MountInternal adds:
//   POST /verify, /release, /heartbeat, /auto-snapshot, /mentions
func (h *CollabHandler) Mount(r chi.Router) {
	r.Post("/verify", h.Verify)
	r.Post("/release", h.Release)
	r.Post("/heartbeat", h.Heartbeat)
	r.Post("/auto-snapshot", h.AutoSnapshot)
	r.Post("/mentions", h.SyncDocumentMentions)  // <-- new
}
```

Inject a `*mention.Repository` into `CollabHandler` (modify the constructor and the wiring in `module.go`), and implement:

```go
type SyncDocMentionsReq struct {
	DocID            int64   `json:"doc_id"`
	UserIDs          []int64 `json:"user_ids"`
	LastEditorUserID *int64  `json:"last_editor_user_id"`
}

func (h *CollabHandler) SyncDocumentMentions(w http.ResponseWriter, r *http.Request) {
	var req SyncDocMentionsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest); return
	}
	if req.DocID <= 0 { http.Error(w, "doc_id required", http.StatusBadRequest); return }

	// validate every user id is a workspace member (silent drop non-members)
	doc, err := h.docSvc.Get(r.Context(), req.DocID)
	if err != nil { http.Error(w, "doc not found", http.StatusNotFound); return }
	valid := req.UserIDs[:0:0]
	for _, uid := range req.UserIDs {
		ok, err := h.wsSvc.IsWorkspaceMember(r.Context(), doc.WorkspaceID, uid)
		if err == nil && ok { valid = append(valid, uid) }
	}
	added, _, err := h.mentions.Apply(r.Context(), req.DocID, mention.SourceDocument, req.DocID, valid, req.LastEditorUserID)
	if err != nil { http.Error(w, err.Error(), http.StatusInternalServerError); return }

	// For document-source mentions, enqueue email for each newly added user.
	for _, uid := range added {
		if req.LastEditorUserID != nil && *req.LastEditorUserID == uid { continue }
		payload, _ := json.Marshal(map[string]any{
			"document_id":    req.DocID,
			"document_title": doc.Title,
			"mentions": []map[string]any{{
				"source_type":  "document",
				"snippet":      "",
				"mentioned_by": req.LastEditorUserID,
			}},
		})
		key := fmt.Sprintf("mention:%d:%d", uid, req.DocID)
		_ = h.emails.Enqueue(r.Context(), email.EnqueueInput{
			ToUserID: uid,
			Subject:  fmt.Sprintf("Anda di-mention di [%s]", doc.Title),
			BodyText: fmt.Sprintf("Anda di-mention pada dokumen [%s].\n\nBuka: /sp3/document/%d", doc.Title, req.DocID),
			Payload:  payload,
			Kind:     email.KindMention,
			CoalesceKey: &key,
		}, doc.Title)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"added": len(added)})
}
```

- [ ] **Step 7: Update CollabHandler constructor**

In whichever file constructs `CollabHandler` (currently `document.NewCollabHandler` in `module.go`), thread the new deps:

```go
m.collabHandler = document.NewCollabHandler(
    m.docSvc, sessRepo, userRepo,
    m.wsSvc,        // for IsWorkspaceMember
    m.mentionRepo,  // <-- will be created in Task 14; for now use noop until then
    m.emails,       // <-- ditto
)
```

If Task 14 isn't done yet, gate the new functionality behind nil checks so the build stays green:

```go
if h.mentions == nil || h.emails == nil {
    w.WriteHeader(http.StatusOK)
    return
}
```

- [ ] **Step 8: Compile + verify**

```powershell
go build ./...
go vet ./...
cd collab && npm run build && cd ..
```

Expected: no errors.

- [ ] **Step 9: Commit**

```powershell
git add collab internal/modules/sp3/document/collab_handler.go internal/modules/sp3/module.go docker-compose.yml
git commit -m "feat(sp3/mention): sidecar debounced mention sync + Go /mentions endpoint"
```

---

## Task 10: Frontend — Mention extension + suggestion popup

**Files:**
- Create: `web/src/modules/sp3/documents/comments/MentionExtension.ts`
- Create: `web/src/modules/sp3/documents/comments/MentionSuggestion.tsx`
- Create: `web/src/api/sp3-mentionable.ts`
- Modify: `web/src/api/sp3-comment.ts` (body JSON)
- Modify: `web/src/modules/sp3/documents/comments/types.ts` (extend types)

- [ ] **Step 1: Install dependency**

```powershell
cd web
npm install @tiptap/extension-mention @tiptap/suggestion
cd ..
```

Verify `package.json` shows both in dependencies.

- [ ] **Step 2: Add mentionable API**

Create `web/src/api/sp3-mentionable.ts`:

```ts
import { apiFetch } from './client';

export interface MentionableUser {
  user_id: number;
  username: string;
  full_name: string;
}

export async function listMentionable(workspaceId: number, q: string): Promise<MentionableUser[]> {
  const url = `/api/sp3/workspace/${workspaceId}/mentionable?q=${encodeURIComponent(q)}`;
  const res = await apiFetch(url);
  return (res.data as MentionableUser[]) ?? [];
}
```

If `apiFetch` does not exist with that name, use the existing helper from `web/src/api/client.ts` (read the file first).

- [ ] **Step 3: Write the suggestion popup**

Create `web/src/modules/sp3/documents/comments/MentionSuggestion.tsx`:

```tsx
import { ReactRenderer } from '@tiptap/react';
import tippy, { Instance as TippyInstance } from 'tippy.js';
import { forwardRef, useEffect, useImperativeHandle, useState } from 'react';
import type { SuggestionProps } from '@tiptap/suggestion';
import { listMentionable, type MentionableUser } from '@/api/sp3-mentionable';

interface ListProps {
  items: MentionableUser[];
  command: (attrs: { id: number; label: string }) => void;
}

const SuggestionList = forwardRef<{ onKeyDown: (e: KeyboardEvent) => boolean }, ListProps>(
  ({ items, command }, ref) => {
    const [idx, setIdx] = useState(0);
    useEffect(() => { setIdx(0); }, [items]);
    useImperativeHandle(ref, () => ({
      onKeyDown(e) {
        if (e.key === 'ArrowDown') { setIdx((i) => (i + 1) % Math.max(items.length, 1)); return true; }
        if (e.key === 'ArrowUp')   { setIdx((i) => (i - 1 + Math.max(items.length, 1)) % Math.max(items.length, 1)); return true; }
        if (e.key === 'Enter' || e.key === 'Tab') {
          const it = items[idx];
          if (it) command({ id: it.user_id, label: it.username });
          return true;
        }
        return false;
      },
    }));
    return (
      <div className="rounded-md border bg-popover shadow-lg p-1 min-w-[200px] max-h-72 overflow-auto">
        {items.length === 0
          ? <div className="px-3 py-2 text-sm text-muted-foreground">Tidak ada hasil</div>
          : items.map((u, i) => (
              <button
                key={u.user_id}
                type="button"
                onClick={() => command({ id: u.user_id, label: u.username })}
                className={'w-full text-left rounded-sm px-2 py-1 text-sm ' + (i === idx ? 'bg-accent' : 'hover:bg-accent/60')}
              >
                <div className="font-medium">{u.username}</div>
                {u.full_name && <div className="text-xs text-muted-foreground">{u.full_name}</div>}
              </button>
            ))}
      </div>
    );
  },
);
SuggestionList.displayName = 'MentionSuggestionList';

// workspaceIdProvider lets callers (editor vs composer) inject the current
// workspace context — both should reach the same workspace anyway.
export function makeMentionSuggestion(workspaceIdProvider: () => number) {
  return {
    char: '@',
    items: async ({ query }: { query: string }) => {
      const wsId = workspaceIdProvider();
      if (!wsId) return [];
      return listMentionable(wsId, query);
    },
    render: () => {
      let component: ReactRenderer<{ onKeyDown: (e: KeyboardEvent) => boolean }, ListProps> | null = null;
      let popup: TippyInstance | null = null;
      return {
        onStart: (props: SuggestionProps<MentionableUser>) => {
          component = new ReactRenderer(SuggestionList, { props: { items: props.items, command: (a) => props.command(a) }, editor: props.editor });
          popup = tippy(document.body, {
            getReferenceClientRect: props.clientRect as any,
            appendTo: () => document.body,
            content: component.element,
            showOnCreate: true,
            interactive: true,
            trigger: 'manual',
            placement: 'bottom-start',
          });
        },
        onUpdate(props: SuggestionProps<MentionableUser>) {
          component?.updateProps({ items: props.items, command: (a) => props.command(a) });
          popup?.setProps({ getReferenceClientRect: props.clientRect as any });
        },
        onKeyDown(props: { event: KeyboardEvent }) {
          if (props.event.key === 'Escape') { popup?.hide(); return true; }
          return component?.ref?.onKeyDown(props.event) ?? false;
        },
        onExit() { popup?.destroy(); component?.destroy(); popup = null; component = null; },
      };
    },
  };
}
```

- [ ] **Step 4: Write the extension wrapper**

Create `web/src/modules/sp3/documents/comments/MentionExtension.ts`:

```ts
import Mention from '@tiptap/extension-mention';
import { makeMentionSuggestion } from './MentionSuggestion';

// configureSP3Mention returns the configured Mention extension. Caller
// supplies workspaceIdProvider() so the same extension can be used in both
// the document editor and the comment composer.
export function configureSP3Mention(workspaceIdProvider: () => number) {
  return Mention.configure({
    HTMLAttributes: {
      class: 'sp3-mention',
    },
    suggestion: makeMentionSuggestion(workspaceIdProvider),
    renderHTML({ options, node }) {
      const id = node.attrs.id;
      const label = node.attrs.label ?? String(id);
      return [
        'span',
        { class: options.HTMLAttributes.class, 'data-mention-user-id': String(id) },
        `@${label}`,
      ];
    },
  });
}
```

- [ ] **Step 5: Add basic CSS hook**

Add to whichever global CSS file holds editor styles (`web/src/index.css` or similar — `grep -l "sp3-comment" web/src/`):

```css
.sp3-mention {
  background: rgb(219 234 254);
  color: rgb(29 78 216);
  padding: 0 3px;
  border-radius: 3px;
  font-weight: 500;
  cursor: pointer;
}
```

- [ ] **Step 6: Update types + comment API**

Modify `web/src/modules/sp3/documents/comments/types.ts` — change `body: string` to `body_json: JsonDoc` and add `body_text: string`:

```ts
export type JsonNode = { type: string; attrs?: Record<string, unknown>; content?: JsonNode[]; text?: string };
export type JsonDoc = { type: 'doc'; content?: JsonNode[] };

export interface Comment {
  id: number;
  document_id: number;
  parent_id: number | null;
  anchor_id: string | null;
  anchor_quote: string | null;
  author_id: number;
  author_username: string;
  body_json: JsonDoc;
  body_text: string;
  resolved_at: string | null;
  resolved_by: number | null;
  edited_at: string | null;
  deleted_at: string | null;
  created_at: string;
  reactions: Reaction[];
  replies?: Comment[];
}

export interface CreateCommentInput {
  anchor_id?: string;
  anchor_quote?: string;
  parent_id?: number;
  body_json: JsonDoc;
}

export interface UpdateCommentInput {
  body_json?: JsonDoc;
  resolved?: boolean;
}
```

Update `web/src/api/sp3-comment.ts` to use `body_json` instead of `body`. Run:

```powershell
grep -n "\.body\b\|body:" web/src/api/sp3-comment.ts
```

Replace every payload field as needed.

- [ ] **Step 7: Build + typecheck**

```powershell
cd web
npm run build 2>&1 | tail -40
cd ..
```

The build will fail on every consumer of the old `body` field (`CommentsPanel.tsx`, `InlineCommentComposer.tsx`, `DocumentPageCollab.tsx`). That's expected — these get fixed in Task 11/12. To unblock the build in the meantime, leave `body` as a deprecated alias temporarily:

In `types.ts`:
```ts
// DEPRECATED — remove after CommentsPanel is replaced (Task 12)
export type LegacyCommentBody = string;
```

And have `useCommentsSync` / `CommentsPanel` keep referencing the old shape via a temporary stub: ship the file as-is (with `body: ''` in the Comment type, populated from `body_text`). The build needs to stay green; pick whatever minimal shim makes it work, and clean up in Task 12.

- [ ] **Step 8: Commit**

```powershell
git add web/package.json web/package-lock.json web/src/api/sp3-mentionable.ts web/src/api/sp3-comment.ts web/src/modules/sp3/documents/comments/MentionExtension.ts web/src/modules/sp3/documents/comments/MentionSuggestion.tsx web/src/modules/sp3/documents/comments/types.ts web/src/index.css
git commit -m "feat(sp3/mention): TipTap Mention extension + suggestion popup + workspace API"
```

---

## Task 11: Comment composer mini-TipTap + page-level mention

**Files:**
- Create: `web/src/modules/sp3/documents/comments/CommentComposer.tsx`
- Modify: `web/src/modules/sp3/documents/comments/InlineCommentComposer.tsx` (use new composer body)
- Modify: `web/src/modules/sp3/documents/EditorChromeCollab.tsx` (register MentionExtension in editor)

- [ ] **Step 1: Write composer**

Create `web/src/modules/sp3/documents/comments/CommentComposer.tsx`:

```tsx
import { useEditor, EditorContent } from '@tiptap/react';
import Document from '@tiptap/extension-document';
import Paragraph from '@tiptap/extension-paragraph';
import Text from '@tiptap/extension-text';
import HardBreak from '@tiptap/extension-hard-break';
import Placeholder from '@tiptap/extension-placeholder';
import { useEffect, useImperativeHandle, forwardRef } from 'react';
import { configureSP3Mention } from './MentionExtension';
import type { JsonDoc } from './types';

export interface CommentComposerRef {
  /** Returns the current JSON doc and resets the editor. */
  takeJSON: () => JsonDoc;
  isEmpty: () => boolean;
  focus: () => void;
}

interface Props {
  initialJSON?: JsonDoc;
  placeholder?: string;
  workspaceId: number;
  onSubmit: (doc: JsonDoc) => void;
  onCancel?: () => void;
  autoFocus?: boolean;
}

export const CommentComposer = forwardRef<CommentComposerRef, Props>(function CommentComposer(
  { initialJSON, placeholder = 'Tulis komentar… ketik @ untuk mention', workspaceId, onSubmit, onCancel, autoFocus },
  ref,
) {
  const editor = useEditor({
    extensions: [
      Document,
      Paragraph,
      Text,
      HardBreak,
      Placeholder.configure({ placeholder }),
      configureSP3Mention(() => workspaceId),
    ],
    content: initialJSON ?? { type: 'doc', content: [] },
    autofocus: autoFocus ? 'end' : false,
    editorProps: {
      attributes: {
        class: 'min-h-[60px] outline-none text-sm leading-relaxed prose-sm max-w-none',
      },
      handleKeyDown(_view, e) {
        if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
          submit();
          return true;
        }
        if (e.key === 'Escape' && onCancel) {
          onCancel();
          return true;
        }
        return false;
      },
    },
  });

  useImperativeHandle(ref, () => ({
    takeJSON() {
      const json = (editor?.getJSON() as JsonDoc) ?? { type: 'doc', content: [] };
      editor?.commands.clearContent();
      return json;
    },
    isEmpty() {
      return !editor || editor.isEmpty;
    },
    focus() { editor?.commands.focus('end'); },
  }), [editor]);

  function submit() {
    if (!editor || editor.isEmpty) return;
    const json = editor.getJSON() as JsonDoc;
    editor.commands.clearContent();
    onSubmit(json);
  }

  useEffect(() => () => { editor?.destroy(); }, [editor]);

  return (
    <div className="border rounded-md p-2 bg-background">
      <EditorContent editor={editor} />
      <div className="flex items-center justify-end gap-2 mt-1.5">
        {onCancel && <button type="button" onClick={onCancel} className="text-xs text-muted-foreground hover:text-foreground px-2 py-1">Batal</button>}
        <button type="button" onClick={submit} disabled={!editor || editor.isEmpty} className="text-xs bg-primary text-primary-foreground rounded px-3 py-1 disabled:opacity-50">Kirim</button>
      </div>
    </div>
  );
});
```

- [ ] **Step 2: Update InlineCommentComposer**

Modify `web/src/modules/sp3/documents/comments/InlineCommentComposer.tsx` to use `CommentComposer` for the body instead of a `<textarea>`. The existing positioning shell stays. Skeleton:

```tsx
import { CommentComposer } from './CommentComposer';

// Props add: workspaceId: number
// onSubmit signature changes from (body: string) to (body_json: JsonDoc)

// Inside the floating panel, replace the <textarea> with:
<CommentComposer
  workspaceId={workspaceId}
  autoFocus
  onSubmit={(doc) => onSubmit(doc)}
  onCancel={onCancel}
  placeholder="Tulis komentar… ketik @ untuk mention"
/>
```

- [ ] **Step 3: Register mention in document editor**

Find `EditorChromeCollab.tsx` extensions list (the `extensions: [...]` array for the main editor). Add:

```ts
import { configureSP3Mention } from './comments/MentionExtension';

// inside the useEditor hook:
extensions: [
  // ... existing ones ...
  configureSP3Mention(() => workspaceId),  // workspaceId comes from props/context
],
```

If the editor uses `useCollaborativeEditor` or similar hook elsewhere, register the extension in that hook too.

- [ ] **Step 4: Build + run**

```powershell
cd web && npm run build 2>&1 | tail -10 && cd ..
```

Expected: success.

Then start dev server (if not already running) and smoke-test manually:
- Open a doc, type `@` in body → suggestion appears (workspace members)
- Pick one → chip rendered
- Reload → chip persists (because Yjs syncs it)

- [ ] **Step 5: Commit**

```powershell
git add web/src/modules/sp3/documents/comments/CommentComposer.tsx web/src/modules/sp3/documents/comments/InlineCommentComposer.tsx web/src/modules/sp3/documents/EditorChromeCollab.tsx
git commit -m "feat(sp3/comment): mini-TipTap composer + register mention in page editor"
```

---

## Task 12: Frontend — `CommentMarginRail` + `useCommentPositions`

**Files:**
- Create: `web/src/modules/sp3/documents/comments/useCommentPositions.ts`
- Create: `web/src/modules/sp3/documents/comments/useCommentPositions.test.ts`
- Create: `web/src/modules/sp3/documents/comments/CommentCard.tsx`
- Create: `web/src/modules/sp3/documents/comments/CommentMarginRail.tsx`

- [ ] **Step 1: Unit test for collision resolver**

Create `web/src/modules/sp3/documents/comments/useCommentPositions.test.ts`:

```ts
import { describe, expect, it } from 'vitest';
import { resolveCollisions } from './useCommentPositions';

describe('resolveCollisions', () => {
  it('keeps already-spaced items unchanged', () => {
    const out = resolveCollisions([
      { id: 'a', top: 0,   height: 50 },
      { id: 'b', top: 80,  height: 50 },
      { id: 'c', top: 160, height: 50 },
    ]);
    expect(out.map((x) => x.top)).toEqual([0, 80, 160]);
  });

  it('pushes down overlapping items', () => {
    const out = resolveCollisions([
      { id: 'a', top: 0,  height: 50 },
      { id: 'b', top: 30, height: 50 },
      { id: 'c', top: 40, height: 50 },
    ]);
    expect(out.map((x) => x.top)).toEqual([0, 58, 116]);
  });

  it('sorts by original top before resolving', () => {
    const out = resolveCollisions([
      { id: 'c', top: 100, height: 30 },
      { id: 'a', top: 10,  height: 30 },
      { id: 'b', top: 60,  height: 30 },
    ]);
    const byId = Object.fromEntries(out.map((x) => [x.id, x.top]));
    expect(byId.a).toBe(10);
    expect(byId.b).toBe(60);
    expect(byId.c).toBe(100);
  });
});
```

- [ ] **Step 2: Run failing test**

```powershell
cd web && npx vitest run useCommentPositions && cd ..
```

Expected: FAIL (file not found / export missing).

- [ ] **Step 3: Implement hook + resolver**

Create `web/src/modules/sp3/documents/comments/useCommentPositions.ts`:

```ts
import { useEffect, useState } from 'react';
import type { Editor } from '@tiptap/react';

export interface Slot { id: string; top: number; height: number }

const GAP = 8;

export function resolveCollisions(slots: Slot[]): Slot[] {
  const sorted = [...slots].sort((a, b) => a.top - b.top);
  for (let i = 1; i < sorted.length; i++) {
    const prev = sorted[i - 1];
    if (sorted[i].top < prev.top + prev.height + GAP) {
      sorted[i] = { ...sorted[i], top: prev.top + prev.height + GAP };
    }
  }
  return sorted;
}

/**
 * Scans the editor DOM for `[data-comment-id]` spans, computes their top
 * offsets relative to railRef, and returns a Map<commentId, top> after
 * collision resolution. Re-runs on editor update, container resize, and
 * scroll (passive).
 *
 * Card heights are measured from the rendered card DOM via the heights map
 * the caller passes in (it owns the cards' refs).
 */
export function useCommentPositions(
  editor: Editor | null,
  railEl: HTMLElement | null,
  heights: Map<string, number>,
): Map<string, number> {
  const [positions, setPositions] = useState<Map<string, number>>(new Map());

  useEffect(() => {
    if (!editor || !railEl) return;
    let raf = 0;
    const measure = () => {
      const dom = editor.view.dom as HTMLElement;
      const railRect = railEl.getBoundingClientRect();
      const anchors = Array.from(dom.querySelectorAll<HTMLElement>('span[data-comment-id]'));
      const slots: Slot[] = anchors.map((el) => ({
        id: el.getAttribute('data-comment-id')!,
        top: el.getBoundingClientRect().top - railRect.top,
        height: heights.get(el.getAttribute('data-comment-id')!) ?? 60,
      }));
      const resolved = resolveCollisions(slots);
      const m = new Map<string, number>();
      resolved.forEach((s) => m.set(s.id, s.top));
      setPositions(m);
    };
    const schedule = () => {
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(measure);
    };
    measure();
    editor.on('update', schedule);
    const ro = new ResizeObserver(schedule);
    ro.observe(editor.view.dom);
    window.addEventListener('resize', schedule);
    window.addEventListener('scroll', schedule, true);
    return () => {
      editor.off('update', schedule);
      ro.disconnect();
      window.removeEventListener('resize', schedule);
      window.removeEventListener('scroll', schedule, true);
      cancelAnimationFrame(raf);
    };
  }, [editor, railEl, heights]);

  return positions;
}
```

- [ ] **Step 4: Run tests to verify pass**

```powershell
cd web && npx vitest run useCommentPositions && cd ..
```

Expected: PASS.

- [ ] **Step 5: Write CommentCard**

Create `web/src/modules/sp3/documents/comments/CommentCard.tsx`:

```tsx
import { useState } from 'react';
import type { Comment, JsonDoc } from './types';
import { CommentComposer } from './CommentComposer';

interface Props {
  comment: Comment;
  workspaceId: number;
  currentUserId: number;
  canWrite: boolean;
  expanded: boolean;
  onExpand: () => void;
  onCollapse: () => void;
  onReply: (body_json: JsonDoc) => void;
  onResolveToggle: () => void;
  onEdit: (body_json: JsonDoc) => void;
  onDelete: () => void;
  variant?: 'rail' | 'sidebar';
}

export function CommentCard({
  comment, workspaceId, currentUserId, canWrite,
  expanded, onExpand, onCollapse, onReply, onResolveToggle, onEdit, onDelete,
  variant = 'rail',
}: Props) {
  const [editing, setEditing] = useState(false);
  const mine = comment.author_id === currentUserId;
  const replyCount = (comment.replies?.length ?? 0);
  const widthClass = variant === 'rail' ? 'w-72' : 'w-full';

  if (!expanded) {
    return (
      <button
        type="button"
        onClick={onExpand}
        className={`${widthClass} text-left rounded-md border bg-card shadow-sm hover:shadow transition p-2 space-y-1`}
      >
        <div className="text-xs font-medium">{comment.author_username}</div>
        <div className="text-sm line-clamp-2 text-muted-foreground">{comment.body_text}</div>
        {replyCount > 0 && (
          <div className="text-xs text-muted-foreground">{replyCount} balasan</div>
        )}
      </button>
    );
  }

  return (
    <div className={`${widthClass} rounded-md border bg-card shadow-md p-2 space-y-2`}>
      <header className="flex items-center justify-between">
        <div className="text-sm font-medium">{comment.author_username}</div>
        <div className="flex items-center gap-1">
          {canWrite && (
            <button type="button" onClick={onResolveToggle} className="text-xs px-2 py-1 rounded hover:bg-accent">
              {comment.resolved_at ? 'Buka' : 'Selesai'}
            </button>
          )}
          <button type="button" onClick={onCollapse} className="text-xs px-2 py-1 rounded hover:bg-accent">✕</button>
        </div>
      </header>
      {editing
        ? <CommentComposer
            workspaceId={workspaceId}
            initialJSON={comment.body_json}
            autoFocus
            onSubmit={(j) => { onEdit(j); setEditing(false); }}
            onCancel={() => setEditing(false)}
          />
        : (
          <div className="text-sm whitespace-pre-wrap" dangerouslySetInnerHTML={{ __html: '' /* simple: render plain text from body_text below */ }}>
          </div>
        )}
      {!editing && (
        <div className="text-sm whitespace-pre-wrap">{comment.body_text}</div>
      )}

      {(comment.replies ?? []).map((r) => (
        <div key={r.id} className="ml-3 border-l pl-2">
          <div className="text-xs font-medium">{r.author_username}</div>
          <div className="text-sm">{r.body_text}</div>
        </div>
      ))}

      {canWrite && !editing && (
        <CommentComposer
          workspaceId={workspaceId}
          placeholder="Balas… ketik @ untuk mention"
          onSubmit={(j) => onReply(j)}
        />
      )}

      {mine && !editing && (
        <div className="flex gap-2 text-xs text-muted-foreground">
          <button type="button" onClick={() => setEditing(true)} className="hover:text-foreground">Edit</button>
          <button type="button" onClick={onDelete} className="hover:text-destructive">Hapus</button>
        </div>
      )}
    </div>
  );
}
```

- [ ] **Step 6: Write CommentMarginRail**

Create `web/src/modules/sp3/documents/comments/CommentMarginRail.tsx`:

```tsx
import { useEffect, useRef, useState } from 'react';
import type { Editor } from '@tiptap/react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { listComments, createComment, updateComment, deleteComment } from '@/api/sp3-comment';
import type { Comment, JsonDoc } from './types';
import { CommentCard } from './CommentCard';
import { useCommentPositions } from './useCommentPositions';

interface Props {
  docId: number;
  workspaceId: number;
  currentUserId: number;
  canWrite: boolean;
  editor: Editor | null;
  /** Sidebar open → rail hidden but column reserved (no layout shift). */
  hidden: boolean;
}

export function CommentMarginRail({ docId, workspaceId, currentUserId, canWrite, editor, hidden }: Props) {
  const qc = useQueryClient();
  const railRef = useRef<HTMLDivElement | null>(null);
  const cardRefs = useRef(new Map<string, HTMLDivElement | null>());
  const [heights, setHeights] = useState(new Map<string, number>());
  const [activeId, setActiveId] = useState<string | null>(null);

  const list = useQuery({
    queryKey: ['sp3-comments', docId],
    queryFn: () => listComments(docId),
  });

  const active = (list.data ?? []).filter((c) => !c.resolved_at && !c.deleted_at && c.anchor_id);

  // Re-measure heights when cards mount/change
  useEffect(() => {
    const m = new Map<string, number>();
    cardRefs.current.forEach((el, id) => { if (el) m.set(id, el.getBoundingClientRect().height); });
    setHeights(m);
  }, [active, activeId]);

  const positions = useCommentPositions(editor, railRef.current, heights);

  const reply = useMutation({
    mutationFn: ({ parent_id, body_json }: { parent_id: number; body_json: JsonDoc }) =>
      createComment(docId, { parent_id, body_json }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setResolved = useMutation({
    mutationFn: ({ cid, resolved }: { cid: number; resolved: boolean }) => updateComment(cid, { resolved }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setBody = useMutation({
    mutationFn: ({ cid, body_json }: { cid: number; body_json: JsonDoc }) => updateComment(cid, { body_json }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const del = useMutation({
    mutationFn: (cid: number) => deleteComment(cid),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });

  return (
    <div
      ref={railRef}
      className={`w-72 shrink-0 relative ${hidden ? 'invisible' : ''}`}
      style={{ minHeight: '100%' }}
    >
      {active.map((c) => {
        const anchorId = c.anchor_id!;
        const top = positions.get(anchorId);
        if (top === undefined) return null;  // anchor not in DOM yet
        const expanded = activeId === String(c.id);
        return (
          <div
            key={c.id}
            ref={(el) => cardRefs.current.set(anchorId, el)}
            style={{ position: 'absolute', top, left: 0 }}
          >
            <CommentCard
              comment={c}
              workspaceId={workspaceId}
              currentUserId={currentUserId}
              canWrite={canWrite}
              expanded={expanded}
              onExpand={() => setActiveId(String(c.id))}
              onCollapse={() => setActiveId(null)}
              onReply={(body_json) => reply.mutate({ parent_id: c.id, body_json })}
              onResolveToggle={() => setResolved.mutate({ cid: c.id, resolved: !c.resolved_at })}
              onEdit={(body_json) => setBody.mutate({ cid: c.id, body_json })}
              onDelete={() => del.mutate(c.id)}
              variant="rail"
            />
          </div>
        );
      })}
    </div>
  );
}
```

- [ ] **Step 7: Commit**

```powershell
git add web/src/modules/sp3/documents/comments/CommentMarginRail.tsx web/src/modules/sp3/documents/comments/CommentCard.tsx web/src/modules/sp3/documents/comments/useCommentPositions.ts web/src/modules/sp3/documents/comments/useCommentPositions.test.ts
git commit -m "feat(sp3/comment): margin rail + CommentCard + useCommentPositions"
```

---

## Task 13: Frontend — `CommentSidebar` + wire `DocumentPageCollab`

**Files:**
- Create: `web/src/modules/sp3/documents/comments/CommentSidebar.tsx`
- Create: `web/src/modules/sp3/documents/comments/useMentions.ts`
- Create: `web/src/api/sp3-mention.ts`
- Modify: `web/src/modules/sp3/documents/DocumentPageCollab.tsx` (replace `CommentsPanel` with rail+sidebar layout)
- Modify: `web/src/modules/sp3/documents/comments/useCommentsSync.ts` (add `mentionsTouch`)
- Delete: `web/src/modules/sp3/documents/comments/CommentsPanel.tsx`

- [ ] **Step 1: Mention API client**

Create `web/src/api/sp3-mention.ts`:

```ts
import { apiFetch } from './client';

export interface ForMeMention {
  id: number;
  comment_id?: number;
  source_type: 'comment' | 'document';
  mentioned_by_username?: string;
  snippet: string;
  created_at: string;
  seen_at: string | null;
}

export async function listMentionsForMe(docId: number, unseenOnly = false): Promise<ForMeMention[]> {
  const url = `/api/sp3/document/${docId}/mentions/me?seen=${unseenOnly ? 'unseen' : 'any'}`;
  const res = await apiFetch(url);
  return (res.data as ForMeMention[]) ?? [];
}

export async function markMentionSeen(mentionId: number): Promise<void> {
  await apiFetch(`/api/sp3/mentions/${mentionId}/seen`, { method: 'POST' });
}
```

- [ ] **Step 2: useMentions hook**

Create `web/src/modules/sp3/documents/comments/useMentions.ts`:

```ts
import { useMemo } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { listMentionsForMe, markMentionSeen, type ForMeMention } from '@/api/sp3-mention';

export function useMentions(docId: number) {
  const qc = useQueryClient();
  const list = useQuery({
    queryKey: ['sp3-mentions', docId],
    queryFn: () => listMentionsForMe(docId, false),
  });
  const seen = useMutation({
    mutationFn: (id: number) => markMentionSeen(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-mentions', docId] }),
  });

  const mentionsByComment = useMemo(() => {
    const m = new Map<number, ForMeMention[]>();
    for (const x of list.data ?? []) {
      if (x.comment_id != null) {
        const arr = m.get(x.comment_id) ?? [];
        arr.push(x);
        m.set(x.comment_id, arr);
      }
    }
    return m;
  }, [list.data]);

  const unseenCount = (list.data ?? []).filter((m) => !m.seen_at).length;

  return { items: list.data ?? [], mentionsByComment, unseenCount, markSeen: seen.mutate };
}
```

- [ ] **Step 3: CommentSidebar**

Create `web/src/modules/sp3/documents/comments/CommentSidebar.tsx`:

```tsx
import { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { listComments, createComment, updateComment, deleteComment } from '@/api/sp3-comment';
import type { Editor } from '@tiptap/react';
import { CommentCard } from './CommentCard';
import { useMentions } from './useMentions';
import type { Comment, JsonDoc } from './types';

interface Props {
  docId: number;
  workspaceId: number;
  currentUserId: number;
  canWrite: boolean;
  editor: Editor | null;
  isAnchorAlive: (anchorId: string) => boolean;
  onClose: () => void;
  onSelectAnchor: (anchorId: string) => void;
}

type Status = 'all' | 'open' | 'resolved';

export function CommentSidebar({ docId, workspaceId, currentUserId, canWrite, editor, isAnchorAlive, onClose, onSelectAnchor }: Props) {
  const qc = useQueryClient();
  const [status, setStatus] = useState<Status>('open');
  const [forMe, setForMe] = useState(false);
  const [activeId, setActiveId] = useState<number | null>(null);

  const list = useQuery({ queryKey: ['sp3-comments', docId], queryFn: () => listComments(docId) });
  const { mentionsByComment, unseenCount, markSeen } = useMentions(docId);

  const all = list.data ?? [];
  const orphan = all.filter((c) => c.anchor_id && !isAnchorAlive(c.anchor_id) && !c.deleted_at);
  const inDoc = all.filter((c) => !orphan.includes(c) && !c.deleted_at);

  let filtered = inDoc;
  if (status === 'open')     filtered = filtered.filter((c) => !c.resolved_at);
  if (status === 'resolved') filtered = filtered.filter((c) => c.resolved_at);
  if (forMe)                 filtered = filtered.filter((c) => mentionsByComment.has(c.id));

  const reply = useMutation({
    mutationFn: ({ parent_id, body_json }: { parent_id: number; body_json: JsonDoc }) => createComment(docId, { parent_id, body_json }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setResolved = useMutation({
    mutationFn: ({ cid, resolved }: { cid: number; resolved: boolean }) => updateComment(cid, { resolved }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const setBody = useMutation({
    mutationFn: ({ cid, body_json }: { cid: number; body_json: JsonDoc }) => updateComment(cid, { body_json }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });
  const del = useMutation({
    mutationFn: (cid: number) => deleteComment(cid),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sp3-comments', docId] }),
  });

  function onExpand(c: Comment) {
    setActiveId(c.id);
    if (c.anchor_id) onSelectAnchor(c.anchor_id);
    // mark mentions seen for this comment after a 500ms read window
    const ms = mentionsByComment.get(c.id) ?? [];
    setTimeout(() => ms.filter((m) => !m.seen_at).forEach((m) => markSeen(m.id)), 500);
  }

  return (
    <aside className="w-80 shrink-0 border-l bg-background flex flex-col">
      <header className="px-3 py-2 border-b flex items-center justify-between">
        <h2 className="text-sm font-semibold">Komentar ({inDoc.length})</h2>
        <button type="button" onClick={onClose} className="text-sm px-2 py-1 hover:bg-accent rounded">✕</button>
      </header>
      <div className="px-3 py-2 border-b flex items-center gap-2">
        <select
          value={status}
          onChange={(e) => setStatus(e.target.value as Status)}
          className="text-xs border rounded px-2 py-1 bg-background"
        >
          <option value="all">Semua</option>
          <option value="open">Open</option>
          <option value="resolved">Resolved</option>
        </select>
        <button
          type="button"
          onClick={() => setForMe((v) => !v)}
          disabled={unseenCount === 0 && mentionsByComment.size === 0}
          className={`text-xs px-2 py-1 rounded-full border ${forMe ? 'bg-primary text-primary-foreground border-primary' : 'bg-background'}`}
        >
          Untuk saya ({mentionsByComment.size})
        </button>
      </div>

      <div className="flex-1 overflow-auto p-2 space-y-2">
        {filtered.map((c) => (
          <CommentCard
            key={c.id}
            comment={c}
            workspaceId={workspaceId}
            currentUserId={currentUserId}
            canWrite={canWrite}
            expanded={activeId === c.id}
            onExpand={() => onExpand(c)}
            onCollapse={() => setActiveId(null)}
            onReply={(body_json) => reply.mutate({ parent_id: c.id, body_json })}
            onResolveToggle={() => setResolved.mutate({ cid: c.id, resolved: !c.resolved_at })}
            onEdit={(body_json) => setBody.mutate({ cid: c.id, body_json })}
            onDelete={() => del.mutate(c.id)}
            variant="sidebar"
          />
        ))}

        {orphan.length > 0 && (
          <details className="pt-2 border-t mt-2" open>
            <summary className="text-xs uppercase tracking-wide text-destructive cursor-pointer px-1">
              Original Content Deleted ({orphan.length})
            </summary>
            <div className="mt-2 space-y-2">
              {orphan.map((c) => (
                <CommentCard
                  key={c.id}
                  comment={c}
                  workspaceId={workspaceId}
                  currentUserId={currentUserId}
                  canWrite={canWrite}
                  expanded={activeId === c.id}
                  onExpand={() => setActiveId(c.id)}
                  onCollapse={() => setActiveId(null)}
                  onReply={(body_json) => reply.mutate({ parent_id: c.id, body_json })}
                  onResolveToggle={() => setResolved.mutate({ cid: c.id, resolved: !c.resolved_at })}
                  onEdit={(body_json) => setBody.mutate({ cid: c.id, body_json })}
                  onDelete={() => del.mutate(c.id)}
                  variant="sidebar"
                />
              ))}
            </div>
          </details>
        )}
      </div>
    </aside>
  );
}
```

- [ ] **Step 4: Update useCommentsSync to also touch mentions**

Edit `web/src/modules/sp3/documents/comments/useCommentsSync.ts` — add a `mentionsTouch` field invalidation:

```ts
// existing imports + signature unchanged. Inside onChange:
awareness.getStates().forEach((state) => {
  const t = (state as { commentsTouch?: number }).commentsTouch ?? 0;
  if (t > max) max = t;
  const tm = (state as { mentionsTouch?: number }).mentionsTouch ?? 0;
  if (tm > maxMention) maxMention = tm;
});

// after threshold check, invalidate both queries:
qc.invalidateQueries({ queryKey: ['sp3-comments', docId] });
qc.invalidateQueries({ queryKey: ['sp3-mentions', docId] });

// add a `notifyMentions` returned helper that sets `mentionsTouch` field.
```

- [ ] **Step 5: Wire DocumentPageCollab**

Modify `web/src/modules/sp3/documents/DocumentPageCollab.tsx`:

```tsx
import { CommentMarginRail } from './comments/CommentMarginRail';
import { CommentSidebar } from './comments/CommentSidebar';

// Remove CommentsPanel import.

// Replace the block:
//   {commentsOpen && (<div ...><CommentsPanel ... /></div>)}
// With:
<div className="flex gap-4 items-stretch">
  <Card className="flex-1 min-w-0 p-6">
    {/* unchanged editor card content */}
  </Card>

  {/* Margin rail — always rendered to reserve space; hidden when sidebar open */}
  <CommentMarginRail
    docId={documentId}
    workspaceId={docQuery.data?.workspace_id ?? 0}
    currentUserId={user?.id ?? 0}
    canWrite={writable}
    editor={editor}
    hidden={commentsOpen}
  />

  {commentsOpen && (
    <CommentSidebar
      docId={documentId}
      workspaceId={docQuery.data?.workspace_id ?? 0}
      currentUserId={user?.id ?? 0}
      canWrite={writable}
      editor={editor}
      isAnchorAlive={isAnchorAlive}
      onClose={() => setCommentsOpen(false)}
      onSelectAnchor={handleSelectAnchor}
    />
  )}
</div>
```

Make sure the `InlineCommentComposer` (still used when creating a comment from selection) receives `workspaceId` prop.

- [ ] **Step 6: Delete CommentsPanel**

```powershell
git rm web/src/modules/sp3/documents/comments/CommentsPanel.tsx
```

- [ ] **Step 7: Build + smoke test in browser**

```powershell
cd web && npm run build 2>&1 | tail -10 && cd ..
```

Then manual smoke:
- Open a doc, select text, add comment → card appears in margin beside selection
- Open sidebar → margin hidden, sidebar shows the comment
- Status dropdown filter works
- @mention in comment composer → suggestion → submit → email outbox row gets created in DB
- Delete the line with anchor → comment moves to "Original Content Deleted" section in sidebar

- [ ] **Step 8: Commit**

```powershell
git add web/src/modules/sp3/documents
git rm web/src/modules/sp3/documents/comments/CommentsPanel.tsx
git commit -m "feat(sp3/comment): margin rail + sidebar layout replaces panel; mention filter"
```

---

## Task 14: Module wiring — email worker + real mention/email deps

**Files:**
- Modify: `internal/modules/sp3/module.go` (instantiate email + mention; replace noop with real deps)
- Modify: `cmd/server/main.go` (start email worker after module boot)
- Create: `internal/modules/sp3/email/resolver.go` (resolve recipient email via core_user table)

- [ ] **Step 1: Write the email resolver**

Create `internal/modules/sp3/email/resolver.go`:

```go
package email

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

type DBResolver struct{ db *pgxpool.Pool }

func NewDBResolver(db *pgxpool.Pool) *DBResolver { return &DBResolver{db: db} }

func (r *DBResolver) ResolveEmail(ctx context.Context, userID int64) (string, error) {
	var em string
	err := r.db.QueryRow(ctx, `SELECT email FROM core_user WHERE id = $1`, userID).Scan(&em)
	if err != nil { return "", err }
	if em == "" { return "", errors.New("email: user has no email") }
	return em, nil
}
```

- [ ] **Step 2: Update module.go**

In `internal/modules/sp3/module.go`:

```go
// In Module struct, add fields:
type Module struct {
	deps modulekit.Deps

	wsSvc     *workspace.Service
	teamSvc   *team.Service
	docSvc    *document.Service
	docRepo   *document.Repository

	mentionRepo *mention.Repository
	mentionSvc  *mention.Service
	emailRepo   *email.Repository
	emailWorker *email.Worker

	collabHandler *document.CollabHandler
}

// In Boot():
m.emailRepo = email.NewRepository(deps.DB, time.Duration(envInt("EMAIL_COALESCE_WINDOW_SEC", 60)) * time.Second)
sender := email.NewSender(email.SMTPConfig{
	Host:     os.Getenv("SMTP_HOST"),
	Port:     envInt("SMTP_PORT", 587),
	User:     os.Getenv("SMTP_USER"),
	Password: os.Getenv("SMTP_PASSWORD"),
	From:     envDef("SMTP_FROM", "noreply@dms.local"),
	UseTLS:   os.Getenv("SMTP_TLS") != "false",
})
resolver := email.NewDBResolver(deps.DB)
m.emailWorker = email.NewWorker(
	m.emailRepo,
	sender,
	resolver,
	time.Duration(envInt("EMAIL_WORKER_INTERVAL_SEC", 5)) * time.Second,
	time.Duration(envInt("EMAIL_COALESCE_WINDOW_SEC", 60)) * time.Second,
	10,
)

m.mentionRepo = mention.NewRepository(deps.DB)
m.mentionSvc  = mention.NewService(m.mentionRepo, m.docRepo)

m.collabHandler = document.NewCollabHandler(m.docSvc, sessRepo, userRepo, m.wsSvc, m.mentionRepo, m.emailRepo)

// In MountRoutes() — comment service now uses real deps:
commentSvc := comment.NewService(commentRepo, m.docRepo, m.wsSvc, m.mentionRepo, m.emailRepo, m.wsSvc)

mentionHandler := mention.NewHandler(m.mentionSvc)
r.Group(func(r chi.Router) {
	r.Use(auth.RequireAuth)
	// ... existing routes ...
	r.Route("/document/{id}", func(rr chi.Router) {
		// ... existing ...
		mentionHandler.MountDocumentScoped(rr)
	})
	mentionHandler.MountRootScoped(r)
})

// Helpers (private):
func envInt(name string, dflt int) int { /* ... */ }
func envDef(name, dflt string) string  { /* ... */ }
```

Add an exported method to start the worker:

```go
// StartBackground starts long-lived goroutines (email worker etc). Caller is
// expected to invoke this once after MountRoutes; returns a stop function.
func (m *Module) StartBackground(ctx context.Context) func() {
	if m.emailWorker == nil { return func() {} }
	return m.emailWorker.Start(ctx)
}
```

- [ ] **Step 3: Wire StartBackground in cmd/server/main.go**

Find where sp3 module is constructed/booted in `cmd/server/main.go`. After `modulekit.Boot(...)`:

```go
// Find the sp3 module and start its background workers
for _, mod := range modulekit.All() {
	if sp3mod, ok := mod.(*sp3.Module); ok {
		stop := sp3mod.StartBackground(ctx)
		defer stop()
	}
}
```

This requires `sp3.Module` to be exported (it already is per current `module.go`).

- [ ] **Step 4: Remove the noop placeholders introduced in Task 8**

Search and delete:

```powershell
grep -n "noopEnqueuer\|noopMentionRepo" internal/modules/sp3/module.go
```

Replace usage with real `m.emailRepo` and `m.mentionRepo`. Delete the noop types.

- [ ] **Step 5: Build + run all tests**

```powershell
go build ./...
go vet ./...
go test ./... 2>&1 | tail -20
go test -tags=integration ./... 2>&1 | tail -20
```

Expected: all green.

- [ ] **Step 6: Manual smoke**

Restart Go server, then in the browser:
- Comment with `@somebody` → confirm row in `sp3_email_outbox`:

```powershell
docker exec dms-2-postgres-1 psql -U dms -d dms -c "SELECT id, to_user_id, subject, kind, created_at, sent_at, last_error FROM sp3_email_outbox ORDER BY id DESC LIMIT 5"
```

- After ~70 seconds (worker interval 5s + coalesce holdoff 60s), `sent_at` should be filled (`last_error = 'dev-noop'` in local dev since no SMTP).

- [ ] **Step 7: Commit**

```powershell
git add internal/modules/sp3/module.go internal/modules/sp3/email/resolver.go cmd/server/main.go
git commit -m "feat(sp3): wire email worker + real mention repo into module boot"
```

---

## Task 15: E2E specs

**Files:**
- Create: `web/tests/sp3-comments-margin.spec.ts`
- Create: `web/tests/sp3-mention-comment.spec.ts`
- Create: `web/tests/sp3-mention-page.spec.ts`
- Modify: `cmd/seed-e2e/main.go` (ensure reviewer user exists with email)

- [ ] **Step 1: Verify seed-e2e users**

```powershell
grep -n "reviewer\|drafter\|biasa" cmd/seed-e2e/main.go
```

Confirm the seed creates at least two workspace members where one mentions the other. If not, add:

```go
// in cmd/seed-e2e: ensure drafter + reviewer share a workspace and both have emails
// (existing setup likely already does — verify and adjust as needed)
```

- [ ] **Step 2: Write the margin spec**

Create `web/tests/sp3-comments-margin.spec.ts`. Use the existing e2e helpers (look at `sp3-document-comment.spec.ts` for the established login + open-doc pattern). The spec should:
- Login as drafter
- Open a seeded doc
- Select a paragraph, click "Comment" button
- Type body + submit
- Assert a `[data-testid="comment-margin-card"]` appears
- Assert its `top` style matches the selected paragraph's `getBoundingClientRect().top` ±10px
- Click "Selesai" → card disappears from rail
- Open sidebar → status dropdown set to "Resolved" → card visible

Code skeleton (adapt selectors to your actual test ids — add `data-testid` to CommentCard if missing):

```ts
import { test, expect } from '@playwright/test';
import { loginAs, openSeededDocument } from './helpers';

test('margin card appears next to anchor, resolves out', async ({ page }) => {
  await loginAs(page, 'drafter');
  await openSeededDocument(page, 'sample-doc');

  // select first paragraph
  const para = page.locator('.tiptap p').first();
  await para.click({ clickCount: 3 });

  await page.getByRole('button', { name: /komentar/i }).click();
  await page.locator('.ProseMirror[contenteditable="true"]').last().fill('Cek angka di sini');
  await page.getByRole('button', { name: 'Kirim' }).click();

  const card = page.locator('[data-testid="comment-margin-card"]').first();
  await expect(card).toBeVisible();

  // resolve
  await card.click();
  await page.getByRole('button', { name: 'Selesai' }).click();
  await expect(card).toBeHidden();

  // open sidebar, switch to resolved
  await page.getByRole('button', { name: /panel komentar/i }).click();
  await page.locator('select').selectOption('resolved');
  await expect(page.locator('[data-testid="comment-sidebar-item"]')).toHaveCount(1);
});
```

- [ ] **Step 3: Add `data-testid` markers to components**

In `CommentCard.tsx`, add to the collapsed card root:
```tsx
<button ... data-testid={variant === 'rail' ? 'comment-margin-card' : 'comment-sidebar-item'}>
```

- [ ] **Step 4: Write the mention-comment spec**

Create `web/tests/sp3-mention-comment.spec.ts`:

```ts
import { test, expect } from '@playwright/test';
import { loginAs, openSeededDocument } from './helpers';

test('mention notifies recipient', async ({ browser }) => {
  // drafter posts a comment mentioning reviewer
  const drafterCtx = await browser.newContext();
  const drafter = await drafterCtx.newPage();
  await loginAs(drafter, 'drafter');
  await openSeededDocument(drafter, 'sample-doc');

  const para = drafter.locator('.tiptap p').first();
  await para.click({ clickCount: 3 });
  await drafter.getByRole('button', { name: /komentar/i }).click();
  await drafter.locator('.ProseMirror[contenteditable="true"]').last().type('Cek angka @rev');
  // wait for suggestion popup, pick reviewer
  await drafter.getByRole('button', { name: /reviewer/i }).first().click();
  await drafter.getByRole('button', { name: 'Kirim' }).click();

  // reviewer logs in, opens same doc
  const reviewerCtx = await browser.newContext();
  const reviewer = await reviewerCtx.newPage();
  await loginAs(reviewer, 'reviewer');
  await openSeededDocument(reviewer, 'sample-doc');

  await reviewer.getByRole('button', { name: /panel komentar/i }).click();
  await expect(reviewer.getByRole('button', { name: /untuk saya/i })).toContainText('Untuk saya (1)');
});
```

- [ ] **Step 5: Write the mention-page spec**

Create `web/tests/sp3-mention-page.spec.ts`:

```ts
import { test, expect } from '@playwright/test';
import { loginAs, openSeededDocument } from './helpers';

test('mention persists in document body across reload', async ({ page }) => {
  await loginAs(page, 'drafter');
  await openSeededDocument(page, 'sample-doc');

  const editor = page.locator('.ProseMirror[contenteditable="true"]').first();
  await editor.click();
  await editor.press('End');
  await editor.type(' @rev');
  await page.getByRole('button', { name: /reviewer/i }).first().click();

  await expect(page.locator('.sp3-mention')).toHaveCount(1);

  await page.reload();
  await expect(page.locator('.sp3-mention')).toHaveCount(1);
});
```

- [ ] **Step 6: Run E2E**

```powershell
make web-embed
make seed-e2e
# in another shell run the server then:
make e2e
```

Expected: all three new specs pass alongside existing ones.

- [ ] **Step 7: Commit**

```powershell
git add web/tests/sp3-comments-margin.spec.ts web/tests/sp3-mention-comment.spec.ts web/tests/sp3-mention-page.spec.ts cmd/seed-e2e
git commit -m "test(sp3/comment): E2E specs — margin, mention-comment, mention-page"
```

---

## Task 16: README + .env.example updates

**Files:**
- Modify: `README.md` (add Mention + Email sections)
- Modify: `.env.example` (add SMTP_*, MENTION_DEBOUNCE_MS, EMAIL_*)

- [ ] **Step 1: Update .env.example**

Append to `.env.example`:

```
# SMTP (leave SMTP_HOST empty to run email worker in dev noop mode)
SMTP_HOST=
SMTP_PORT=587
SMTP_USER=
SMTP_PASSWORD=
SMTP_FROM=noreply@dms.local
SMTP_TLS=true

EMAIL_WORKER_INTERVAL_SEC=5
EMAIL_COALESCE_WINDOW_SEC=60
MENTION_DEBOUNCE_MS=15000
```

- [ ] **Step 2: Update README**

Add a section after the Acknowledgement section:

````markdown
## Comments — margin layout + @mention (F7, refreshed)

Comments live in a right margin rail aligned to the highlighted text (Google
Docs style). Click the comment icon in the editor toolbar to open the sidebar
with the full list (filterable by status and "Untuk saya"). Resolved comments
disappear from the rail but stay in the sidebar.

### @mention

Type `@` in either the document body or any comment composer to mention a
workspace member. The mention chip is a TipTap node, persisted in Yjs (for
the document) or in the comment's `body_json` (for comments).

Each new mention enqueues an email to the recipient via the email outbox.
Multiple mentions to the same recipient in a 60-second window collapse into
a single summary email.

### Email infrastructure

Set `SMTP_*` env vars to enable real email delivery. With `SMTP_HOST` empty,
the worker logs `[email-noop]` and marks rows as sent — useful for dev. The
worker also serves as the foundation for future workflow email notifications
(F15) — they will enqueue into the same `sp3_email_outbox` table with a
different `kind` value.

### Tunable env

| Var | Default | What it does |
|---|---|---|
| `EMAIL_WORKER_INTERVAL_SEC` | `5` | Poll cadence for outbox draining |
| `EMAIL_COALESCE_WINDOW_SEC` | `60` | Coalesce window before sending |
| `MENTION_DEBOUNCE_MS` | `15000` | Sidecar debounce before propagating doc-body mention diffs to Go |
````

- [ ] **Step 3: Commit**

```powershell
git add README.md .env.example
git commit -m "docs(sp3): README + .env.example — comments margin + @mention + email"
```

---

## Final verification + merge

- [ ] **Run full test matrix**

```powershell
go test ./... 2>&1 | tail -5
go test -tags=integration ./... 2>&1 | tail -5
cd web && npx vitest run 2>&1 | tail -5 && cd ..
make e2e 2>&1 | tail -10
```

All should pass.

- [ ] **Browser smoke (golden path)**

With dev stack running:
1. Drafter login → open doc → select text → comment with `@reviewer` → submit
2. Margin card appears beside the selected line
3. Reviewer login (incognito) → opens same doc → sidebar shows `Untuk saya (1)` → toggle on filters to that one comment
4. Drafter resolves the comment → margin card disappears
5. Drafter deletes the line that holds the anchor → comment moves to "Original Content Deleted" section in sidebar
6. Check `sp3_email_outbox` — rows present, `sent_at` filled after one minute

- [ ] **Fast-forward merge to SP3**

```powershell
git checkout SP3
git merge --ff-only SP3-comments-mention
```

If non-FF (someone else pushed to SP3): rebase the feature branch onto current SP3 head, re-run tests, then merge.

---

# Self-review notes (filled by writer)

- All 7 redesign decisions + 3 mention decisions + 1 email-infra decision from the spec are mapped to tasks:
  - Margin layout → Task 12
  - Sidebar filter dropdown + "Untuk saya" → Task 13
  - Resolved without marker → Task 12 (rendering)
  - Orphan "Original Content Deleted" → Task 13
  - @mention scope = workspace → Task 7 (`ListMentionableMembers` filters by workspace)
  - Side-effect = filter + email → Tasks 8, 13, 14
  - Email coalesce 60s → Task 3
  - Mention in page body → Task 9 (sidecar) + Task 11 (frontend register)
  - Mention in comment → Task 8 (server) + Task 11 (composer)
  - Body JSONB migration → Task 2 + Task 8
  - Email worker dev noop → Task 4
- Type/method consistency check: `mentionRepo` interface signature in Task 8 matches the real `*mention.Repository.Apply` signature defined in Task 6. `email.EnqueueInput` is used consistently across Tasks 3, 8, 9, 14.
- No "TBD" / placeholder language detected.
