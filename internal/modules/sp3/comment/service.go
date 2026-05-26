package comment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/mention"
	"dms-2/internal/modules/sp3/workspace"
)

var (
	ErrForbidden    = errors.New("comment: forbidden")
	ErrInvalidInput = errors.New("comment: invalid input")
)

// docRepo is the narrow subset of sp3/document.Repository we depend on.
type docRepo interface {
	Get(ctx context.Context, id int64) (*document.Document, error)
}

type roleResolver interface {
	ResolveUserRoles(ctx context.Context, workspaceID, userID int64) (*workspace.ResolvedRoles, error)
}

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

// AuditLogger emits audit events. Wired by module.go. May be nil.
type AuditLogger interface {
	Log(ctx context.Context, entry AuditEntry)
}

type AuditEntry struct {
	WorkspaceID  *int64
	DocumentID   *int64
	Action       string
	TargetKind   string
	TargetID     *int64
	Metadata     map[string]any
	Success      bool
	ErrorMessage string
}

type Service struct {
	repo     *Repository
	docs     docRepo
	roles    roleResolver
	mentions mentionRepo
	emails   emailEnqueuer
	wsLookup wsLookup
	auditLog AuditLogger
	validate *validator.Validate
}

func NewService(repo *Repository, docs docRepo, roles roleResolver,
	mentions mentionRepo, emails emailEnqueuer, ws wsLookup,
	auditLog AuditLogger) *Service {
	return &Service{
		repo: repo, docs: docs, roles: roles, mentions: mentions,
		emails: emails, wsLookup: ws, auditLog: auditLog,
		validate: validator.New(),
	}
}

// requireCommenter ensures the caller has at least viewer-tier access to the
// doc's workspace (drafter/reviewer/approver/admin_sp3). Returns the doc so
// callers can do extra checks (e.g., writer-only for hard delete).
func (s *Service) requireCommenter(ctx context.Context, docID, userID int64) (*document.Document, string, error) {
	doc, err := s.docs.Get(ctx, docID)
	if err != nil { return nil, "", err }
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil { return nil, "", err }
	tier := document.PermissionTier(rr.Roles)
	if tier == "" { return nil, "", ErrForbidden }
	return doc, tier, nil
}

// validateProseDoc rejects bodies that don't conform to {type:"doc", content:[non-empty]}
// or exceed 64KB. Keeps junk out of the DB without enforcing TipTap's full schema.
func validateProseDoc(raw json.RawMessage) error {
	if len(raw) > 64*1024 {
		return fmt.Errorf("body too large")
	}
	if len(raw) == 0 {
		return fmt.Errorf("body required")
	}
	// Reject literal JSON null.
	trimmed := bytes.TrimSpace(raw)
	if string(trimmed) == "null" {
		return fmt.Errorf("body required")
	}
	var doc struct {
		Type    string            `json:"type"`
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("not json")
	}
	if doc.Type != "doc" {
		return fmt.Errorf(`root type must be "doc"`)
	}
	if len(doc.Content) == 0 {
		return fmt.Errorf("body content required")
	}
	return nil
}

func (s *Service) Create(ctx context.Context, docID, userID int64, in CreateInput) (*Comment, error) {
	doc, _, err := s.requireCommenter(ctx, docID, userID)
	if err != nil { return nil, err }
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if err := validateProseDoc(in.BodyJSON); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	// Reply must point to a top-level comment in the same doc; top-level must
	// have a non-empty anchor (UUID). Soft validation here, hard at SQL via
	// CHECK + FK.
	if in.ParentID != nil {
		parent, err := s.repo.Get(ctx, *in.ParentID)
		if err != nil { return nil, err }
		if parent.DocumentID != docID { return nil, ErrInvalidInput }
		if parent.ParentID != nil { return nil, fmt.Errorf("%w: cannot reply to a reply", ErrInvalidInput) }
		// replies should not carry their own anchor
		in.AnchorID, in.AnchorQuote = nil, nil
	} else if in.AnchorID == nil || *in.AnchorID == "" {
		return nil, fmt.Errorf("%w: top-level comment requires anchor_id", ErrInvalidInput)
	}
	c, err := s.repo.Create(ctx, docID, userID, in)
	if err != nil { return nil, err }
	if err := s.applyMentions(ctx, doc, c.ID, c.BodyJSON, userID); err != nil {
		// non-fatal: log and continue; comment is created
		slog.Warn("apply mentions failed", "comment_id", c.ID, "err", err)
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID,
		DocumentID:  &doc.ID,
		Action:      "comment.create",
		TargetKind:  "comment",
		TargetID:    &c.ID,
		Metadata: map[string]any{
			"anchor_id":    c.AnchorID,
			"anchor_quote": c.AnchorQuote,
		},
	})
	return c, nil
}

