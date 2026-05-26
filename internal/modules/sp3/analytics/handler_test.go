package analytics

import (
	"context"
	"errors"
	"testing"
)

type stubAz struct {
	roles   map[[2]int64][]string
	adminWs map[int64][]int64
}

func (s stubAz) HasAnyRole(ctx context.Context, ws, uid int64, roles []string) (bool, error) {
	user := s.roles[[2]int64{ws, uid}]
	for _, r := range roles {
		for _, ur := range user {
			if r == ur {
				return true, nil
			}
		}
	}
	return false, nil
}

func (s stubAz) AdminWorkspaces(ctx context.Context, uid int64) ([]int64, error) {
	return s.adminWs[uid], nil
}

func TestAuthorize_WsFilter_DrafterPasses(t *testing.T) {
	az := stubAz{roles: map[[2]int64][]string{{7, 100}: {"drafter"}}}
	wsID := int64(7)
	out, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, WorkspaceID: &wsID})
	if err != nil {
		t.Fatalf("want pass, got %v", err)
	}
	if len(out.WorkspaceIDs) != 1 || out.WorkspaceIDs[0] != 7 {
		t.Fatalf("want [7], got %v", out.WorkspaceIDs)
	}
	if out.IncludePerWorkspace {
		t.Fatal("per-workspace should be false on workspace surface")
	}
}

func TestAuthorize_WsFilter_UserBiasaForbidden(t *testing.T) {
	az := stubAz{roles: map[[2]int64][]string{{7, 100}: {"user"}}}
	wsID := int64(7)
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, WorkspaceID: &wsID})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
}

func TestAuthorize_Global_AdminSp3_NarrowsToAdminWs(t *testing.T) {
	az := stubAz{adminWs: map[int64][]int64{100: {1, 2, 3}}}
	out, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if err != nil {
		t.Fatalf("want pass, got %v", err)
	}
	if len(out.WorkspaceIDs) != 3 {
		t.Fatalf("want 3 ws, got %v", out.WorkspaceIDs)
	}
	if !out.IncludePerWorkspace {
		t.Fatal("per-workspace should be true on global surface")
	}
}

func TestAuthorize_Global_NoRole_Forbidden(t *testing.T) {
	az := stubAz{}
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
}
