package user

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mountHandler(t *testing.T) (chi.Router, *fakeRepo) {
	repo := newFakeRepo()
	h := NewHandler(NewService(repo))
	r := chi.NewRouter()
	h.Mount(r)
	return r, repo
}

func TestUserHandler_Create(t *testing.T) {
	r, _ := mountHandler(t)
	body, _ := json.Marshal(CreateInput{PartnerID: 1, Username: "andi", Password: "longenoughpw"})
	req := httptest.NewRequest("POST", "/users", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusCreated, rec.Code)

	var resp struct{ Data PublicView }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "andi", resp.Data.Username)
}

func TestUserHandler_Create_DuplicateReturns409(t *testing.T) {
	r, repo := mountHandler(t)
	_, _ = repo.Create(context.Background(), 1, "andi", "h")
	body, _ := json.Marshal(CreateInput{PartnerID: 1, Username: "andi", Password: "longenoughpw"})
	req := httptest.NewRequest("POST", "/users", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)
}
