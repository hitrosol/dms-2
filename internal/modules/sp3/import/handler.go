package sp3import

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/shared/apierror"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// MountWorkspaceScoped mounts /import under /sp3/workspace/{id}.
func (h *Handler) MountWorkspaceScoped(r chi.Router) {
	r.Route("/import", func(rr chi.Router) {
		rr.Post("/", h.upload)
		rr.Get("/", h.list)
		rr.Get("/{docID}", h.get)
		rr.Post("/{docID}/retry", h.retry)
	})
}

// MountDocScoped mounts /import/{docID}/file under /sp3.
func (h *Handler) MountDocScoped(r chi.Router) {
	r.Get("/import/{docID}/file", h.serveFile)
}

type uploadResponse struct {
	Data []map[string]any `json:"data"`
}

type metadataItem struct {
	Filename             string `json:"filename"`
	Title                string `json:"title"`
	Type                 string `json:"type"`
	RequestedFinalStatus string `json:"requested_final_status"`
}

func wsIDFromURL(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
}
func docIDFromURL(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "docID"), 10, 64)
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	wsID, err := wsIDFromURL(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid workspace id"))
		return
	}

	if err := r.ParseMultipartForm(100 << 20); err != nil {
		apierror.Write(w, r, apierror.BadRequest("parse multipart: "+err.Error()))
		return
	}

	mdRaw := r.FormValue("metadata")
	if mdRaw == "" {
		apierror.Write(w, r, apierror.BadRequest("metadata field required"))
		return
	}
	var meta []metadataItem
	if err := json.Unmarshal([]byte(mdRaw), &meta); err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid metadata json: "+err.Error()))
		return
	}

	files := r.MultipartForm.File["files"]
	if len(files) != len(meta) {
		apierror.Write(w, r, apierror.BadRequest("files vs metadata count mismatch"))
		return
	}

	results := make([]map[string]any, 0, len(files))
	for i, fhead := range files {
		f, err := fhead.Open()
		if err != nil {
			results = append(results, map[string]any{"filename": fhead.Filename, "error": err.Error()})
			continue
		}
		content, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			results = append(results, map[string]any{"filename": fhead.Filename, "error": err.Error()})
			continue
		}
		m := meta[i]
		row, err := h.svc.CreateImport(r.Context(), CreateImportInput{
			WorkspaceID:          wsID,
			UserID:               uid,
			Title:                m.Title,
			Type:                 m.Type,
			RequestedFinalStatus: m.RequestedFinalStatus,
			Filename:             fhead.Filename,
			Content:              content,
		})
		if err != nil {
			results = append(results, map[string]any{
				"filename": fhead.Filename, "error": err.Error(),
			})
			continue
		}
		results = append(results, map[string]any{
			"filename":    fhead.Filename,
			"document_id": row.DocumentID,
			"ocr_status":  row.OCRStatus,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(uploadResponse{Data: results})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	wsID, err := wsIDFromURL(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid ws id"))
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rows, err := h.svc.Repo().ListForWorkspace(r.Context(), wsID, limit)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": rows})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDFromURL(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid doc id"))
		return
	}
	row, err := h.svc.Repo().Get(r.Context(), docID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("import"))
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": row})
}

func (h *Handler) retry(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		apierror.Write(w, r, apierror.Unauthenticated())
		return
	}
	wsID, err := wsIDFromURL(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid ws id"))
		return
	}
	docID, err := docIDFromURL(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid doc id"))
		return
	}
	if err := h.svc.Retry(r.Context(), wsID, uid, docID); err != nil {
		if errors.Is(err, ErrForbidden) {
			apierror.Write(w, r, apierror.Forbidden("not allowed"))
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request) {
	docID, err := docIDFromURL(r)
	if err != nil {
		apierror.Write(w, r, apierror.BadRequest("invalid doc id"))
		return
	}
	data, err := h.svc.ServeFile(r.Context(), docID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			apierror.Write(w, r, apierror.NotFound("import"))
			return
		}
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Write(data)
}
