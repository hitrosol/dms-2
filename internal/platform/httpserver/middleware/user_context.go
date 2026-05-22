package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/core/auth"
)

type connCtxKey struct{}

func WithConn(ctx context.Context, conn *pgxpool.Conn) context.Context {
	return context.WithValue(ctx, connCtxKey{}, conn)
}

func ConnFromContext(ctx context.Context) (*pgxpool.Conn, bool) {
	c, ok := ctx.Value(connCtxKey{}).(*pgxpool.Conn)
	return c, ok
}

// SetUserContextVar acquires a pool conn after auth, sets app.current_user_id
// session var on it, stores it in request context. Conn released when handler
// returns. For anonymous requests, passthrough.
func SetUserContextVar(db *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid, ok := auth.UserIDFromContext(r.Context())
			if !ok || uid == 0 {
				next.ServeHTTP(w, r)
				return
			}
			conn, err := db.Acquire(r.Context())
			if err != nil {
				slog.WarnContext(r.Context(), "audit: failed to acquire conn", "err", err)
				next.ServeHTTP(w, r)
				return
			}
			defer conn.Release()
			if _, err := conn.Exec(r.Context(),
				"SELECT set_config('app.current_user_id', $1, false)",
				strconv.FormatInt(uid, 10)); err != nil {
				slog.WarnContext(r.Context(), "audit: failed set session var", "err", err)
			}
			r = r.WithContext(WithConn(r.Context(), conn))
			next.ServeHTTP(w, r)
		})
	}
}
