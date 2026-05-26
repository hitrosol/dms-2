package audit

import (
	"context"
	"errors"
	"testing"
)

type stubAz struct {
	super    map[int64]bool
	wsMember map[[2]int64]bool
	roles    map[[2]int64][]string
	adminWs  map[int64][]int64
	docWs    map[int64]int64
}

func (s stubAz) IsSuperuser(ctx context.Context, uid int64) (bool, error) { return s.super[uid], nil }
func (s stubAz) IsWorkspaceMember(ctx context.Context, ws, uid int64) (bool, error) {
	return s.wsMember[[2]int64{ws, uid}], nil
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
func (s stubAz) DocWorkspace(ctx context.Context, doc int64) (int64, error) {
	if ws, ok := s.docWs[doc]; ok {
		return ws, nil
	}
	return 0, errors.New("doc not found")
}

func TestAuthorize_DocFilter_MemberPasses(t *testing.T) {
	az := stubAz{
		docWs:    map[int64]int64{42: 7},
		wsMember: map[[2]int64]bool{{7, 100}: true},
	}
	docID := int64(42)
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, DocumentID: &docID})
	if err != nil {
		t.Fatalf("want pass, got %v", err)
	}
}

func TestAuthorize_DocFilter_NonMemberForbidden(t *testing.T) {
	az := stubAz{docWs: map[int64]int64{42: 7}}
	docID := int64(42)
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, DocumentID: &docID})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
}

func TestAuthorize_WsFilter_DrafterPasses(t *testing.T) {
	az := stubAz{roles: map[[2]int64][]string{{7, 100}: {"drafter"}}}
	wsID := int64(7)
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, WorkspaceID: &wsID})
	if err != nil {
		t.Fatalf("want pass, got %v", err)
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

func TestAuthorize_OwnActivity_Passes(t *testing.T) {
	az := stubAz{}
	a := int64(100)
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100, ActorUserID: &a})
	if err != nil {
		t.Fatalf("want pass, got %v", err)
	}
}

func TestAuthorize_GlobalSuperuser_Unscoped(t *testing.T) {
	az := stubAz{super: map[int64]bool{100: true}}
	out, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if err != nil {
		t.Fatalf("want pass, got %v", err)
	}
	if len(out.WorkspaceIDs) != 0 {
		t.Fatalf("want unscoped, got %v", out.WorkspaceIDs)
	}
}

func TestAuthorize_GlobalAdminSp3_NarrowsToAdminWs(t *testing.T) {
	az := stubAz{adminWs: map[int64][]int64{100: {1, 2, 3}}}
	out, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if err != nil {
		t.Fatalf("want pass, got %v", err)
	}
	if len(out.WorkspaceIDs) != 3 {
		t.Fatalf("want 3 ws, got %v", out.WorkspaceIDs)
	}
}

func TestAuthorize_GlobalNoRole_Forbidden(t *testing.T) {
	az := stubAz{}
	_, err := Authorize(context.Background(), az, QueryRequest{CallerID: 100})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
}
