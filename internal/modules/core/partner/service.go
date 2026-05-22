package partner

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-playground/validator/v10"
)

type Service struct {
	repo     *Repository
	validate *validator.Validate
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo, validate: validator.New(validator.WithRequiredStructEnabled())}
}

var ErrKindMismatch = errors.New("kind/fields mismatch")

func ValidateKindFields(kind Kind, person *PersonFieldsInput, org *OrgFieldsInput) error {
	if kind == KindPerson && !org.Empty() {
		return fmt.Errorf("%w: kind=person but organization fields supplied", ErrKindMismatch)
	}
	if kind == KindOrganization && !person.Empty() {
		return fmt.Errorf("%w: kind=organization but person fields supplied", ErrKindMismatch)
	}
	return nil
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*Partner, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	if err := ValidateKindFields(in.Kind, in.Person, in.Org); err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, in)
}

func (s *Service) Get(ctx context.Context, id int64) (*Partner, error) { return s.repo.Get(ctx, id) }

func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (*Partner, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	existing, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := ValidateKindFields(existing.Kind, in.Person, in.Org); err != nil {
		return nil, err
	}
	return s.repo.Update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64, hard bool) error {
	return s.repo.Delete(ctx, id, hard)
}

func (s *Service) List(ctx context.Context, f ListFilter) ([]*Partner, error) {
	return s.repo.List(ctx, f)
}

// Bank
func (s *Service) CreateBankAccount(ctx context.Context, partnerID int64, in BankAccountInput) (*BankAccount, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	return s.repo.CreateBankAccount(ctx, partnerID, in)
}

func (s *Service) ListBankAccounts(ctx context.Context, partnerID int64) ([]*BankAccount, error) {
	return s.repo.ListBankAccounts(ctx, partnerID)
}

func (s *Service) UpdateBankAccount(ctx context.Context, partnerID, bankID int64, in BankAccountInput) (*BankAccount, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	return s.repo.UpdateBankAccount(ctx, partnerID, bankID, in)
}

func (s *Service) DeleteBankAccount(ctx context.Context, partnerID, bankID int64, hard bool) error {
	return s.repo.DeleteBankAccount(ctx, partnerID, bankID, hard)
}

func (s *Service) SetDefaultBankAccount(ctx context.Context, partnerID, bankID int64) error {
	return s.repo.SetDefaultBankAccount(ctx, partnerID, bankID)
}
