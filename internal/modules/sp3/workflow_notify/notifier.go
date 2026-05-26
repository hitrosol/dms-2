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

	// Truncate note to 500 runes (rune-safe; bytes may exceed that).
	if r := []rune(note); len(r) > 500 {
		note = string(r[:500]) + "…"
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
