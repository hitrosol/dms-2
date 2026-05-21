package apierror

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

type traceIDKey struct{}

func WithTraceID(r *http.Request, id string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), traceIDKey{}, id))
}

func TraceIDFromContext(r *http.Request) string {
	if v, ok := r.Context().Value(traceIDKey{}).(string); ok {
		return v
	}
	return ""
}

// Write converts any error into the standard error envelope and writes it.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	var ae *APIError
	if !errors.As(err, &ae) {
		ae = Internal(err)
	}

	payload := map[string]any{
		"code":    ae.Code,
		"message": ae.Message,
	}
	if len(ae.Fields) > 0 {
		payload["fields"] = ae.Fields
	}
	if tid := TraceIDFromContext(r); tid != "" {
		payload["trace_id"] = tid
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(ae.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": payload})
}
