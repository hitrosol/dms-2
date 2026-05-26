# SP3 F15 Workflow Transition Email — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add automatic email notifications on SP3 workflow state transitions (submit, approve-up, publish, reject) reusing the existing email outbox + worker infrastructure.

**Architecture:** New `workflow_notify` package owns templates + recipient resolution + outbox enqueue. Notifier is invoked best-effort from `document.Service.TransitionDoc` after a successful commit, in a background goroutine. No new tables — reuses `sp3_email_outbox` with `kind='workflow'`.

**Tech Stack:** Go 1.22 + pgx (backend), `text/template` for rendering, Playwright (E2E).

**Working branch:** `SP3-workflow-email` (already created off `SP3` at commit `a38b28c`). Spec already committed at `9f7075b`.

**Spec reference:** `docs/superpowers/specs/2026-05-26-sp3-f15-workflow-email-design.md`.

---

## Task 1: Workspace `ResolveRoleMembers` repo + service

**Files:**
- Modify: `internal/modules/sp3/workspace/repository.go`
- Modify: `internal/modules/sp3/workspace/service.go`
- Create: `internal/modules/sp3/workspace/role_members_int_test.go` (build tag `integration`)

- [ ] **Step 1: Write the failing integration test**

Create `internal/modules/sp3/workspace/role_members_int_test.go`:

