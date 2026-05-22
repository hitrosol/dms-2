//go:build integration

package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/platform/testdb"
	mw "dms-2/internal/platform/httpserver/middleware"
)

func TestSetUserContextVar_SetsSessionVar(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'T') RETURNING id`).Scan(&pid))
	var uid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash) VALUES ($1, 't', 'h') RETURNING id`, pid).Scan(&uid))

	var observed int64
	handler := mw.SetUserContextVar(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, ok := mw.ConnFromContext(r.Context())
		require.True(t, ok)
		_ = conn.QueryRow(r.Context(),
			`SELECT NULLIF(current_setting('app.current_user_id', true), '')::BIGINT`).Scan(&observed)
	}))

	r := httptest.NewRequest("GET", "/", nil)
	r = r.WithContext(auth.WithUser(r.Context(), uid))
	handler.ServeHTTP(httptest.NewRecorder(), r)

	assert.Equal(t, uid, observed)
}

func TestSetUserContextVar_AnonymousPassthrough(t *testing.T) {
	pool := testdb.New(t)

	called := false
	handler := mw.SetUserContextVar(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, ok := mw.ConnFromContext(r.Context())
		assert.False(t, ok)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	assert.True(t, called)
}
