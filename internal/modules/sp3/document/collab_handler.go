package document

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/shared/apierror"
)

// sessionRepo is the minimal subset of core/session repo this handler needs.
// Keeps the dependency narrow and easy to mock in tests.
type sessionRepo interface {
	Get(ctx context.Context, id []byte) (*session.Session, error)
}

// userRepo is the minimal subset of core/user repo this handler needs.
type userRepo interface {
	Get(ctx context.Context, id int64) (*user.User, error)
}

type CollabHandler struct {
	svc      *Service
	sessions sessionRepo
	users    userRepo
}

func NewCollabHandler(svc *Service, sessions sessionRepo, users userRepo) *CollabHandler {
	return &CollabHandler{svc: svc, sessions: sessions, users: users}
}

func (h *CollabHandler) Mount(r chi.Router) {
	r.Post("/verify", h.verify)
	r.Post("/release", h.release)
	r.Post("/heartbeat", h.heartbeat)
	r.Post("/auto-snapshot", h.autoSnapshot)
}

type verifyRequest struct {
	DocID    int64  `json:"doc_id"`
	Cookie   string `json:"cookie"`    // raw cookie header value as forwarded by Hocuspocus
	ClientID int64  `json:"client_id"`
}

func (h *CollabHandler) verify(w http.ResponseWriter, r *http.Request) {
	var in verifyRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	userID, displayName, err := h.resolveCookie(r.Context(), in.Cookie)
	if err != nil {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	out, err := h.svc.VerifyCollabConnection(r.Context(), in.DocID, userID, displayName)
	switch {
	case errors.Is(err, ErrNotFound):
		apierror.Write(w, r, apierror.NotFound("document"))
	case errors.Is(err, ErrForbidden):
		apierror.Write(w, r, apierror.Forbidden("not allowed"))
	case err != nil:
		apierror.Write(w, r, err)
	default:
		writeOK(w, http.StatusOK, out)
	}
}

// resolveCookie parses the raw Cookie header value (e.g. "sid=abc; other=x"),
// finds the "sid" cookie, decodes it, looks up the session, and returns the
// user_id + display name (username). Returns error if any step fails.
func (h *CollabHandler) resolveCookie(ctx context.Context, rawCookieHeader string) (int64, string, error) {
	// Build a throwaway http.Request to leverage net/http's cookie parser.
	req := &http.Request{Header: http.Header{"Cookie": []string{rawCookieHeader}}}
	c, err := req.Cookie("sid") // CookieName from auth package
	if err != nil || c.Value == "" {
		return 0, "", errors.New("no sid cookie")
	}
	sid, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return 0, "", err
	}
	sess, err := h.sessions.Get(ctx, sid)
	if err != nil {
		return 0, "", err
	}
	if !sess.IsActive(time.Now()) {
		return 0, "", errors.New("session inactive")
	}
	u, err := h.users.Get(ctx, sess.UserID)
	if err != nil {
		return 0, "", err
	}
	return u.ID, u.Username, nil
}

type releaseRequest struct {
	DocID  int64 `json:"doc_id"`
	UserID int64 `json:"user_id"`
}

func (h *CollabHandler) release(w http.ResponseWriter, r *http.Request) {
	var in releaseRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	if err := h.svc.ReleaseCollabEditor(r.Context(), in.DocID, in.UserID); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type heartbeatRequest struct {
	Sessions map[int64]map[int64]int `json:"sessions"`
}

type autoSnapshotRequest struct {
	DocID  int64 `json:"doc_id"`
	UserID int64 `json:"user_id"`
}

func (h *CollabHandler) autoSnapshot(w http.ResponseWriter, r *http.Request) {
	var in autoSnapshotRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	if _, err := h.svc.CreateAutoSnapshot(r.Context(), in.DocID, in.UserID); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *CollabHandler) heartbeat(w http.ResponseWriter, r *http.Request) {
	var in heartbeatRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	if err := h.svc.ReconcileEditorSessions(r.Context(), in.Sessions); err != nil {
		apierror.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
