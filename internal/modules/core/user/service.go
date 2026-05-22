package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/platform/crypto"
)

type RepositoryAPI interface {
	Create(ctx context.Context, personID int64, username, passwordHash string) (*User, error)
	Get(ctx context.Context, id int64) (*User, error)
	GetByUsername(ctx context.Context, username string) (*User, error)
	UpdatePasswordHash(ctx context.Context, id int64, hash string, mustChange bool) error
	List(ctx context.Context, limit, offset int) ([]*User, int64, error)
	SetActive(ctx context.Context, id int64, active bool) error
	Delete(ctx context.Context, id int64) error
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

func (s *Service) Create(ctx context.Context, in CreateInput) (*User, error) {
	if err := s.v.Struct(in); err != nil {
		return nil, toValidationError(err)
	}
	hash, err := crypto.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, in.PartnerID, in.Username, hash)
}

func (s *Service) Get(ctx context.Context, id int64) (*User, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) List(ctx context.Context, page, pageSize int) ([]*User, int64, error) {
	if page < 1 { page = 1 }
	if pageSize < 1 || pageSize > 100 { pageSize = 20 }
	return s.repo.List(ctx, pageSize, (page-1)*pageSize)
}

func (s *Service) Activate(ctx context.Context, id int64)   error { return s.repo.SetActive(ctx, id, true) }
func (s *Service) Deactivate(ctx context.Context, id int64) error { return s.repo.SetActive(ctx, id, false) }
func (s *Service) Delete(ctx context.Context, id int64)     error { return s.repo.Delete(ctx, id) }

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
