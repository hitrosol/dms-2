# SP3 F15 — Workflow Transition Email Notifications

**Date:** 2026-05-26
**Branch:** `SP3-workflow-email` (from `SP3`)
**Status:** Spec — pending implementation plan

## Background

F8/F9/F10 (state machine + visibility) sudah jalan: dokumen bergerak melalui draft → in_review → pending_approval → approved (+revise/archive cycles), dengan multi-reviewer / multi-approver semantik any-one-advances.

Saat ini, satu-satunya cara reviewer/approver tahu ada dokumen menunggu adalah membuka aplikasi dan melihat list. Drafter juga harus refresh manual untuk tahu hasil review/approval. Tidak ada push notification.

F15 menutup celah ini dengan email otomatis pada setiap transition yang relevan, memakai infrastruktur outbox + worker yang sudah dibangun untuk @mention emails (commit `a38b28c`).

## Goals

1. Tiap workflow transition memicu email ke pihak yang harus tindak lanjut.
2. Email coalesced via outbox; pengiriman bounded oleh existing worker (interval, retry cap, dev noop).
3. Tidak menambah service baru — reuse SMTP sender + outbox table + worker goroutine.
4. Tidak block transition: notification failure tidak menggagalkan transition commit.

## Non-goals

- Due-date reminder (drafter set deadline atau auto reminder setelah N hari) — defer.
- Notif user biasa saat dokumen di-publish — biasa tahu via list/sidebar, bukan email. Defer.
- User preference UI (mute per-doc, daily digest, opt-out global) — defer.
- Email untuk `approved → draft` (revise siklus baru) dan `approved → archived` — defer, low value.
- HTML email body — plain text only di v1.

## Feature decisions

| Decision | Outcome |
|---|---|
| Event set | 5 transition: draft→in_review, in_review→pending_approval, pending_approval→approved, in_review→draft, pending_approval→in_review |
| Recipients per event | drafter (asal dokumen) + role-based set, lihat tabel di Section "Events & Recipients" |
| Actor selalu di-exclude dari recipients | Yes — actor tahu hasil-nya dari UI saat klik tombol transition |
| Coalesce | **No** coalesce_key — tiap transition discrete event, kirim langsung (subject to worker holdoff window) |
| Trigger timing | Best-effort goroutine setelah `tx.Commit` di `TransitionDoc` — tidak block response |
| Failure handling | Notifier panic / hang isolated via `defer recover()`; outbox enqueue error logged tapi tidak propagate |
| Email format | Plain text via `text/template` — subject + body |
| Template lookup | Hard-coded map `(from, to) → template` di Go (5 entries) |
| Schema change | Tidak ada — reuse `sp3_email_outbox` dengan `kind = 'workflow'` |
| App base URL untuk link di email | Env var `APP_BASE_URL` (default `http://localhost:5173`) |

## Events & Recipients

| From | To | Trigger label | Recipients |
|---|---|---|---|
| `draft` | `in_review` | Kirim ke Review | semua user dengan role `reviewer` di workspace |
| `in_review` | `pending_approval` | Setujui Review | semua user dengan role `approver` di workspace |
| `pending_approval` | `approved` | Setujui Final | drafter (original `created_by`) + semua `reviewer` + semua `approver` |
| `in_review` | `draft` | Kembalikan ke Draft | drafter (original `created_by`) |
| `pending_approval` | `in_review` | Kembalikan ke Review | semua user dengan role `reviewer` |

Recipient resolution:
- "user dengan role X" = UNION of direct user grants (`principal_type='user'`) + team member expansion (`principal_type='team' → sp3_team_member.user_id`)
- Hasil di-distinct.
- Actor (`callerUserID` dari `TransitionDoc`) di-filter out.
- `drafter` di-resolve dari `sp3_document.created_by`.

## Architecture — backend

### New package `internal/modules/sp3/workflow_notify/`

```
workflow_notify/
  templates.go         -- TransitionTemplate type, all 5 templates as constants
  templates_test.go    -- unit: render each template with fixture, assert substrings
  notifier.go          -- Notifier + OnTransition method
  notifier_int_test.go -- integration: recipient resolution + outbox row assertions
```

#### `templates.go`

```go
package workflow_notify

import (
	"bytes"
	"fmt"
	"text/template"
)

type TransitionTemplate struct {
	Subject string // text/template
	Body    string // text/template
}

type TemplateData struct {
	DocTitle    string
	DocID       int64
	WorkspaceID int64
	Actor       string  // username
	Note        string  // may be empty
	AppBaseURL  string  // e.g. https://dms.company.com
}

var templates = map[string]TransitionTemplate{
	"draft->in_review": {
		Subject: `[SP3] Review needed: {{.DocTitle}}`,
		Body:    `Halo,

