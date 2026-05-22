package workspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/go-playground/validator/v10"
)

// Service-layer sentinel errors. Handlers should use errors.Is.
var (
	ErrInvalidRole          = errors.New("invalid role")
	ErrInvalidPrincipalType = errors.New("invalid principal_type")
	ErrUserNotMember        = errors.New("user is not a workspace member")
)

// Whitelists for polymorphic principal/role inputs. The DB enum enforces
// these too, but the service rejects bad values up-front with typed errors
// so handlers can map them to 400 (instead of bubbling a pg error as 500).
var validRoles = map[string]bool{
	"drafter": true, "reviewer": true, "approver": true, "admin_sp3": true, "user": true,
}
var validPrincipalTypes = map[string]bool{
	"user": true, "team": true,
}

var slugRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

type Service struct {
	repo     *Repository
	validate *validator.Validate
}

func NewService(repo *Repository) *Service {
	v := validator.New(validator.WithRequiredStructEnabled())
	_ = v.RegisterValidation("alphanumdash", func(fl validator.FieldLevel) bool {
		return slugRE.MatchString(fl.Field().String())
	})
	return &Service{repo: repo, validate: v}
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*Workspace, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	return s.repo.Create(ctx, in)
}

func (s *Service) Get(ctx context.Context, id int64) (*Workspace, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (*Workspace, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	return s.repo.Update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

func (s *Service) ListForUser(ctx context.Context, userID int64) ([]*Workspace, error) {
	return s.repo.ListForUser(ctx, userID)
}

// --- Members ---

func (s *Service) AddMember(ctx context.Context, workspaceID, userID int64) error {
	return s.repo.AddMember(ctx, workspaceID, userID)
}

func (s *Service) RemoveMember(ctx context.Context, workspaceID, userID int64) error {
	return s.repo.RemoveMember(ctx, workspaceID, userID)
}

func (s *Service) ListMembers(ctx context.Context, workspaceID int64) ([]Member, error) {
	return s.repo.ListMembers(ctx, workspaceID)
}

// --- Role assignments ---

func (s *Service) GrantRole(ctx context.Context, workspaceID int64,
	role, principalType string, principalID int64) (*RoleAssignment, error) {
	if !validRoles[role] {
		return nil, fmt.Errorf("%w: %s", ErrInvalidRole, role)
	}
	if !validPrincipalTypes[principalType] {
		return nil, fmt.Errorf("%w: %s", ErrInvalidPrincipalType, principalType)
	}
	// When principal is a user, require they're already a workspace member.
	// (Team grants don't require team membership in the workspace — teams
	// are workspace-scoped already via sp3_team.workspace_id.)
	if principalType == "user" {
		ok, err := s.repo.IsMember(ctx, workspaceID, principalID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrUserNotMember
		}
	}
	return s.repo.GrantRole(ctx, workspaceID, role, principalType, principalID)
}

func (s *Service) RevokeRole(ctx context.Context, id int64) error {
	return s.repo.RevokeRole(ctx, id)
}

func (s *Service) ListRoleAssignments(ctx context.Context, workspaceID int64) ([]RoleAssignment, error) {
	return s.repo.ListRoleAssignments(ctx, workspaceID)
}

func (s *Service) ResolveUserRoles(ctx context.Context, workspaceID, userID int64) (*ResolvedRoles, error) {
	roles, err := s.repo.ResolveUserRoles(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	return &ResolvedRoles{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Roles:       roles,
	}, nil
}
