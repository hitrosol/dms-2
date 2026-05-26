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
