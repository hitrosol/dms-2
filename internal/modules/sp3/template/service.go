package template

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Authorizer abstracts the workspace-permission check so the template package
// stays decoupled from the workspace package. Implementations should return
// true when `userID` has at least drafter-level access to `workspaceID`.
type Authorizer interface {
	CanWrite(ctx context.Context, userID, workspaceID int64) (bool, error)
	CanRead(ctx context.Context, userID, workspaceID int64) (bool, error)
}

// AuditLogger emits audit events. Wired by module.go. May be nil.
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
	auth     Authorizer
	auditLog AuditLogger
}

func NewService(repo *Repository, auth Authorizer, auditLog AuditLogger) *Service {
	return &Service{repo: repo, auth: auth, auditLog: auditLog}
}

// validateBody enforces that body_json is a valid JSON object with "type":"doc"
// at the root — the minimum TipTap doc shape. Empty bodies are rejected.
func validateBody(body json.RawMessage) error {
	if len(body) == 0 {
		return fmt.Errorf("%w: body_json is empty", ErrInvalidInput)
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return fmt.Errorf("%w: body_json is not a JSON object: %v", ErrInvalidInput, err)
	}
	t, ok := obj["type"].(string)
	if !ok || t != "doc" {
		return fmt.Errorf("%w: body_json root.type must be \"doc\"", ErrInvalidInput)
	}
	return nil
}

func validateName(name string) error {
	n := strings.TrimSpace(name)
	if n == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if len(n) > 200 {
		return fmt.Errorf("%w: name max 200 chars", ErrInvalidInput)
	}
	return nil
}

func validateType(typ string) error {
	switch typ {
	case "kebijakan", "sop", "juknis":
		return nil
	}
	return fmt.Errorf("%w: type must be kebijakan|sop|juknis", ErrInvalidInput)
}

func (s *Service) List(ctx context.Context, userID, workspaceID int64, typeFilter *string) ([]Template, error) {
	ok, err := s.auth.CanRead(ctx, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}
	if typeFilter != nil {
		if err := validateType(*typeFilter); err != nil {
			return nil, err
		}
	}
	return s.repo.ListForWorkspace(ctx, workspaceID, typeFilter)
}

func (s *Service) Get(ctx context.Context, userID, workspaceID, id int64) (*Template, error) {
	ok, err := s.auth.CanRead(ctx, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}
	tpl, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	// System templates are visible from any workspace; workspace templates
	// must belong to the requesting workspace.
	if tpl.WorkspaceID != nil && *tpl.WorkspaceID != workspaceID {
		return nil, ErrNotFound
	}
	return tpl, nil
}

func (s *Service) Create(ctx context.Context, userID, workspaceID int64, in CreateInput) (*Template, error) {
	ok, err := s.auth.CanWrite(ctx, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}
	if err := validateName(in.Name); err != nil {
		return nil, err
	}
	if err := validateType(in.Type); err != nil {
		return nil, err
	}
	if err := validateBody(in.BodyJSON); err != nil {
		return nil, err
	}
	tpl, err := s.repo.Create(ctx, &workspaceID, userID, in)
	if err != nil {
		return nil, err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &workspaceID, Action: "template.create",
		TargetKind: "template", TargetID: &tpl.ID,
		Metadata: map[string]any{"name": tpl.Name, "type": tpl.Type},
	})
	return tpl, nil
}

func (s *Service) Update(ctx context.Context, userID, workspaceID, id int64, in UpdateInput) (*Template, error) {
	ok, err := s.auth.CanWrite(ctx, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}
	existing, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing.WorkspaceID == nil {
		return nil, ErrSystemImmutable
	}
	if *existing.WorkspaceID != workspaceID {
		return nil, ErrNotFound
	}
	if in.Name != nil {
		if err := validateName(*in.Name); err != nil {
			return nil, err
		}
	}
	if in.Type != nil {
		if err := validateType(*in.Type); err != nil {
			return nil, err
		}
	}
	if in.BodyJSON != nil {
		if err := validateBody(*in.BodyJSON); err != nil {
			return nil, err
		}
	}
	updated, err := s.repo.Update(ctx, id, in)
	if err != nil {
		return nil, err
	}
	changed := []string{}
	oldFields := map[string]any{}
	newFields := map[string]any{}
	if in.Name != nil && *in.Name != existing.Name {
		changed = append(changed, "name")
		oldFields["name"] = existing.Name
		newFields["name"] = *in.Name
	}
	if in.Type != nil && *in.Type != existing.Type {
		changed = append(changed, "type")
		oldFields["type"] = existing.Type
		newFields["type"] = *in.Type
	}
	if in.BodyJSON != nil {
		changed = append(changed, "body_json")
	}
	if len(changed) > 0 {
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &workspaceID, Action: "template.update",
			TargetKind: "template", TargetID: &id,
			Metadata: map[string]any{"changed": changed, "old": oldFields, "new": newFields},
		})
	}
	return updated, nil
}

func (s *Service) Delete(ctx context.Context, userID, workspaceID, id int64) error {
	ok, err := s.auth.CanWrite(ctx, userID, workspaceID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	existing, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if existing.WorkspaceID == nil {
		return ErrSystemImmutable
	}
	if *existing.WorkspaceID != workspaceID {
		return ErrNotFound
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &workspaceID, Action: "template.delete",
		TargetKind: "template", TargetID: &id,
	})
	return nil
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
