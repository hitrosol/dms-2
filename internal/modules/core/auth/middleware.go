package auth

import (
	"context"
	"encoding/base64"
	"net/http"
	"time"

	"dms-2/internal/modules/core/session"
	"dms-2/internal/platform/log"
	"dms-2/internal/shared/apierror"
)

type ctxKey int

const (
	userIDKey ctxKey = iota
	sessionIDKey
)

func WithUser(ctx context.Context, userID int64) context.Context {
	ctx = context.WithValue(ctx, userIDKey, userID)
	return log.WithUserID(ctx, userID)
}

func UserIDFromContext(ctx context.Context) (int64, bool) {
	v, ok := ctx.Value(userIDKey).(int64)
	return v, ok
}

type SessionReaderRepoAPI interface {
	Get(ctx context.Context, id []byte) (*session.Session, error)
	TouchSeen(ctx context.Context, id []byte) error
}

// SessionReader populates the request context with user_id if a valid session
// cookie is present. It does NOT enforce authentication — that's RequireAuth's job.
func SessionReader(repo SessionReaderRepoAPI) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(CookieName)
			if err != nil || c.Value == "" {
				next.ServeHTTP(w, r)
				return
			}
			sid, err := base64.RawURLEncoding.DecodeString(c.Value)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			sess, err := repo.Get(r.Context(), sid)
			if err != nil || !sess.IsActive(time.Now()) {
				next.ServeHTTP(w, r)
				return
			}
			_ = repo.TouchSeen(r.Context(), sid)
			ctx := context.WithValue(r.Context(), sessionIDKey, sid)
			ctx = WithUser(ctx, sess.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAuth rejects unauthenticated requests with 401.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserIDFromContext(r.Context()); !ok {
			apierror.Write(w, r, apierror.Unauthenticated())
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SessionIDFromContext returns the session id (raw bytes) if a session
// reader middleware populated it.
func SessionIDFromContext(ctx context.Context) ([]byte, bool) {
	v, ok := ctx.Value(sessionIDKey).([]byte)
	return v, ok
}
