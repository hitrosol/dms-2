package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/shared/apierror"
)

const CookieName = "sid"

type Handler struct {
	svc          *Service
	cookieSecure bool
	cookieMaxAge int // seconds
}

func NewHandler(svc *Service, cookieSecure bool, cookieMaxAgeSec int) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure, cookieMaxAge: cookieMaxAgeSec}
}

func (h *Handler) Mount(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.Post("/login", h.login)
		r.Post("/logout", h.logout)
		r.Post("/change-password", h.changePassword)
		r.Get("/me", h.me)
	})
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponseData struct {
	UserID             int64 `json:"user_id"`
	MustChangePassword bool  `json:"must_change_password"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON"))
		return
	}
	ua := r.UserAgent()
	ip := clientIP(r)
	result, err := h.svc.Login(r.Context(), req.Username, req.Password, ua, ip)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCredentials):
			apierror.Write(w, r, apierror.Unauthenticated())
		case errors.Is(err, ErrLocked):
			apierror.Write(w, r, apierror.Locked("account locked"))
		default:
			slog.ErrorContext(r.Context(), "login internal error", "err", err)
			apierror.Write(w, r, apierror.Internal(err))
		}
		return
	}

	encoded := base64.RawURLEncoding.EncodeToString(result.SessionID)
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: encoded, Path: "/",
		HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode,
		MaxAge: h.cookieMaxAge,
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": loginResponseData{UserID: result.UserID, MustChangePassword: result.MustChangePassword},
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(CookieName)
	if err == nil && c.Value != "" {
		if sid, err := base64.RawURLEncoding.DecodeString(c.Value); err == nil {
			if sessions := h.svc.Sessions(); sessions != nil {
				_ = sessions.Revoke(r.Context(), sid)
			}
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

type changePasswordRequest struct {
	Current string `json:"current"`
	New     string `json:"new"`
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	uid, ok := UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	var req changePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid JSON"))
		return
	}
	if len(req.New) < 10 {
		apierror.Write(w, r, apierror.Validation("password too short", map[string][]string{"new": {"min 10 chars"}}))
		return
	}
	if err := h.svc.ChangePassword(r.Context(), uid, req.Current, req.New); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			apierror.Write(w, r, apierror.Unauthenticated())
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func clientIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return nil
	}
	return net.ParseIP(host)
}

// MaxAgeSeconds converts a time.Duration to integer seconds.
func MaxAgeSeconds(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int(d / time.Second)
}

type meResponseData struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	uid, ok := UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	u, err := h.svc.GetUser(r.Context(), uid)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": meResponseData{ID: u.ID, Username: u.Username},
	})
}
