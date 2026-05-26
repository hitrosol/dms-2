package workspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/modules/sp3/numbering"
)

var (
	ErrInvalidRole          = errors.New("invalid role")
	ErrInvalidPrincipalType = errors.New("invalid principal_type")
	ErrUserNotMember        = errors.New("user is not a workspace member")
	ErrForbidden            = errors.New("workspace: forbidden")
)

var validRoles = map[string]bool{
	"drafter": true, "reviewer": true, "approver": true, "admin_sp3": true, "user": true,
}
var validPrincipalTypes = map[string]bool{
	"user": true, "team": true,
}

var slugRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

// AuditLogger emits audit events. Wired by module.go to audit.Service. May be nil.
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
	validate *validator.Validate
	auditLog AuditLogger
}

func NewService(repo *Repository, auditLog AuditLogger) *Service {
	v := validator.New(validator.WithRequiredStructEnabled())
	_ = v.RegisterValidation("alphanumdash", func(fl validator.FieldLevel) bool {
		return slugRE.MatchString(fl.Field().String())
	})
	return &Service{repo: repo, validate: v, auditLog: auditLog}
}

func (s *Service) emitAudit(ctx context.Context, e AuditEntry) {
	if s.auditLog == nil {
		return
	}
	if e.ErrorMessage == "" {
		e.Success = true
	}
	s.auditLog.Log(ctx, e)
}

func (s *Service) Create(ctx context.Context, in CreateInput) (*Workspace, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	if in.NumberingPattern != nil && *in.NumberingPattern != "" {
		if err := numbering.ValidatePattern(*in.NumberingPattern); err != nil {
			return nil, fmt.Errorf("validate: %w", err)
		}
	}
	ws, err := s.repo.Create(ctx, in)
	if err != nil {
		return nil, err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &ws.ID, Action: "workspace.create",
		TargetKind: "workspace", TargetID: &ws.ID,
		Metadata: map[string]any{"name": ws.Name, "slug": ws.Slug},
	})
	return ws, nil
}

func (s *Service) Get(ctx context.Context, id, userID int64) (*Workspace, error) {
	return s.repo.Get(ctx, id, userID)
}

func (s *Service) Update(ctx context.Context, id, userID int64, in UpdateInput) (*Workspace, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	if in.NumberingPattern != nil && *in.NumberingPattern != "" {
		if err := numbering.ValidatePattern(*in.NumberingPattern); err != nil {
			return nil, fmt.Errorf("validate: %w", err)
		}
	}
	prev, err := s.repo.Get(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	updated, err := s.repo.Update(ctx, id, userID, in)
	if err != nil {
		return nil, err
	}

	changed := []string{}
	oldFields := map[string]any{}
	newFields := map[string]any{}
	if in.Name != nil && *in.Name != prev.Name {
		changed = append(changed, "name")
		oldFields["name"] = prev.Name
		newFields["name"] = *in.Name
	}
	if in.Description != nil {
		var prevDesc string
		if prev.Description != nil {
			prevDesc = *prev.Description
		}
		if *in.Description != prevDesc {
			changed = append(changed, "description")
			oldFields["description"] = prev.Description
			newFields["description"] = *in.Description
		}
	}
	if in.NumberingPattern != nil && *in.NumberingPattern != prev.NumberingPattern {
		changed = append(changed, "numbering_pattern")
		oldFields["numbering_pattern"] = prev.NumberingPattern
		newFields["numbering_pattern"] = *in.NumberingPattern
	}
	if in.DeptCode != nil {
		var prevDept string
		if prev.DeptCode != nil {
			prevDept = *prev.DeptCode
		}
		if *in.DeptCode != prevDept {
			changed = append(changed, "dept_code")
			oldFields["dept_code"] = prev.DeptCode
			newFields["dept_code"] = *in.DeptCode
		}
	}
	if len(changed) > 0 {
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &id, Action: "workspace.update",
			TargetKind: "workspace", TargetID: &id,
			Metadata: map[string]any{"changed": changed, "old": oldFields, "new": newFields},
		})
	}
	return updated, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &id, Action: "workspace.delete",
		TargetKind: "workspace", TargetID: &id,
	})
	return nil
}

