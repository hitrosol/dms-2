package comment

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/modules/sp3/document"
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

type Service struct {
	repo     *Repository
	docs     docRepo
	roles    roleResolver
	validate *validator.Validate
}

func NewService(repo *Repository, docs docRepo, roles roleResolver) *Service {
	return &Service{repo: repo, docs: docs, roles: roles, validate: validator.New()}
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

func (s *Service) Create(ctx context.Context, docID, userID int64, in CreateInput) (*Comment, error) {
	if _, _, err := s.requireCommenter(ctx, docID, userID); err != nil { return nil, err }
	if err := s.validate.Struct(&in); err != nil {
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
	return s.repo.Create(ctx, docID, userID, in)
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
	if _, _, err := s.requireCommenter(ctx, c.DocumentID, userID); err != nil { return false, err }
	return s.repo.ToggleReaction(ctx, commentID, userID, emoji)
}

func (s *Service) Update(ctx context.Context, commentID, userID int64, in UpdateInput) (*Comment, error) {
	c, err := s.repo.Get(ctx, commentID)
	if err != nil { return nil, err }
	if _, _, err := s.requireCommenter(ctx, c.DocumentID, userID); err != nil { return nil, err }
	if c.DeletedAt != nil {
		return nil, fmt.Errorf("%w: comment is deleted", ErrInvalidInput)
	}
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if in.Body != nil {
		if c.AuthorID != userID { return nil, ErrForbidden }
		if err := s.repo.UpdateBody(ctx, commentID, *in.Body); err != nil { return nil, err }
	}
	if in.Resolved != nil {
		if c.ParentID != nil {
			return nil, fmt.Errorf("%w: cannot resolve a reply", ErrInvalidInput)
		}
		if err := s.repo.SetResolved(ctx, commentID, userID, *in.Resolved); err != nil { return nil, err }
	}
	return s.repo.Get(ctx, commentID)
}

// Delete soft-deletes (author only) or hard-deletes (writer-only, top-level
// orphan only). Caller passes the doc-state-aware decision via `hard`.
func (s *Service) Delete(ctx context.Context, commentID, userID int64, hard bool) error {
	c, err := s.repo.Get(ctx, commentID)
	if err != nil { return err }
	_, tier, err := s.requireCommenter(ctx, c.DocumentID, userID)
	if err != nil { return err }
	if hard {
		if tier != "writer" { return ErrForbidden }
		if c.ParentID != nil { return fmt.Errorf("%w: hard delete only for top-level", ErrInvalidInput) }
		return s.repo.HardDelete(ctx, commentID)
	}
	if c.AuthorID != userID { return ErrForbidden }
	return s.repo.SoftDelete(ctx, commentID)
}
