package audit

import (
	"context"
	"fmt"
)

// Authorizer abstracts the cross-package role checks used by the audit
// handler. Implemented by an adapter in module.go that wraps
// workspace.Service + (future) core's superuser check.
type Authorizer interface {
	// IsSuperuser returns true if the user has core platform admin rights.
	IsSuperuser(ctx context.Context, userID int64) (bool, error)
	// IsWorkspaceMember returns true if userID belongs to the workspace.
	IsWorkspaceMember(ctx context.Context, workspaceID, userID int64) (bool, error)
	// HasAnyRole returns true if userID holds any of the named roles in workspace.
	HasAnyRole(ctx context.Context, workspaceID, userID int64, roles []string) (bool, error)
	// AdminWorkspaces lists workspace_ids where userID is admin_sp3.
	AdminWorkspaces(ctx context.Context, userID int64) ([]int64, error)
	// DocWorkspace looks up the workspace_id for a document.
	DocWorkspace(ctx context.Context, documentID int64) (int64, error)
}

// QueryRequest captures the inbound filter from the handler. Authorize
// returns the (possibly narrowed) ListParams the repo should run, or an error.
type QueryRequest struct {
	CallerID    int64
	WorkspaceID *int64
	DocumentID  *int64
	ActorUserID *int64
}

// Authorize implements the tiered gate from the spec (5 rules).
//
// Rule 1: document_id set → require workspace membership of doc.workspace_id.
// Rule 2: workspace_id set, no document_id → require drafter+ in that workspace.
// Rule 3: actor_user_id == caller and no scope → own activity, always allowed.
// Rule 4: no scope → superuser OR admin_sp3 somewhere → narrow to admin workspaces.
// Rule 5: everything else → ErrForbidden.
func Authorize(ctx context.Context, az Authorizer, req QueryRequest) (ListParams, error) {
	out := ListParams{
		WorkspaceID: req.WorkspaceID,
		DocumentID:  req.DocumentID,
		ActorUserID: req.ActorUserID,
	}

	if req.DocumentID != nil {
		wsID, err := az.DocWorkspace(ctx, *req.DocumentID)
		if err != nil {
			return ListParams{}, fmt.Errorf("doc lookup: %w", err)
		}
		ok, err := az.IsWorkspaceMember(ctx, wsID, req.CallerID)
		if err != nil {
			return ListParams{}, err
		}
		if !ok {
			return ListParams{}, ErrForbidden
		}
		return out, nil
	}

	if req.WorkspaceID != nil {
		ok, err := az.HasAnyRole(ctx, *req.WorkspaceID, req.CallerID,
			[]string{"drafter", "reviewer", "approver", "admin_sp3"})
		if err != nil {
			return ListParams{}, err
		}
		if !ok {
			return ListParams{}, ErrForbidden
		}
		return out, nil
	}

	if req.ActorUserID != nil && *req.ActorUserID == req.CallerID {
		return out, nil
	}

	if req.ActorUserID == nil {
		super, err := az.IsSuperuser(ctx, req.CallerID)
		if err != nil {
			return ListParams{}, err
		}
		if super {
			return out, nil
		}
		adminWs, err := az.AdminWorkspaces(ctx, req.CallerID)
		if err != nil {
			return ListParams{}, err
		}
		if len(adminWs) > 0 {
			out.WorkspaceIDs = adminWs
			return out, nil
		}
	}

	return ListParams{}, ErrForbidden
}