{{.Actor}} mengirim dokumen "{{.DocTitle}}" untuk direview.

Status: Draft → In Review
{{if .Note}}Catatan: {{.Note}}{{end}}

Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},
	"in_review->pending_approval": { /* ... */ },
	"pending_approval->approved":  { /* ... */ },
	"in_review->draft":            { /* ... */ },
	"pending_approval->in_review": { /* ... */ },
}

// Render returns (subject, body) for the given transition, applying data.
// Returns ("", "", false) if no template defined for (from, to).
func Render(from, to string, data TemplateData) (string, string, bool) {
	key := from + "->" + to
	tpl, ok := templates[key]
	if !ok { return "", "", false }
	sub, err := renderText(tpl.Subject, data)
	if err != nil { return "", "", false }
	body, err := renderText(tpl.Body, data)
	if err != nil { return "", "", false }
	return sub, body, true
}

func renderText(s string, data TemplateData) (string, error) {
	t, err := template.New("").Parse(s)
	if err != nil { return "", fmt.Errorf("parse template: %w", err) }
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil { return "", fmt.Errorf("exec: %w", err) }
	return buf.String(), nil
}
```

All 5 templates follow the same shape (Subject + Body). Note (kalau ada) di-include dengan truncation 500 chars di template data sanitization.

#### `notifier.go`

```go
package workflow_notify

import (
	"context"
	"encoding/json"
	"log/slog"

	"dms-2/internal/modules/sp3/email"
)

type roleMembersResolver interface {
	ResolveRoleMembers(ctx context.Context, workspaceID int64, role string) ([]int64, error)
}

type emailEnqueuer interface {
	Enqueue(ctx context.Context, in email.EnqueueInput, docTitle string) error
}

// userInfo provides username + email lookup for a user. The same DBResolver
// from F7 mention work satisfies the Email half; add a small ResolveUsername
// method (one SELECT username FROM core_user) to satisfy the second.
type userInfo interface {
	ResolveEmail(ctx context.Context, userID int64) (string, error)
	ResolveUsername(ctx context.Context, userID int64) (string, error)
}

type DocLike interface {
	ID() int64
	WorkspaceID() int64
	Title() string
	CreatedBy() int64
}

type Notifier struct {
	roles      roleMembersResolver
	emails     emailEnqueuer
	users      userInfo
	appBaseURL string
}

func NewNotifier(roles roleMembersResolver, emails emailEnqueuer, users userInfo, appBaseURL string) *Notifier {
	return &Notifier{roles: roles, emails: emails, users: users, appBaseURL: appBaseURL}
}

// OnTransition is invoked after a successful transition commit. Best-effort:
// errors logged, never returned. Safe to call from a goroutine.
func (n *Notifier) OnTransition(ctx context.Context, doc DocLike, from, to string, actorUserID int64, note string) {
	actorUsername, _ := n.users.ResolveUsername(ctx, actorUserID)
	if actorUsername == "" { actorUsername = fmt.Sprintf("user#%d", actorUserID) }
	defer func() {
		if r := recover(); r != nil {
			slog.Error("workflow_notify: panic", "doc_id", doc.ID(), "panic", r)
		}
	}()

	recipients, err := n.resolveRecipients(ctx, doc, from, to)
	if err != nil {
		slog.Warn("workflow_notify: resolve recipients", "doc_id", doc.ID(), "err", err)
		return
	}
	// Filter actor
	out := recipients[:0:0]
	for _, uid := range recipients {
		if uid != actorUserID { out = append(out, uid) }
	}
	if len(out) == 0 { return }

	// Truncate note to 500 chars.
	if len(note) > 500 { note = note[:500] + "…" }

	subject, body, ok := Render(from, to, TemplateData{
		DocTitle:    doc.Title(),
		DocID:       doc.ID(),
		WorkspaceID: doc.WorkspaceID(),
		Actor:       actorUsername,
		Note:        note,
		AppBaseURL:  n.appBaseURL,
	})
	if !ok {
		// No template for this transition — silent skip (e.g., approved→draft).
		return
	}

	payload, _ := json.Marshal(map[string]any{
		"doc_id":         doc.ID(),
		"doc_title":      doc.Title(),
		"workspace_id":   doc.WorkspaceID(),
		"from_status":    from,
		"to_status":      to,
		"actor_user_id":  actorUserID,
	})

	for _, uid := range out {
		_ = n.emails.Enqueue(ctx, email.EnqueueInput{
			ToUserID: uid,
			Subject:  subject,
			BodyText: body,
			Payload:  payload,
			Kind:     email.KindWorkflow,
			// CoalesceKey: nil — discrete events, send as-is.
		}, doc.Title())
	}
}