```go
//go:build integration

package workspace_test

import (
	"context"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

// Seeds:
//   workspace W
//   user1 → role 'reviewer' (direct grant)
//   team T1 with members user2, user3 → role 'reviewer' (team grant)
//   user1 ALSO in team T1 (duplicate path)
// Expect: ListRoleMembers(W, 'reviewer') = distinct [user1, user2, user3]
func TestRepo_ListRoleMembers_DirectAndTeamUnion(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid1, pid2, pid3, u1, u2, u3, wsID, teamID int64
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','U1') RETURNING id`).Scan(&pid1))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','U2') RETURNING id`).Scan(&pid2))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','U3') RETURNING id`).Scan(&pid3))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'u1','x',false) RETURNING id`, pid1).Scan(&u1))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'u2','x',false) RETURNING id`, pid2).Scan(&u2))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'u3','x',false) RETURNING id`, pid3).Scan(&u3))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1,$2),($1,$3),($1,$4)`,
		wsID, u1, u2, u3)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_team (workspace_id, name) VALUES ($1,'T1') RETURNING id`, wsID).Scan(&teamID))
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_team_member (team_id, user_id) VALUES ($1,$2),($1,$3),($1,$4)`,
		teamID, u1, u2, u3)
	require.NoError(t, err)

	// Direct grant: user1 → reviewer
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id) VALUES ($1,'reviewer','user',$2)`,
		wsID, u1)
	require.NoError(t, err)
	// Team grant: T1 → reviewer
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id) VALUES ($1,'reviewer','team',$2)`,
		wsID, teamID)
	require.NoError(t, err)

	repo := workspace.NewRepository(pool)
	got, err := repo.ListRoleMembers(ctx, wsID, "reviewer")
	require.NoError(t, err)
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	want := []int64{u1, u2, u3}
	sort.Slice(want, func(i, j int) bool { return want[i] < want[j] })
	require.Equal(t, want, got)
}

func TestRepo_ListRoleMembers_NoMembers(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('empty','empty') RETURNING id`).Scan(&wsID))

	repo := workspace.NewRepository(pool)
	got, err := repo.ListRoleMembers(ctx, wsID, "reviewer")
	require.NoError(t, err)
	require.Empty(t, got)
}
```

- [ ] **Step 2: Run failing test**

```powershell
go test -tags=integration ./internal/modules/sp3/workspace -run ListRoleMembers -v
```

Expected: FAIL with `undefined: repo.ListRoleMembers`.

- [ ] **Step 3: Implement repository method**

Add to `internal/modules/sp3/workspace/repository.go` (anywhere appropriate, near `IsMember`):

```go
// ListRoleMembers returns distinct user_ids that have `role` in the workspace,
// expanding `principal_type='team'` grants to their members. Used by the
// F15 workflow notifier and other recipient-fanout flows.
func (r *Repository) ListRoleMembers(ctx context.Context, workspaceID int64, role string) ([]int64, error) {
	rows, err := r.db.Query(ctx, `
		SELECT principal_id AS user_id
		  FROM sp3_workspace_role_assignment
		 WHERE workspace_id = $1 AND role = $2 AND principal_type = 'user'
		UNION
		SELECT tm.user_id
		  FROM sp3_workspace_role_assignment ra
		  JOIN sp3_team_member tm ON tm.team_id = ra.principal_id
		 WHERE ra.workspace_id = $1 AND ra.role = $2 AND ra.principal_type = 'team'`,
		workspaceID, role)
	if err != nil {
		return nil, fmt.Errorf("list role members: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var u int64
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
```

- [ ] **Step 4: Add service method**

Add to `internal/modules/sp3/workspace/service.go`:

```go
// ResolveRoleMembers returns distinct user_ids holding `role` in workspace.
// Thin wrapper over Repository.ListRoleMembers — caller is trusted (internal
// recipient resolution), no auth gate.
func (s *Service) ResolveRoleMembers(ctx context.Context, workspaceID int64, role string) ([]int64, error) {
	return s.repo.ListRoleMembers(ctx, workspaceID, role)
}
```

- [ ] **Step 5: Run tests to verify pass**

```powershell
go test -tags=integration ./internal/modules/sp3/workspace -run ListRoleMembers -v
go vet ./...
```

Expected: 2/2 tests PASS.

- [ ] **Step 6: Commit**

```powershell
git add internal/modules/sp3/workspace/repository.go internal/modules/sp3/workspace/service.go internal/modules/sp3/workspace/role_members_int_test.go
git commit -m "feat(sp3/workspace): ListRoleMembers — expand user+team grants for role"
```

---

## Task 2: `email.KindWorkflow` + `DBResolver.ResolveUsername`

**Files:**
- Modify: `internal/modules/sp3/email/model.go`
- Modify: `internal/modules/sp3/email/resolver.go`

- [ ] **Step 1: Add KindWorkflow constant**

In `internal/modules/sp3/email/model.go`, find the `Kind` constants block and add:

```go
const (
	KindMention  Kind = "mention"
	KindWorkflow Kind = "workflow"
)
```

- [ ] **Step 2: Add ResolveUsername to DBResolver**

In `internal/modules/sp3/email/resolver.go`, add a method below `ResolveEmail`:

```go
// ResolveUsername returns the user's username from core_user. Used by the
// workflow notifier to render "actor" name in transition email templates.
func (r *DBResolver) ResolveUsername(ctx context.Context, userID int64) (string, error) {
	var name string
	err := r.db.QueryRow(ctx, `SELECT username FROM core_user WHERE id = $1`, userID).Scan(&name)
	if err != nil {
		return "", err
	}
	return name, nil
}
```

- [ ] **Step 3: Verify compile**

```powershell
go build ./internal/modules/sp3/email/...
go vet ./internal/modules/sp3/email/...
```

Expected: success.

- [ ] **Step 4: Commit**

```powershell
git add internal/modules/sp3/email/model.go internal/modules/sp3/email/resolver.go
git commit -m "feat(sp3/email): KindWorkflow constant + DBResolver.ResolveUsername"
```

---

## Task 3: `workflow_notify` templates package

**Files:**
- Create: `internal/modules/sp3/workflow_notify/templates.go`
- Create: `internal/modules/sp3/workflow_notify/templates_test.go`

- [ ] **Step 1: Write the failing tests**

Create `internal/modules/sp3/workflow_notify/templates_test.go`:

```go
package workflow_notify

import (
	"strings"
	"testing"
)

func sampleData() TemplateData {
	return TemplateData{
		DocTitle:    "Kebijakan Pengadaan",
		DocID:       42,
		WorkspaceID: 7,
		Actor:       "andi",
		Note:        "Tolong cek angka di bagian 3",
		AppBaseURL:  "https://dms.example.com",
	}
}

func TestRender_DraftToInReview(t *testing.T) {
	sub, body, ok := Render("draft", "in_review", sampleData())
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !strings.Contains(sub, "Kebijakan Pengadaan") {
		t.Errorf("subject missing doc title: %q", sub)
	}
	for _, want := range []string{"andi", "Kebijakan Pengadaan", "Tolong cek angka", "https://dms.example.com/sp3/workspaces/7/doc/42"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q\nbody=%s", want, body)
		}
	}
}

func TestRender_PendingApprovalToApproved(t *testing.T) {
	sub, body, ok := Render("pending_approval", "approved", sampleData())
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !strings.Contains(sub, "Kebijakan Pengadaan") {
		t.Errorf("subject missing doc title: %q", sub)
	}
	if !strings.Contains(body, "disetujui") {
		t.Errorf("body should mention approval: %s", body)
	}
}

func TestRender_RejectVariants(t *testing.T) {
	_, body, ok := Render("in_review", "draft", sampleData())
	if !ok {
		t.Fatalf("in_review->draft template missing")
	}
	if !strings.Contains(body, "dikembalikan") && !strings.Contains(body, "Kembalikan") {
		t.Errorf("reject body should mention return-to: %s", body)
	}

	_, _, ok = Render("pending_approval", "in_review", sampleData())
	if !ok {
		t.Fatalf("pending_approval->in_review template missing")
	}
}

func TestRender_InReviewToPendingApproval(t *testing.T) {
	_, body, ok := Render("in_review", "pending_approval", sampleData())
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !strings.Contains(body, "approval") && !strings.Contains(body, "Approval") {
		t.Errorf("body should mention approval step: %s", body)
	}
}

func TestRender_EmptyNote(t *testing.T) {
	data := sampleData()
	data.Note = ""
	_, body, ok := Render("draft", "in_review", data)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if strings.Contains(body, "Catatan:") {
		t.Errorf("empty note should NOT produce Catatan: line, body=%s", body)
	}
}

func TestRender_UnknownTransition(t *testing.T) {
	_, _, ok := Render("draft", "archived", sampleData())
	if ok {
		t.Fatalf("expected ok=false for unmapped transition")
	}
}
```

- [ ] **Step 2: Run failing test**

```powershell
go test ./internal/modules/sp3/workflow_notify -v
```

Expected: FAIL (package doesn't exist yet).

- [ ] **Step 3: Implement templates.go**

Create `internal/modules/sp3/workflow_notify/templates.go`:

```go
// Package workflow_notify dispatches email notifications on SP3 workflow
// transitions. Templates + recipient resolution + outbox enqueue live here;
// the actual SMTP transport is provided by sp3/email (reused via interface).
package workflow_notify

import (
	"bytes"
	"fmt"
	"text/template"
)

// TransitionTemplate holds the un-rendered subject + body for one transition.
// Both are text/template strings — variables come from TemplateData.
type TransitionTemplate struct {
	Subject string
	Body    string
}

// TemplateData is the substitution dataset passed to text/template.Execute.
// Note may be empty; templates branch on {{if .Note}}.
type TemplateData struct {
	DocTitle    string
	DocID       int64
	WorkspaceID int64
	Actor       string // username of the user who triggered the transition
	Note        string // transition note, may be ""
	AppBaseURL  string // e.g. https://dms.example.com (no trailing slash)
}

// transitions are keyed "from->to". Adding a new pair here is the only step
// needed to enable email for a new transition (plus updating the recipient
// resolver in notifier.go).
var transitions = map[string]TransitionTemplate{
	"draft->in_review": {
		Subject: `[SP3] Review needed: {{.DocTitle}}`,
		Body: `Halo,

{{.Actor}} mengirim dokumen "{{.DocTitle}}" untuk direview.

Status: Draft → In Review
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},

	"in_review->pending_approval": {
		Subject: `[SP3] Approval needed: {{.DocTitle}}`,
		Body: `Halo,

{{.Actor}} menyelesaikan review dokumen "{{.DocTitle}}" — sekarang menunggu approval final.

Status: In Review → Pending Approval
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},

	"pending_approval->approved": {
		Subject: `[SP3] Disetujui: {{.DocTitle}}`,
		Body: `Halo,

Dokumen "{{.DocTitle}}" telah disetujui oleh {{.Actor}} dan sekarang resmi terbit.

Status: Pending Approval → Approved
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},

	"in_review->draft": {
		Subject: `[SP3] Dikembalikan ke draft: {{.DocTitle}}`,
		Body: `Halo,

{{.Actor}} mengembalikan dokumen "{{.DocTitle}}" ke status Draft — silakan perbaiki dan kirim ulang ke review.

Status: In Review → Draft
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},

	"pending_approval->in_review": {
		Subject: `[SP3] Dikembalikan ke review: {{.DocTitle}}`,
		Body: `Halo,

{{.Actor}} mengembalikan dokumen "{{.DocTitle}}" dari Pending Approval ke In Review — review ulang diperlukan.

Status: Pending Approval → In Review
{{if .Note}}Catatan: {{.Note}}
{{end}}
Buka: {{.AppBaseURL}}/sp3/workspaces/{{.WorkspaceID}}/doc/{{.DocID}}

— DMS-2 SP3
`,
	},
}

// Render produces (subject, body, ok) for the given (from, to) transition,
// substituting fields from data. Returns ok=false when no template exists
// for that pair — caller treats that as "no email needed" (silent skip).
func Render(from, to string, data TemplateData) (string, string, bool) {
	tpl, ok := transitions[from+"->"+to]
	if !ok {
		return "", "", false
	}
	sub, err := renderText(tpl.Subject, data)
	if err != nil {
		return "", "", false
	}
	body, err := renderText(tpl.Body, data)
	if err != nil {
		return "", "", false
	}
	return sub, body, true
}

func renderText(s string, data TemplateData) (string, error) {
	t, err := template.New("").Parse(s)
	if err != nil {
		return "", fmt.Errorf("parse template: %w", err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute template: %w", err)
	}
	return buf.String(), nil
}
```

- [ ] **Step 4: Run tests to verify pass**

```powershell
go test ./internal/modules/sp3/workflow_notify -v
go vet ./...
```

Expected: 6/6 tests PASS.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/workflow_notify/templates.go internal/modules/sp3/workflow_notify/templates_test.go
git commit -m "feat(sp3/workflow_notify): 5 transition email templates + Render"
```

---

## Task 4: `workflow_notify.Notifier` with mocks (unit)

**Files:**
- Create: `internal/modules/sp3/workflow_notify/notifier.go`
- Create: `internal/modules/sp3/workflow_notify/notifier_test.go`

- [ ] **Step 1: Write the failing unit test**

Create `internal/modules/sp3/workflow_notify/notifier_test.go`:

```go
package workflow_notify

import (
	"context"
	"sort"
	"sync"
	"testing"

	"dms-2/internal/modules/sp3/email"
)

type fakeRoles struct {
	byRole map[string][]int64
}

func (f *fakeRoles) ResolveRoleMembers(_ context.Context, _ int64, role string) ([]int64, error) {
	return f.byRole[role], nil
}

type fakeUsers struct{ usernames map[int64]string }

func (f *fakeUsers) ResolveEmail(_ context.Context, uid int64) (string, error) {
	return f.usernames[uid] + "@x", nil
}
func (f *fakeUsers) ResolveUsername(_ context.Context, uid int64) (string, error) {
	return f.usernames[uid], nil
}

type recEnq struct {
	mu    sync.Mutex
	calls []email.EnqueueInput
}

func (r *recEnq) Enqueue(_ context.Context, in email.EnqueueInput, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, in)
	return nil
}

type fakeDoc struct{ id, ws, by int64; title string }

func (d fakeDoc) ID() int64          { return d.id }
func (d fakeDoc) WorkspaceID() int64 { return d.ws }
func (d fakeDoc) Title() string      { return d.title }
func (d fakeDoc) CreatedBy() int64   { return d.by }

func TestOnTransition_DraftToInReview_NotifiesReviewers(t *testing.T) {
	roles := &fakeRoles{byRole: map[string][]int64{"reviewer": {2, 3}}}
	users := &fakeUsers{usernames: map[int64]string{1: "actor", 2: "rev1", 3: "rev2"}}
	enq := &recEnq{}
	n := NewNotifier(roles, enq, users, "https://x.test")

	doc := fakeDoc{id: 10, ws: 5, by: 1, title: "Kebijakan"}
	n.OnTransition(context.Background(), doc, "draft", "in_review", 1 /*actor*/, "tolong cek")

	if len(enq.calls) != 2 {
		t.Fatalf("expected 2 enqueue calls, got %d", len(enq.calls))
	}
	got := []int64{enq.calls[0].ToUserID, enq.calls[1].ToUserID}
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	want := []int64{2, 3}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("recipients=%v want %v", got, want)
		}
	}
	if enq.calls[0].Kind != email.KindWorkflow {
		t.Errorf("kind=%v", enq.calls[0].Kind)
	}
	if enq.calls[0].CoalesceKey != nil {
		t.Errorf("coalesce_key must be nil for workflow events, got %v", *enq.calls[0].CoalesceKey)
	}
}

func TestOnTransition_ActorExcluded(t *testing.T) {
	// Actor is also a reviewer — should not email themselves.
	roles := &fakeRoles{byRole: map[string][]int64{"reviewer": {1, 2}}}
	users := &fakeUsers{usernames: map[int64]string{1: "actor", 2: "rev"}}
	enq := &recEnq{}
	n := NewNotifier(roles, enq, users, "https://x.test")

	doc := fakeDoc{id: 10, ws: 5, by: 99, title: "D"}
	n.OnTransition(context.Background(), doc, "draft", "in_review", 1 /*actor*/, "")

	if len(enq.calls) != 1 {
		t.Fatalf("expected 1 enqueue (actor excluded), got %d", len(enq.calls))
	}
	if enq.calls[0].ToUserID != 2 {
		t.Errorf("recipient=%d want 2", enq.calls[0].ToUserID)
	}
}

func TestOnTransition_ApprovedPublishHasDrafterPlusBothRoles(t *testing.T) {
	roles := &fakeRoles{byRole: map[string][]int64{
		"reviewer": {2, 3},
		"approver": {4},
	}}
	users := &fakeUsers{usernames: map[int64]string{1: "drafter", 2: "r1", 3: "r2", 4: "appr"}}
	enq := &recEnq{}
	n := NewNotifier(roles, enq, users, "https://x.test")

	doc := fakeDoc{id: 10, ws: 5, by: 1 /*drafter*/, title: "D"}
	// approver triggers final approval
	n.OnTransition(context.Background(), doc, "pending_approval", "approved", 4 /*actor=approver*/, "")

	// Expected recipients: drafter(1) + reviewers(2,3) — approver(4) is actor, excluded
	if len(enq.calls) != 3 {
		t.Fatalf("expected 3 enqueue, got %d", len(enq.calls))
	}
	got := []int64{}
	for _, c := range enq.calls {
		got = append(got, c.ToUserID)
	}
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	want := []int64{1, 2, 3}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("recipients=%v want %v", got, want)
		}
	}
}

func TestOnTransition_NoTemplateNoEnqueue(t *testing.T) {
	roles := &fakeRoles{byRole: map[string][]int64{"reviewer": {2}}}
	users := &fakeUsers{usernames: map[int64]string{1: "a"}}
	enq := &recEnq{}
	n := NewNotifier(roles, enq, users, "https://x.test")

	doc := fakeDoc{id: 10, ws: 5, by: 99, title: "D"}
	// Unmapped transition — silent skip
	n.OnTransition(context.Background(), doc, "approved", "archived", 1, "")

	if len(enq.calls) != 0 {
		t.Fatalf("expected 0 enqueue for unmapped transition, got %d", len(enq.calls))
	}
}

func TestOnTransition_LongNoteTruncated(t *testing.T) {
	roles := &fakeRoles{byRole: map[string][]int64{"reviewer": {2}}}
	users := &fakeUsers{usernames: map[int64]string{1: "a", 2: "rev"}}
	enq := &recEnq{}
	n := NewNotifier(roles, enq, users, "https://x.test")

	doc := fakeDoc{id: 10, ws: 5, by: 99, title: "D"}
	longNote := ""
	for i := 0; i < 600; i++ {
		longNote += "x"
	}
	n.OnTransition(context.Background(), doc, "draft", "in_review", 1, longNote)

	if len(enq.calls) != 1 {
		t.Fatalf("expected 1 enqueue, got %d", len(enq.calls))
	}
	if len(enq.calls[0].BodyText) > 2000 || !contains(enq.calls[0].BodyText, "…") {
		t.Errorf("body should be truncated with …, got len=%d", len(enq.calls[0].BodyText))
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
```

- [ ] **Step 2: Run failing test**

```powershell
go test ./internal/modules/sp3/workflow_notify -run OnTransition -v
```

Expected: FAIL (`undefined: NewNotifier`).

- [ ] **Step 3: Implement notifier.go**

Create `internal/modules/sp3/workflow_notify/notifier.go`:

```go
package workflow_notify

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"dms-2/internal/modules/sp3/email"
)

// roleMembersResolver expands a workspace role to its distinct user_ids,
// including team-member expansion. Satisfied by *workspace.Service.
type roleMembersResolver interface {
	ResolveRoleMembers(ctx context.Context, workspaceID int64, role string) ([]int64, error)
}

// emailEnqueuer enqueues one outbox row per recipient. Satisfied by
// *email.Repository.
type emailEnqueuer interface {
	Enqueue(ctx context.Context, in email.EnqueueInput, docTitle string) error
}

// userInfo provides email + username lookup. Satisfied by *email.DBResolver
// after the F15 ResolveUsername addition (Task 2).
type userInfo interface {
	ResolveEmail(ctx context.Context, userID int64) (string, error)
	ResolveUsername(ctx context.Context, userID int64) (string, error)
}

// DocLike is the minimal surface a document must expose to be notified about.
// document.Service wraps its *Document in a small adapter to satisfy this
// — keeps workflow_notify decoupled from the document package.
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

// OnTransition is invoked best-effort after a successful workflow transition
// commit. Errors are logged and never returned. Safe to call from a goroutine;
// panics inside are recovered.
func (n *Notifier) OnTransition(ctx context.Context, doc DocLike, from, to string, actorUserID int64, note string) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("workflow_notify: panic", "doc_id", doc.ID(), "panic", r)
		}
	}()

	// Resolve actor username — fallback to user#N if lookup fails.
	actorUsername, _ := n.users.ResolveUsername(ctx, actorUserID)
	if actorUsername == "" {
		actorUsername = fmt.Sprintf("user#%d", actorUserID)
	}

	recipients, err := n.resolveRecipients(ctx, doc, from, to)
	if err != nil {
		slog.Warn("workflow_notify: resolve recipients", "doc_id", doc.ID(), "err", err)
		return
	}
	// Filter actor
	out := recipients[:0:0]
	for _, uid := range recipients {
		if uid != actorUserID {
			out = append(out, uid)
		}
	}
	if len(out) == 0 {
		return
	}

	// Truncate note to 500 runes.
	if len(note) > 500 {
		note = note[:500] + "…"
	}

	subject, body, ok := Render(from, to, TemplateData{
		DocTitle:    doc.Title(),
		DocID:       doc.ID(),
		WorkspaceID: doc.WorkspaceID(),
		Actor:       actorUsername,
		Note:        note,
		AppBaseURL:  n.appBaseURL,
	})
	if !ok {
		// No template for this transition — silent skip (acceptable per spec).
		return
	}

	payload, _ := json.Marshal(map[string]any{
		"doc_id":        doc.ID(),
		"doc_title":     doc.Title(),
		"workspace_id":  doc.WorkspaceID(),
		"from_status":   from,
		"to_status":     to,
		"actor_user_id": actorUserID,
	})

	for _, uid := range out {
		if err := n.emails.Enqueue(ctx, email.EnqueueInput{
			ToUserID: uid,
			Subject:  subject,
			BodyText: body,
			Payload:  payload,
			Kind:     email.KindWorkflow,
			// CoalesceKey: nil — discrete events, send as-is.
		}, doc.Title()); err != nil {
			slog.Warn("workflow_notify: enqueue", "doc_id", doc.ID(), "to_user_id", uid, "err", err)
		}
	}
}

func (n *Notifier) resolveRecipients(ctx context.Context, doc DocLike, from, to string) ([]int64, error) {
	set := make(map[int64]struct{})
	add := func(uids []int64) {
		for _, u := range uids {
			set[u] = struct{}{}
		}
	}
	addRole := func(role string) error {
		uids, err := n.roles.ResolveRoleMembers(ctx, doc.WorkspaceID(), role)
		if err != nil {
			return err
		}
		add(uids)
		return nil
	}

	switch from + "->" + to {
	case "draft->in_review":
		if err := addRole("reviewer"); err != nil {
			return nil, err
		}
	case "in_review->pending_approval":
		if err := addRole("approver"); err != nil {
			return nil, err
		}
	case "pending_approval->approved":
		if doc.CreatedBy() != 0 {
			set[doc.CreatedBy()] = struct{}{}
		}
		if err := addRole("reviewer"); err != nil {
			return nil, err
		}
		if err := addRole("approver"); err != nil {
			return nil, err
		}
	case "in_review->draft":
		if doc.CreatedBy() != 0 {
			set[doc.CreatedBy()] = struct{}{}
		}
	case "pending_approval->in_review":
		if err := addRole("reviewer"); err != nil {
			return nil, err
		}
	default:
		return nil, nil
	}

	out := make([]int64, 0, len(set))
	for u := range set {
		out = append(out, u)
	}
	return out, nil
}
```

- [ ] **Step 4: Run tests to verify pass**

```powershell
go test ./internal/modules/sp3/workflow_notify -v
go vet ./...
```

Expected: 11 tests PASS (6 from templates + 5 from notifier).

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/workflow_notify/notifier.go internal/modules/sp3/workflow_notify/notifier_test.go
git commit -m "feat(sp3/workflow_notify): Notifier.OnTransition + recipient resolver"
```

---

## Task 5: Integration test — real DB through Notifier

**Files:**
- Create: `internal/modules/sp3/workflow_notify/notifier_int_test.go` (build tag `integration`)

- [ ] **Step 1: Write integration test**

Create `internal/modules/sp3/workflow_notify/notifier_int_test.go`:

```go
//go:build integration

package workflow_notify_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/workflow_notify"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

type intDoc struct{ id, ws, by int64; title string }

func (d intDoc) ID() int64          { return d.id }
func (d intDoc) WorkspaceID() int64 { return d.ws }
func (d intDoc) Title() string      { return d.title }
func (d intDoc) CreatedBy() int64   { return d.by }

func TestNotifier_EndToEnd_DraftToInReview(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Seed
	var pid1, pid2, drafter, reviewer, wsID, docID int64
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','d') RETURNING id`).Scan(&pid1))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO core_partner (kind, name) VALUES ('person','r') RETURNING id`).Scan(&pid2))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'drafter','x',false) RETURNING id`, pid1).Scan(&drafter))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password) VALUES ($1,'reviewer','x',false) RETURNING id`, pid2).Scan(&reviewer))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	_, err := pool.Exec(ctx, `INSERT INTO sp3_workspace_member (workspace_id, user_id) VALUES ($1,$2),($1,$3)`, wsID, drafter, reviewer)
	require.NoError(t, err)
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_workspace_role_assignment (workspace_id, role, principal_type, principal_id) VALUES ($1,'reviewer','user',$2)`,
		wsID, reviewer)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_document (workspace_id, title, type, created_by) VALUES ($1,'Kebijakan ABC','sop',$2) RETURNING id`,
		wsID, drafter).Scan(&docID))

	wsRepo := workspace.NewRepository(pool)
	wsSvc := workspace.NewService(wsRepo)
	emailRepo := email.NewRepository(pool, 60*time.Second)
	dbRes := email.NewDBResolver(pool)

	n := workflow_notify.NewNotifier(wsSvc, emailRepo, dbRes, "https://dms.test")
	doc := intDoc{id: docID, ws: wsID, by: drafter, title: "Kebijakan ABC"}
	n.OnTransition(ctx, doc, "draft", "in_review", drafter, "tolong cek")

	// Verify outbox row exists for reviewer
	var toUserID int64
	var subject, body, kind string
	var coalesceKey *string
	err = pool.QueryRow(ctx, `
		SELECT to_user_id, subject, body_text, kind, coalesce_key
		  FROM sp3_email_outbox
		 WHERE kind = 'workflow' AND to_user_id = $1
		 ORDER BY id DESC LIMIT 1`, reviewer).
		Scan(&toUserID, &subject, &body, &kind, &coalesceKey)
	require.NoError(t, err)
	require.Equal(t, reviewer, toUserID)
	require.Contains(t, subject, "Kebijakan ABC")
	require.Contains(t, body, "drafter") // actor username rendered
	require.Contains(t, body, "tolong cek")
	require.Equal(t, "workflow", kind)
	require.Nil(t, coalesceKey, "workflow emails should not coalesce")
}
```

- [ ] **Step 2: Run test**

```powershell
go test -tags=integration ./internal/modules/sp3/workflow_notify -v
```

Expected: PASS.

- [ ] **Step 3: Commit**

```powershell
git add internal/modules/sp3/workflow_notify/notifier_int_test.go
git commit -m "test(sp3/workflow_notify): integration end-to-end notifier → outbox"
```

---

## Task 6: Hook notifier into `document.Service.TransitionDoc`

**Files:**
- Modify: `internal/modules/sp3/document/service.go`

- [ ] **Step 1: Read the TransitionDoc tail**

Run `grep -n "func.*TransitionDoc\|tx.Commit" internal/modules/sp3/document/service.go` and read 30 lines around the `tx.Commit(ctx)` call inside `TransitionDoc` to confirm context vars in scope (`doc`, `to`, `callerUserID`, `note`).

- [ ] **Step 2: Add the notifier field + adapter + hook**

Edit `internal/modules/sp3/document/service.go`:

1. Add import:
```go
import (
	// ... existing imports ...
	"dms-2/internal/modules/sp3/workflow_notify"
)
```

2. Add interface + adapter near the top of the file (after the existing type declarations):
```go
// WorkflowNotifier is the narrow surface document.Service uses to fire
// transition emails. Implemented by *workflow_notify.Notifier. May be nil
// (no-op) for tests / phased rollout.
type WorkflowNotifier interface {
	OnTransition(ctx context.Context, doc workflow_notify.DocLike, from, to string, actorUserID int64, note string)
}

// docLikeAdapter wraps *Document to satisfy workflow_notify.DocLike. Defined
// in this package to avoid a document → workflow_notify → document import
// cycle (workflow_notify owns the interface).
type docLikeAdapter struct{ doc *Document }

func (a docLikeAdapter) ID() int64          { return a.doc.ID }
func (a docLikeAdapter) WorkspaceID() int64 { return a.doc.WorkspaceID }
func (a docLikeAdapter) Title() string      { return a.doc.Title }
func (a docLikeAdapter) CreatedBy() int64 {
	if a.doc.CreatedBy == nil {
		return 0
	}
	return *a.doc.CreatedBy
}
```

3. Add field to `Service` struct:
```go
type Service struct {
	// ... existing fields ...
	notifier WorkflowNotifier // may be nil
}
```

4. Update `NewService` signature to accept notifier (nil = disabled):
```go
func NewService(repo *Repository, roles RoleResolver, codec Materializer, notifier WorkflowNotifier) *Service {
	return &Service{repo: repo, roles: roles, codec: codec, notifier: notifier}
}
```

5. Inside `TransitionDoc`, immediately AFTER `tx.Commit(ctx)` (and after the auto-numbering block that may run between commit and return), and BEFORE the final `return` of `TransitionResult`, add:

```go
	// Best-effort, async fan-out of workflow email notifications. Runs in
	// background with a fresh context so the request can return immediately;
	// errors are logged inside the notifier, never propagated.
	if s.notifier != nil {
		fromStatus := doc.Status // captured before UpdateStatus mutated repo state — `doc` is the in-memory copy from earlier Get
		go s.notifier.OnTransition(
			context.Background(),
			docLikeAdapter{doc: doc},
			fromStatus,
			to,
			callerUserID,
			note,
		)
	}
```

Important: locate the assignment of `doc.Status = to` (if any) AFTER the commit and capture `fromStatus` BEFORE that line. Read the function carefully — the existing code does `s.repo.UpdateStatus(ctx, tx, docID, doc.Status, to)` which uses `doc.Status` (still original) as the optimistic-concurrency precondition, so `doc.Status` is still the FROM status at this point. Safe to capture.

- [ ] **Step 3: Update all NewService callers**

```powershell
grep -rn "document.NewService\(" --include="*.go" .
```

Expected sites:
- `internal/modules/sp3/module.go` (production)
- `internal/modules/sp3/comment/comment_int_test.go` (test)
- possibly others (`grep` to confirm)

Update each call site to pass a fourth arg. For tests, use `nil`:

```go
// in tests:
docSvc := document.NewService(repo, wsSvc, codec, nil)
```

For `module.go`, you'll handle in Task 7. Pass `nil` for now if the build breaks:

```go
m.docSvc = document.NewService(m.docRepo, m.wsSvc, docCodec, nil)
```

- [ ] **Step 4: Verify compile**

```powershell
go build ./...
go vet ./...
```

Expected: clean.

- [ ] **Step 5: Run existing tests**

```powershell
go test ./internal/modules/sp3/... 2>&1 | tail -10
go test -tags=integration ./internal/modules/sp3/... 2>&1 | tail -10
```

All existing tests should still pass — nil notifier is a no-op.

- [ ] **Step 6: Commit**

```powershell
git add internal/modules/sp3/document/service.go
# plus any test files whose NewService calls you updated
git add internal/modules/sp3/comment/comment_int_test.go
git commit -m "feat(sp3/document): wire WorkflowNotifier into TransitionDoc (best-effort async)"
```

---

## Task 7: Module wiring — instantiate notifier + plumb env

**Files:**
- Modify: `internal/modules/sp3/module.go`

- [ ] **Step 1: Add imports**

In `internal/modules/sp3/module.go`, add:

```go
import (
	// ... existing ...
	"dms-2/internal/modules/sp3/workflow_notify"
)
```

- [ ] **Step 2: Add Module field**

```go
type Module struct {
	// ... existing fields ...
	workflowNotifier *workflow_notify.Notifier
}
```

- [ ] **Step 3: Instantiate in Boot**

Inside `(m *Module).Boot(...)`, AFTER `m.emailRepo` and `m.wsSvc` are constructed (they already exist from prior tasks), add:

```go
	appBaseURL := envDef("APP_BASE_URL", "http://localhost:5173")
	m.workflowNotifier = workflow_notify.NewNotifier(
		m.wsSvc,                       // ResolveRoleMembers
		m.emailRepo,                   // Enqueue
		email.NewDBResolver(deps.DB),  // ResolveEmail + ResolveUsername
		appBaseURL,
	)
```

Then update the `document.NewService` call to pass it (replacing the `nil` from Task 6):

```go
	m.docSvc = document.NewService(m.docRepo, m.wsSvc, docCodec, m.workflowNotifier)
```

- [ ] **Step 4: Verify compile + smoke**

```powershell
go build ./...
go vet ./...
go test ./... 2>&1 | tail -10
go test -tags=integration ./... 2>&1 | tail -10
```

All clean. Existing tests still pass.

- [ ] **Step 5: Commit**

```powershell
git add internal/modules/sp3/module.go
git commit -m "feat(sp3): instantiate workflow_notify.Notifier in module Boot"
```

---

## Task 8: README + .env.example updates

**Files:**
- Modify: `README.md`
- Modify: `.env.example`

- [ ] **Step 1: Add APP_BASE_URL to .env.example**

Append to `.env.example`:

```
# Public-facing base URL for app links in transactional emails (F15 workflow
# notifications). Leave default for local dev (Vite); set to your domain in
# production.
APP_BASE_URL=http://localhost:5173
```

- [ ] **Step 2: README — F15 section**

Add a new section in `README.md` after the existing email infrastructure mention:

````markdown
## Workflow email notifications (F15)

When a document moves through the workflow, SP3 emails the next-step
stakeholders automatically. Reuses the same outbox + worker as @mention emails
— set `SMTP_HOST` to enable real delivery.

| Transition | Recipients |
|---|---|
| Draft → In Review | All reviewers in the workspace |
| In Review → Pending Approval | All approvers |
| Pending Approval → Approved | Drafter + all reviewers + all approvers |
| In Review → Draft (reject) | Drafter |
| Pending Approval → In Review (reject) | All reviewers |

The actor (user who clicked the transition button) is always excluded from
recipients. Notifications fire asynchronously after the transition commits;
errors are logged but never block the transition response.

### Tunable env

| Var | Default | What it does |
|---|---|---|
| `APP_BASE_URL` | `http://localhost:5173` | Base URL used in email links (`{base}/sp3/workspaces/{ws}/doc/{id}`). |
````

- [ ] **Step 3: Commit**

```powershell
git add README.md .env.example
git commit -m "docs(sp3): README + .env.example — F15 workflow email notifications"
```

---

## Final verification + merge

- [ ] **Run full test matrix**

```powershell
go test ./... 2>&1 | tail -5
go test -tags=integration ./... 2>&1 | tail -5
```

All green.

- [ ] **Manual smoke (optional but recommended)**

Restart Go server. With two browser sessions (drafter + reviewer):
1. Drafter creates a doc, clicks "Kirim ke Review".
2. Wait ~70 seconds (worker interval 5s + coalesce holdoff 60s).
3. Check outbox:
   ```powershell
   docker exec dms-2-postgres-1 psql -U dms -d dms -c "SELECT id, to_user_id, subject, kind, sent_at, last_error FROM sp3_email_outbox WHERE kind='workflow' ORDER BY id DESC LIMIT 5"
   ```
   Expect: row with `to_user_id` = reviewer, `kind='workflow'`, `sent_at` filled, `last_error='dev-noop'` (no SMTP).

- [ ] **Fast-forward merge to SP3**

```powershell
git checkout SP3
git merge --ff-only SP3-workflow-email
git branch -d SP3-workflow-email
```

---

# Self-review notes (filled by writer)

**Spec coverage:**
- 5 transition events → Tasks 3 (templates) + 4 (notifier mapping)
- Recipient resolution (role + team expand + actor exclude + drafter) → Tasks 1 (repo) + 4 (notifier)
- No coalesce key for workflow events → Task 4 asserted in unit test + Task 5 asserted in integration
- Best-effort async dispatch after commit → Task 6 hook
- Panic recovery → Task 4 notifier code
- `email.KindWorkflow` constant → Task 2
- `APP_BASE_URL` env var → Task 7 wiring + Task 8 docs
- Templates Indonesian + actor + note + link → Task 3
- Note truncation 500 char → Task 4 notifier (+ unit test)
- Unmapped transition silent skip → Task 4
- Edge case: drafter is nil (`*int64` zero) → Task 6 adapter returns 0 + Task 4 `if doc.CreatedBy() != 0` guard

**Type consistency check:**
- `email.EnqueueInput.Kind` = `email.Kind` (string-typed). `email.KindWorkflow` constant added in Task 2 and consumed in Task 4. ✓
- `workflow_notify.DocLike` defined in Task 4 (notifier.go). Document adapter in Task 6 (`docLikeAdapter` in `document/service.go`). All four methods match. ✓
- `userInfo` interface in Task 4 requires `ResolveEmail` + `ResolveUsername`. `*email.DBResolver` already has `ResolveEmail` (pre-existing) and gains `ResolveUsername` in Task 2. ✓

**No placeholders detected.**
