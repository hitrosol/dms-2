package team

import (
	"context"
	"fmt"

	"github.com/go-playground/validator/v10"
)

type Service struct {
	repo     *Repository
	validate *validator.Validate
}

func NewService(repo *Repository) *Service {
	return &Service{
		repo:     repo,
		validate: validator.New(validator.WithRequiredStructEnabled()),
	}
}

func (s *Service) Create(ctx context.Context, workspaceID int64, in CreateInput) (*Team, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	return s.repo.Create(ctx, workspaceID, in)
}

func (s *Service) Get(ctx context.Context, id int64) (*Team, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (*Team, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	return s.repo.Update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

func (s *Service) ListByWorkspace(ctx context.Context, workspaceID int64) ([]*Team, error) {
	return s.repo.ListByWorkspace(ctx, workspaceID)
}

func (s *Service) AddMember(ctx context.Context, teamID, userID int64) error {
	return s.repo.AddMember(ctx, teamID, userID)
}

func (s *Service) RemoveMember(ctx context.Context, teamID, userID int64) error {
	return s.repo.RemoveMember(ctx, teamID, userID)
}

func (s *Service) ListMembers(ctx context.Context, teamID int64) ([]Member, error) {
	return s.repo.ListMembers(ctx, teamID)
}