func (s *Service) ListForUser(ctx context.Context, userID int64) ([]*Workspace, error) {
	return s.repo.ListForUser(ctx, userID)
}

// AddFavorite returns ErrNotFound if the workspace doesn't exist; otherwise
// the favorite row is upserted (no-op if already favorited).
func (s *Service) AddFavorite(ctx context.Context, workspaceID, userID int64) error {
	exists, err := s.repo.WorkspaceExists(ctx, workspaceID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return s.repo.AddFavorite(ctx, workspaceID, userID)
}

// RemoveFavorite returns ErrNotFound if the workspace doesn't exist; otherwise
// the favorite row is deleted (no-op if not present).
func (s *Service) RemoveFavorite(ctx context.Context, workspaceID, userID int64) error {
	exists, err := s.repo.WorkspaceExists(ctx, workspaceID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return s.repo.RemoveFavorite(ctx, workspaceID, userID)
}

// --- Members ---

func (s *Service) AddMember(ctx context.Context, workspaceID, userID int64) error {
	if err := s.repo.AddMember(ctx, workspaceID, userID); err != nil {
		return err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &workspaceID, Action: "workspace.member.add",
		TargetKind: "member", TargetID: &userID,
		Metadata: map[string]any{"user_id": userID},
	})
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, workspaceID, userID int64) error {
	if err := s.repo.RemoveMember(ctx, workspaceID, userID); err != nil {
		return err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &workspaceID, Action: "workspace.member.remove",
		TargetKind: "member", TargetID: &userID,
		Metadata: map[string]any{"user_id": userID},
	})
	return nil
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
	if principalType == "user" {
		ok, err := s.repo.IsMember(ctx, workspaceID, principalID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrUserNotMember
		}
	}
	assignment, err := s.repo.GrantRole(ctx, workspaceID, role, principalType, principalID)
	if err != nil {
		return nil, err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &workspaceID, Action: "workspace.role.grant",
		TargetKind: "role", TargetID: &assignment.ID,
		Metadata: map[string]any{
			"role": role, "principal_type": principalType, "principal_id": principalID,
		},
	})
	return assignment, nil
}

func (s *Service) RevokeRole(ctx context.Context, id int64) error {
	if err := s.repo.RevokeRole(ctx, id); err != nil {
		return err
	}
	s.emitAudit(ctx, AuditEntry{
		Action:     "workspace.role.revoke",
		TargetKind: "role", TargetID: &id,
	})
	return nil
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

// WorkspaceExists exposes the repository's existence check for cross-module
// callers (used by document.Service to distinguish 404-workspace from 403).
func (s *Service) WorkspaceExists(ctx context.Context, id int64) (bool, error) {
	return s.repo.WorkspaceExists(ctx, id)
}

// ListMentionable returns workspace members for the @mention picker. Caller
// must be a member of the workspace. The caller is excluded from results (you
// don't @mention yourself). Returns ErrForbidden if caller is not a member.
func (s *Service) ListMentionable(ctx context.Context, workspaceID, callerUserID int64, q string) ([]MentionableMember, error) {
	isMember, err := s.repo.IsMember(ctx, workspaceID, callerUserID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, ErrForbidden
	}
	return s.repo.ListMentionableMembers(ctx, workspaceID, q, callerUserID, 8)
}

// IsWorkspaceMember is a thin wrapper for callers (like comment service /
// collab handler) that need to validate a mention target without resolving
// the full role set.
func (s *Service) IsWorkspaceMember(ctx context.Context, workspaceID, userID int64) (bool, error) {
	return s.repo.IsMember(ctx, workspaceID, userID)
}

// ResolveRoleMembers returns distinct user_ids holding `role` in workspace.
// Thin wrapper over Repository.ListRoleMembers — caller is trusted (internal
// recipient resolution), no auth gate.
func (s *Service) ResolveRoleMembers(ctx context.Context, workspaceID int64, role string) ([]int64, error) {
	return s.repo.ListRoleMembers(ctx, workspaceID, role)
}
