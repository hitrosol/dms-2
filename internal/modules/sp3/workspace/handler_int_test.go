//go:build integration

package workspace_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/auth"
	_ "dms-2/internal/modules/sp3" // register sp3 module so its migrations run
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

// seedUser inserts a fresh person partner + core_user and returns the
// user id. Workspace member rows FK into core_user, so we need real
// rows before the handler's bootstrap (AddMember + GrantRole) can run.
func seedUser(t *testing.T, pool *pgxpool.Pool, name, username string) int64 {
	t.Helper()
	ctx := context.Background()
	var partnerID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', $1) RETURNING id`, name,
	).Scan(&partnerID))
	var userID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1, $2, 'x', false) RETURNING id`, partnerID, username,
	).Scan(&userID))
	return userID
}

func itoa(i int64) string { return strconv.FormatInt(i, 10) }

func TestHandler_CreateAndGet(t *testing.T) {
	pool := testdb.New(t)
	uid := seedUser(t, pool, "Admin", "admin")

	repo := workspace.NewRepository(pool)
	svc := workspace.NewService(repo, nil)
	h := workspace.NewHandler(svc)

	r := chi.NewRouter()
	// Inject auth context (user_id = seeded user) using the same key the
	// production middleware uses, via auth.WithUser.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := auth.WithUser(req.Context(), uid)
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	})
	h.Mount(r)

	// --- Create ---
	body, _ := json.Marshal(workspace.CreateInput{Name: "T1", Slug: "t1"})
	req := httptest.NewRequest(http.MethodPost, "/workspace", bytes.NewReader(body))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Data workspace.Workspace `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	if resp.Data.ID == 0 {
		t.Fatal("workspace not created")
	}

	// --- Get ---
	req2 := httptest.NewRequest(http.MethodGet, "/workspace/"+itoa(resp.Data.ID), nil)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w2.Code)
	}

	// Creator should appear as a member and have admin_sp3 role auto-granted.
	listReq := httptest.NewRequest(http.MethodGet, "/workspace/"+itoa(resp.Data.ID)+"/member", nil)
	listW := httptest.NewRecorder()
	r.ServeHTTP(listW, listReq)
	if listW.Code != http.StatusOK {
		t.Fatalf("expected 200 listing members, got %d: %s", listW.Code, listW.Body.String())
	}
	var memResp struct {
		Data []workspace.Member `json:"data"`
	}
	require.NoError(t, json.Unmarshal(listW.Body.Bytes(), &memResp))
	if len(memResp.Data) != 1 || memResp.Data[0].UserID != uid {
		t.Fatalf("expected creator (uid=%d) to be sole member, got %+v", uid, memResp.Data)
	}

	roleReq := httptest.NewRequest(http.MethodGet, "/workspace/"+itoa(resp.Data.ID)+"/role/resolve/"+itoa(uid), nil)
	roleW := httptest.NewRecorder()
	r.ServeHTTP(roleW, roleReq)
	if roleW.Code != http.StatusOK {
		t.Fatalf("expected 200 resolving roles, got %d: %s", roleW.Code, roleW.Body.String())
	}
	var resolved struct {
		Data workspace.ResolvedRoles `json:"data"`
	}
	require.NoError(t, json.Unmarshal(roleW.Body.Bytes(), &resolved))
	gotAdmin := false
	for _, role := range resolved.Data.Roles {
		if role == "admin_sp3" {
			gotAdmin = true
		}
	}
	if !gotAdmin {
		t.Fatalf("expected creator to have admin_sp3 role, got %v", resolved.Data.Roles)
	}

	// --- Slug conflict -> 409 ---
	req3 := httptest.NewRequest(http.MethodPost, "/workspace", bytes.NewReader(body))
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d: %s", w3.Code, w3.Body.String())
	}

	// --- Bad input -> 400 ---
	bad, _ := json.Marshal(workspace.CreateInput{Name: "", Slug: "no-name"})
	req4 := httptest.NewRequest(http.MethodPost, "/workspace", bytes.NewReader(bad))
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)
	if w4.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid input, got %d: %s", w4.Code, w4.Body.String())
	}

	// --- Get missing -> 404 ---
	req5 := httptest.NewRequest(http.MethodGet, "/workspace/999999", nil)
	w5 := httptest.NewRecorder()
	r.ServeHTTP(w5, req5)
	if w5.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w5.Code)
	}
}

func TestHandler_GrantRole_invalidRoleReturns400(t *testing.T) {
	pool := testdb.New(t)
	uid := seedUser(t, pool, "Owner", "owner")

	repo := workspace.NewRepository(pool)
	svc := workspace.NewService(repo, nil)
	h := workspace.NewHandler(svc)

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := auth.WithUser(req.Context(), uid)
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	})
	h.Mount(r)

	// Create a workspace via the handler (also bootstraps uid as member).
	body, _ := json.Marshal(workspace.CreateInput{Name: "W", Slug: "w"})
	req := httptest.NewRequest(http.MethodPost, "/workspace", bytes.NewReader(body))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
	var resp struct {
		Data workspace.Workspace `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))

	// Bad role -> 400.
	bad, _ := json.Marshal(map[string]any{"role": "ghost", "principal_type": "user", "principal_id": uid})
	br := httptest.NewRequest(http.MethodPost, "/workspace/"+itoa(resp.Data.ID)+"/role", bytes.NewReader(bad))
	bw := httptest.NewRecorder()
	r.ServeHTTP(bw, br)
	if bw.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid role, got %d: %s", bw.Code, bw.Body.String())
	}
}