func (n *Notifier) resolveRecipients(ctx context.Context, doc DocLike, from, to string) ([]int64, error) {
	set := make(map[int64]struct{})
	add := func(uids []int64) {
		for _, u := range uids { set[u] = struct{}{} }
	}
	addRole := func(role string) error {
		uids, err := n.roles.ResolveRoleMembers(ctx, doc.WorkspaceID(), role)
		if err != nil { return err }
		add(uids)
		return nil
	}

	switch from + "->" + to {
	case "draft->in_review":
		if err := addRole("reviewer"); err != nil { return nil, err }
	case "in_review->pending_approval":
		if err := addRole("approver"); err != nil { return nil, err }
	case "pending_approval->approved":
		set[doc.CreatedBy()] = struct{}{}
		if err := addRole("reviewer"); err != nil { return nil, err }
		if err := addRole("approver"); err != nil { return nil, err }
	case "in_review->draft":
		set[doc.CreatedBy()] = struct{}{}
	case "pending_approval->in_review":
		if err := addRole("reviewer"); err != nil { return nil, err }
	default:
		return nil, nil // no recipients for unmapped transitions
	}

	out := make([]int64, 0, len(set))
	for u := range set { out = append(out, u) }
	return out, nil
}
```

### `email.KindWorkflow` constant

Tambah di `internal/modules/sp3/email/model.go`:

```go
const (
	KindMention  Kind = "mention"
	KindWorkflow Kind = "workflow"
)
```

### Workspace `ResolveRoleMembers`

Tambah di `internal/modules/sp3/workspace/service.go` + supporting repo method:

```go
// ResolveRoleMembers returns distinct user_ids that have `role` in workspace,
// expanding teams to their members.
func (s *Service) ResolveRoleMembers(ctx context.Context, workspaceID int64, role string) ([]int64, error) {
	return s.repo.ListRoleMembers(ctx, workspaceID, role)
}
```

Repo SQL:
```sql
SELECT principal_id AS user_id
  FROM sp3_workspace_role_assignment
 WHERE workspace_id = $1 AND role = $2 AND principal_type = 'user'
UNION
SELECT tm.user_id
  FROM sp3_workspace_role_assignment ra
  JOIN sp3_team_member tm ON tm.team_id = ra.principal_id
 WHERE ra.workspace_id = $1 AND ra.role = $2 AND ra.principal_type = 'team'
```

### Hook in `document.Service.TransitionDoc`

Tambah field `notifier` ke `document.Service`:

```go
type workflowNotifier interface {
	OnTransition(ctx context.Context, doc workflow_notify.DocLike, from, to string, actorUserID int64, note string)
}

type Service struct {
	// ... existing fields ...
	notifier workflowNotifier  // may be nil — gated by nil-check
}
```

`NewService` ditambah parameter `notifier`. Nil = no-op (useful untuk test isolation).

Di akhir `TransitionDoc`, setelah `tx.Commit(ctx)`:

```go
if s.notifier != nil {
	// Best-effort, async. Don't block the response. Wrap in fresh context
	// because the request context will be cancelled on response write.
	go s.notifier.OnTransition(
		context.Background(),
		documentAsDocLike{doc: doc},  // small adapter so notifier package doesn't import document directly
		doc.Status,  // from = original status before update
		to,
		callerUserID,
		note,
	)
}
```

Adapter `documentAsDocLike` di `document/service.go` (one-line wrapper supaya `document → workflow_notify` import works tanpa cycle dengan `workflow_notify → document` interface).

Notifier resolves actor username sendiri via injected `userInfo` resolver — tidak perlu thread username melalui banyak layer.

### Module wiring

Di `internal/modules/sp3/module.go`, di `Boot()` setelah `m.emailRepo` + `m.mentionRepo` siap (yang existing dari T14 commit):

```go
appBaseURL := envDef("APP_BASE_URL", "http://localhost:5173")
m.workflowNotifier = workflow_notify.NewNotifier(
	m.wsSvc,                              // ResolveRoleMembers
	m.emailRepo,                          // Enqueue
	email.NewDBResolver(deps.DB),         // userInfo (ResolveEmail + ResolveUsername)
	appBaseURL,
)
// ... existing wiring ...
m.docSvc = document.NewService(m.docRepo, m.wsSvc, docCodec, m.workflowNotifier)
```

### New env vars

| Env | Default | Keterangan |
|---|---|---|
| `APP_BASE_URL` | `http://localhost:5173` | Base URL untuk link "Buka:" di email body. Production: set ke domain publik. |

