package document

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/modules/sp3/email"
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

// mentionApplier is the narrow subset of mention.Repository needed for
// document-source mention reconciliation. Uses plain string to avoid an import
// cycle (mention package imports document package for its docRepo interface).
type mentionApplier interface {
	Apply(ctx context.Context, docID int64, sourceType string, sourceID int64, users []int64, by *int64) (added, removed []int64, err error)
}

// emailEnqueuer is the narrow email outbox interface.
type emailEnqueuer interface {
	Enqueue(ctx context.Context, in email.EnqueueInput, docTitle string) error
}

// wsMembership reuses the workspace service shape.
type wsMembership interface {
	IsWorkspaceMember(ctx context.Context, workspaceID, userID int64) (bool, error)
}

type CollabHandler struct {
	svc      *Service
	sessions sessionRepo
	users    userRepo
	ws       wsMembership   // may be nil until T14 wires it
	mentions mentionApplier // may be nil until T14 wires it
	emails   emailEnqueuer  // may be nil until T14 wires it
}

// NewCollabHandler is unchanged signature for back-compat with current callers.
func NewCollabHandler(svc *Service, sessions sessionRepo, users userRepo) *CollabHandler {
	return &CollabHandler{svc: svc, sessions: sessions, users: users}
}

// SetMentionDeps wires the optional mention-related dependencies. Called from
// module.go after construction (T14). If any are nil, the /mentions endpoint
// returns 200 with no-op semantics (preserves contract during phased rollout).
func (h *CollabHandler) SetMentionDeps(ws wsMembership, mentions mentionApplier, emails emailEnqueuer) {
	h.ws, h.mentions, h.emails = ws, mentions, emails
}

func (h *CollabHandler) Mount(r chi.Router) {
	r.Post("/verify", h.verify)
	r.Post("/release", h.release)
	r.Post("/heartbeat", h.heartbeat)
	r.Post("/auto-snapshot", h.autoSnapshot)
	r.Post("/mentions", h.syncMentions)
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

type syncMentionsRequest struct {
	DocID            int64   `json:"doc_id"`
	UserIDs          []int64 `json:"user_ids"`
	LastEditorUserID *int64  `json:"last_editor_user_id"`
}

// syncMentions handles POST /api/_internal/collab/mentions. Sidecar posts the
// current set of user_ids found in the document body; Go reconciles against
// sp3_mention rows (source_type='document', source_id=document_id) and enqueues
// an email for each newly added user.
func (h *CollabHandler) syncMentions(w http.ResponseWriter, r *http.Request) {
	var req syncMentionsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid json"))
		return
	}
	if req.DocID <= 0 {
		apierror.Write(w, r, apierror.BadRequest("doc_id required"))
		return
	}
	// Phased rollout: until T14 wires the deps, return 200 with no work done.
	if h.ws == nil || h.mentions == nil || h.emails == nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"added": 0, "note": "mention deps not wired"})
		return
	}
	doc, err := h.svc.GetByID(r.Context(), req.DocID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("document"))
			return
		}
		apierror.Write(w, r, err)
		return
	}
	valid := make([]int64, 0, len(req.UserIDs))
	for _, uid := range req.UserIDs {
		ok, err := h.ws.IsWorkspaceMember(r.Context(), doc.WorkspaceID, uid)
		if err != nil || !ok {
			continue
		}
		valid = append(valid, uid)
	}
	added, _, err := h.mentions.Apply(r.Context(), req.DocID, "document", req.DocID, valid, req.LastEditorUserID)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	for _, uid := range added {
		if req.LastEditorUserID != nil && *req.LastEditorUserID == uid {
			continue
		}
		payload, _ := json.Marshal(map[string]any{
			"document_id":    req.DocID,
			"document_title": doc.Title,
			"mentions": []map[string]any{{
				"source_type":  "document",
				"snippet":      "",
				"mentioned_by": req.LastEditorUserID,
			}},
		})
		key := "mention:" + strconv.FormatInt(uid, 10) + ":" + strconv.FormatInt(req.DocID, 10)
		_ = h.emails.Enqueue(r.Context(), email.EnqueueInput{
			ToUserID:    uid,
			Subject:     "Anda di-mention di [" + doc.Title + "]",
			BodyText:    "Anda di-mention pada dokumen [" + doc.Title + "]. Buka /sp3/document/" + strconv.FormatInt(req.DocID, 10),
			Payload:     payload,
			Kind:        email.KindMention,
			CoalesceKey: &key,
		}, doc.Title)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"added": len(added)})
}
