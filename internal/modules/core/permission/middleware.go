package permission

import (
	"net/http"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

func Require(checker *Checker, code string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid, ok := auth.UserIDFromContext(r.Context())
			if !ok {
				apierror.Write(w, r, apierror.Unauthenticated())
				return
			}
			if !checker.HasPermission(r.Context(), uid, code) {
				apierror.Write(w, r, apierror.Forbidden(code))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
