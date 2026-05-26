package analytics

import (
	"context"
	"errors"
)

var ErrForbidden = errors.New("analytics: forbidden")

// Authorizer is the cross-package role check. Implemented in module.go.
type Authorizer interface {
	HasAnyRole(ctx context.Context, workspaceID, userID int64, roles []string) (bool, error)
	AdminWorkspaces(ctx context.Context, userID int64) ([]int64, error)
}

// QueryRequest is the inbound filter from the handler.
type QueryRequest struct {
	CallerID    int64
	WorkspaceID *int64
}

// AuthorizedScope returns the set of workspace_ids to filter by + whether
// per-workspace breakdown should be populated.
type AuthorizedScope struct {
	WorkspaceIDs        []int64
	IncludePerWorkspace bool
}

// Authorize applies the 3-rule gate from the spec:
//  1. workspace_id set → caller must have drafter+ in workspace → narrow to [workspace_id]
//  2. no workspace_id, caller admin_sp3 somewhere → narrow to AdminWorkspaces(caller)
//  3. anything else → ErrForbidden
func Authorize(ctx context.Context, az Authorizer, req QueryRequest) (AuthorizedScope, error) {
	if req.WorkspaceID != nil {
		ok, err := az.HasAnyRole(ctx, *req.WorkspaceID, req.CallerID,
			[]string{"drafter", "reviewer", "approver", "admin_sp3"})
		if err != nil {
			return AuthorizedScope{}, err
		}
		if !ok {
			return AuthorizedScope{}, ErrForbidden
		}
		return AuthorizedScope{WorkspaceIDs: []int64{*req.WorkspaceID}}, nil
	}
	adminWs, err := az.AdminWorkspaces(ctx, req.CallerID)
	if err != nil {
		return AuthorizedScope{}, err
	}
	if len(adminWs) == 0 {
		return AuthorizedScope{}, ErrForbidden
	}
	return AuthorizedScope{WorkspaceIDs: adminWs, IncludePerWorkspace: true}, nil
}
