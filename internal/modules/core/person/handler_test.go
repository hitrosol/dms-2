package person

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

func newHandlerWithRepo(t *testing.T) (chi.Router, *fakeRepo) {
	repo := newFakeRepo()
	svc := NewService(repo)
	h := NewHandler(svc)
	r := chi.NewRouter()
	h.Mount(r)
	return r, repo
}

func TestHandler_Create_Success(t *testing.T) {
	r, _ := newHandlerWithRepo(t)
	body, _ := json.Marshal(CreateInput{FullName: "Andi", Email: "andi@x.com"})
	req := httptest.NewRequest("POST", "/persons", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusCreated, rec.Code)
	var resp struct {
		Data Person `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "andi@x.com", resp.Data.Email)
}

func TestHandler_Create_ValidationError(t *testing.T) {
	r, _ := newHandlerWithRepo(t)
	body, _ := json.Marshal(CreateInput{FullName: "x", Email: "not-email"})
	req := httptest.NewRequest("POST", "/persons", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestHandler_Get_NotFound(t *testing.T) {
	r, _ := newHandlerWithRepo(t)
	req := httptest.NewRequest("GET", "/persons/99", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandler_List_ReturnsMeta(t *testing.T) {
	r, repo := newHandlerWithRepo(t)
	_, _ = repo.Create(context.Background(), CreateInput{FullName: "A", Email: "a@x.com"})
	_, _ = repo.Create(context.Background(), CreateInput{FullName: "B", Email: "b@x.com"})

	req := httptest.NewRequest("GET", "/persons?page=1&page_size=10", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, 200, rec.Code)
	var resp struct {
		Data []Person       `json:"data"`
		Meta map[string]int `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, 2, resp.Meta["total"])
}