// applyMentions extracts user IDs from body, filters to workspace members,
// reconciles sp3_mention, and enqueues a mention email per newly added user
// (skipping self-mention).
func (s *Service) applyMentions(ctx context.Context, doc *document.Document, commentID int64, body json.RawMessage, byUser int64) error {
	ids, err := mention.ExtractMentionedUserIDs(body)
	if err != nil { return err }

	// filter to workspace members
	valid := make([]int64, 0, len(ids))
	for _, uid := range ids {
		ok, err := s.wsLookup.IsWorkspaceMember(ctx, doc.WorkspaceID, uid)
		if err != nil {
			slog.Warn("mention: workspace member lookup failed",
				"workspace_id", doc.WorkspaceID, "user_id", uid, "err", err)
			continue
		}
		if ok {
			valid = append(valid, uid)
		}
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
			"mentions": []map[string]any{{
				"comment_id":   commentID,
				"source_type":  "comment",
				"snippet":      snippet,
				"mentioned_by": byUser,
			}},
		})
		key := fmt.Sprintf("mention:%d:%d", uid, doc.ID)
		_ = s.emails.Enqueue(ctx, email.EnqueueInput{
			ToUserID:    uid,
			Subject:     fmt.Sprintf("Anda di-mention di [%s]", doc.Title),
			BodyText:    fmt.Sprintf("Anda di-mention pada dokumen [%s].\n\n%q\n\nBuka: /sp3/document/%d", doc.Title, snippet, doc.ID),
			Payload:     payload,
			Kind:        email.KindMention,
			CoalesceKey: &key,
		}, doc.Title)
	}
	return nil
}

func (s *Service) List(ctx context.Context, docID, userID int64) ([]Comment, error) {
	if _, _, err := s.requireCommenter(ctx, docID, userID); err != nil { return nil, err }
	return s.repo.ListByDoc(ctx, docID, userID)
}

// ToggleReaction is permission-gated by requireCommenter on the comment's doc;
// emoji must be in AllowedEmojis. Returns whether the reaction is now present.
func (s *Service) ToggleReaction(ctx context.Context, commentID, userID int64, emoji string) (bool, error) {
	if !AllowedEmojis[emoji] { return false, fmt.Errorf("%w: emoji not allowed", ErrInvalidInput) }
	c, err := s.repo.Get(ctx, commentID)
	if err != nil { return false, err }
	doc, _, err := s.requireCommenter(ctx, c.DocumentID, userID)
	if err != nil { return false, err }
	added, err := s.repo.ToggleReaction(ctx, commentID, userID, emoji)
	if err != nil { return added, err }
	action := "comment.react"
	if !added { action = "comment.unreact" }
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: action, TargetKind: "comment", TargetID: &commentID,
		Metadata: map[string]any{"emoji": emoji},
	})
	return added, nil
}

func (s *Service) Update(ctx context.Context, commentID, userID int64, in UpdateInput) (*Comment, error) {
	c, err := s.repo.Get(ctx, commentID)
	if err != nil { return nil, err }
	doc, _, err := s.requireCommenter(ctx, c.DocumentID, userID)
	if err != nil { return nil, err }
	if c.DeletedAt != nil {
		return nil, fmt.Errorf("%w: comment is deleted", ErrInvalidInput)
	}
	if in.BodyJSON != nil {
		if c.AuthorID != userID { return nil, ErrForbidden }
		if err := validateProseDoc(*in.BodyJSON); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		if err := s.repo.UpdateBody(ctx, commentID, *in.BodyJSON); err != nil { return nil, err }
		// re-apply mentions after body update (non-fatal)
		if err := s.applyMentions(ctx, doc, commentID, *in.BodyJSON, userID); err != nil {
			slog.Warn("apply mentions failed on update", "comment_id", commentID, "err", err)
		}
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
			Action: "comment.update", TargetKind: "comment", TargetID: &commentID,
		})
	}
	if in.Resolved != nil {
		if c.ParentID != nil {
			return nil, fmt.Errorf("%w: cannot resolve a reply", ErrInvalidInput)
		}
		if err := s.repo.SetResolved(ctx, commentID, userID, *in.Resolved); err != nil { return nil, err }
		action := "comment.resolve"
		if !*in.Resolved { action = "comment.unresolve" }
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
			Action: action, TargetKind: "comment", TargetID: &commentID,
		})
	}
	return s.repo.Get(ctx, commentID)
}

// Delete soft-deletes (author only) or hard-deletes (writer-only, top-level
// orphan only). Caller passes the doc-state-aware decision via `hard`.
func (s *Service) Delete(ctx context.Context, commentID, userID int64, hard bool) error {
	c, err := s.repo.Get(ctx, commentID)
	if err != nil { return err }
	doc, tier, err := s.requireCommenter(ctx, c.DocumentID, userID)
	if err != nil { return err }
	if hard {
		if tier != "writer" { return ErrForbidden }
		if c.ParentID != nil { return fmt.Errorf("%w: hard delete only for top-level", ErrInvalidInput) }
		if err := s.repo.HardDelete(ctx, commentID); err != nil { return err }
		// revoke mentions for hard-deleted comment (best-effort)
		if err := s.mentions.RevokeAllForSource(ctx, mention.SourceComment, commentID); err != nil {
			slog.Warn("revoke mentions failed on hard delete", "comment_id", commentID, "err", err)
		}
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
			Action: "comment.delete", TargetKind: "comment", TargetID: &commentID,
			Metadata: map[string]any{"hard": true},
		})
		return nil
	}
	if c.AuthorID != userID { return ErrForbidden }
	if err := s.repo.SoftDelete(ctx, commentID); err != nil { return err }
	// revoke mentions for soft-deleted comment (best-effort)
	if err := s.mentions.RevokeAllForSource(ctx, mention.SourceComment, commentID); err != nil {
		slog.Warn("revoke mentions failed on soft delete", "comment_id", commentID, "err", err)
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: "comment.delete", TargetKind: "comment", TargetID: &commentID,
		Metadata: map[string]any{"hard": false},
	})
	return nil
}

func (s *Service) emitAudit(ctx context.Context, e AuditEntry) {
	if s.auditLog == nil { return }
	if e.ErrorMessage == "" { e.Success = true }
	s.auditLog.Log(ctx, e)
}
