package group

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"
)

type RepositoryAPI interface {
	Create(ctx context.Context, in CreateInput) (*Group, error)
	Get(ctx context.Context, id int64) (*Group, error)
	GetByCode(ctx context.Context, code string) (*Group, error)
	List(ctx context.Context) ([]*Group, error)
	Update(ctx context.Context, id int64, in UpdateInput) (*Group, error)
	Delete(ctx context.Context, id int64) error
	AssignUser(ctx context.Context, userID, groupID, grantedBy int64) error
	RevokeUser(ctx context.Context, userID, groupID int64) error
	ListUserGroups(ctx context.Context, userID int64) ([]*Group, error)
}

type Service struct {
	repo RepositoryAPI
	v    *validator.Validate
}

func NewService(repo RepositoryAPI) *Service {
	return &Service{repo: repo, v: validator.New(validator.WithRequiredStructEnabled())}
}

type ValidationError struct{ Fields map[string][]string }

func (e *ValidationError) Error() string { return "validation failed" }

func (s *Service) Create(ctx context.Context, in CreateInput) (*Group, error) {
	if err := s.v.Struct(in); err != nil { return nil, toValidationError(err) }
	return s.repo.Create(ctx, in)
}
func (s *Service) Get(ctx context.Context, id int64) (*Group, error) { return s.repo.Get(ctx, id) }
func (s *Service) GetByCode(ctx context.Context, code string) (*Group, error) { return s.repo.GetByCode(ctx, code) }
func (s *Service) List(ctx context.Context) ([]*Group, error) { return s.repo.List(ctx) }
func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (*Group, error) {
	if err := s.v.Struct(in); err != nil { return nil, toValidationError(err) }
	return s.repo.Update(ctx, id, in)
}
func (s *Service) Delete(ctx context.Context, id int64) error { return s.repo.Delete(ctx, id) }
func (s *Service) AssignUser(ctx context.Context, userID, groupID, grantedBy int64) error {
	return s.repo.AssignUser(ctx, userID, groupID, grantedBy)
}
func (s *Service) RevokeUser(ctx context.Context, userID, groupID int64) error {
	return s.repo.RevokeUser(ctx, userID, groupID)
}
func (s *Service) ListUserGroups(ctx context.Context, userID int64) ([]*Group, error) {
	return s.repo.ListUserGroups(ctx, userID)
}

func toValidationError(err error) *ValidationError {
	fields := map[string][]string{}
	var vErrs validator.ValidationErrors
	if errors.As(err, &vErrs) {
		for _, fe := range vErrs {
			fields[fe.Field()] = append(fields[fe.Field()], fmt.Sprintf("rule: %s", fe.Tag()))
		}
	}
	return &ValidationError{Fields: fields}
}