(SMTP env sudah ada dari F7 mention merge — reuse.)

## Edge cases

| Kasus | Perilaku |
|---|---|
| Actor merangkap role (drafter juga reviewer) | Difilter out dari recipients via `actorUserID != uid` check. |
| Recipient tanpa email di partner | `ResolveEmail` returns error → outbox `last_error` filled, retry sampai cap 5 lalu stop. Worker log warn. |
| Recipient sama di multiple roles (reviewer + approver) | `set map[int64]struct{}` distinct-by-construction. 1 email per user. |
| Transition commit gagal | `OnTransition` dipanggil setelah `tx.Commit` → tidak fire. |
| Notifier panic | `defer recover()` di OnTransition. Log error. Tidak crash server. |
| Workspace tanpa reviewer untuk `draft→in_review` | Resolver returns empty → `len(out) == 0` → return. Log info (not warn — valid state for new workspace). |
| Note > 500 char | Truncate dengan ellipsis sebelum template render. |
| SMTP belum dikonfigurasi | Worker existing behavior: log `[email noop]`, mark sent. Dev mode tidak kirim aktual. |
| `approved → archived` atau `approved → draft` (revise) | Tidak ada template entry → `Render` returns `ok=false` → notifier skip silently. |
| Same recipient mention + workflow events near-simultaneous | Different `Kind`, no shared CoalesceKey → 2 separate emails. By design. |

## Testing strategy

### Unit (Go)

- `templates_test.go`:
  - Render setiap 5 transition dengan fixture `TemplateData` — assert subject substring (mis. doc title), body contains link + actor + note
  - Render dengan empty Note — body tidak punya garis "Catatan:"
  - Render dengan transition tidak terpetakan — return `ok=false`
- `notifier_test.go`:
  - Mock `roleMembersResolver` + `emailEnqueuer` — assert distinct recipients across reviewer+approver+drafter
  - Actor exclusion: actor di list reviewer → tidak masuk recipients
  - Note > 500 char → truncated

### Integration (Go, `+build integration`)

- Seed: workspace dengan 1 drafter + 1 reviewer (via user grant) + 1 approver (via team membership) → trigger `OnTransition(draft→in_review)` → outbox table punya 1 row (reviewer) dengan `kind='workflow'`, `coalesce_key IS NULL`
- Trigger `OnTransition(pending_approval→approved)` → outbox punya 3 row (drafter + reviewer + approver)
- Trigger transition yang actor-nya juga reviewer → reviewer tidak masuk recipients
- `ResolveRoleMembers` returns distinct list saat user di-grant via user + team sekaligus

### E2E (Playwright)

- `sp3-workflow-email.spec.ts`:
  - Drafter login → submit doc ke review
  - Tunggu 1s (let async goroutine + outbox enqueue settle)
  - Reviewer login (incognito) → GET /api/v1/sp3/_test/outbox (debug-only endpoint, gated by env) atau check via DB helper
  - Assert ada row outbox `to_user_id == reviewerID`, `kind == 'workflow'`, subject contains doc title

(E2E perlu helper untuk inspect outbox; akan dijelaskan di plan.)

## Rollout — urutan commit di branch `SP3-workflow-email`

1. `workspace.ResolveRoleMembers` + `repository.ListRoleMembers` + unit test
2. `email.KindWorkflow` constant (small edit)
3. `workflow_notify/templates.go` + `templates_test.go` (5 templates + unit tests)
4. `workflow_notify/notifier.go` + `notifier_test.go` (mocks)
5. `workflow_notify/notifier_int_test.go` (integration: real workspace + role + outbox)
6. `document.Service` wiring — add `notifier` field, call `OnTransition` async after commit
7. `module.go` wiring — instantiate notifier, inject ke docSvc
8. E2E spec
9. README touch — F15 section (dengan env vars + template descriptions)
10. `.env.example` touch — `APP_BASE_URL`

Selesai → ff merge ke `SP3`. Total estimasi: ~10 commits, kecil-sedang.

## Open questions

Tidak ada saat penulisan. Catatan untuk reviewer:
- Konfirmasi sekali lagi: notifier dipanggil **async** (goroutine, background context). Trade-off: transition response cepat (tidak nunggu enqueue), tapi kalau server crash dalam jendela ms antara commit ↔ enqueue, email hilang. Untuk v1 acceptable karena worker retry covers infrastructure failures dari outbox onwards; pre-outbox window sangat kecil. Sync alternative: tambah ~50ms latency ke transition response, no event loss.
- `APP_BASE_URL` default ke `localhost:5173` (vite dev) — production wajib set lewat env.
