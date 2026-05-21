package person

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"
)

// RepositoryAPI is the minimum the service needs from a repository.
type RepositoryAPI interface {
	Create(ctx context.Context, in CreateInput) (*Person, error)
	Get(ctx context.Context, id int64) (*Person, error)
	GetByEmail(ctx context.Context, email string) (*Person, error)
	List(ctx context.Context, limit, offset int) ([]*Person, int64, error)
	Update(ctx context.Context, id int64, in UpdateInput) (*Person, error)
	Delete(ctx context.Context, id int64) error
}

type Service struct {
	repo RepositoryAPI
	v    *validator.Validate
}

func NewService(repo RepositoryAPI) *Service {
	return &Service{repo: repo, v: validator.New(validator.WithRequiredStructEnabled())}
}

type ValidationError struct {
	Fields map[string][]string
}

func (e *ValidationError) Error() string { return "validation failed" }

func (s *Service) Create(ctx context.Context, in CreateInput) (*Person, error) {
	if err := s.v.Struct(in); err != nil {
		return nil, toValidationError(err)
	}
	return s.repo.Create(ctx, in)
}

func (s *Service) Get(ctx context.Context, id int64) (*Person, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) List(ctx context.Context, page, pageSize int) ([]*Person, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return s.repo.List(ctx, pageSize, (page-1)*pageSize)
}

func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (*Person, error) {
	if err := s.v.Struct(in); err != nil {
		return nil, toValidationError(err)
	}
	return s.repo.Update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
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
