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

type wsMembership interface {
	IsWorkspaceMember(ctx context.Context, workspaceID, userID int64) (bool, error)
}

type Service struct {
	repo *Repository
	docs docRepo
	ws   wsMembership
}

func NewService(repo *Repository, docs docRepo, ws wsMembership) *Service {
	return &Service{repo: repo, docs: docs, ws: ws}
}

func (s *Service) ListForMe(ctx context.Context, docID, userID int64, unseen bool) ([]ForMeItem, error) {
	doc, err := s.docs.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	ok, err := s.ws.IsWorkspaceMember(ctx, doc.WorkspaceID, userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}
	return s.repo.ListForUser(ctx, docID, userID, unseen)
}

// MarkSeen sets seen_at = now() for the given mention id, but only if the
// caller is the user the mention is for. A wrong-user mention id is a silent
// no-op (the WHERE clause filters by mentioned_user). 204 No Content even
// when the row doesn't exist — by design, for idempotency.
func (s *Service) MarkSeen(ctx context.Context, mentionID, userID int64) error {
	return s.repo.MarkSeen(ctx, mentionID, userID)
}
