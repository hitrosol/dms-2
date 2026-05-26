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

func (s *Service) ListForMe(ctx context.Context, docID, userID int64, unseen bool) ([]ForMeItem, error) {
	if _, err := s.docs.Get(ctx, docID); err != nil {
		return nil, err
	}
	return s.repo.ListForUser(ctx, docID, userID, unseen)
}

func (s *Service) MarkSeen(ctx context.Context, mentionID, userID int64) error {
	return s.repo.MarkSeen(ctx, mentionID, userID)
}
