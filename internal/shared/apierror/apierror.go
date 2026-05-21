// Package apierror defines a standardized API error type that maps cleanly
// to HTTP responses.
package apierror

import (
	"fmt"
	"net/http"
)

type APIError struct {
	Status  int
	Code    string
	Message string
	Fields  map[string][]string
	Cause   error
}

func (e *APIError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *APIError) Unwrap() error { return e.Cause }

func BadRequest(msg string) *APIError {
	return &APIError{Status: http.StatusBadRequest, Code: "BAD_REQUEST", Message: msg}
}

func Unauthenticated() *APIError {
	return &APIError{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "authentication required"}
}

func Forbidden(perm string) *APIError {
	return &APIError{
		Status:  http.StatusForbidden,
		Code:    "FORBIDDEN",
		Message: fmt.Sprintf("permission denied: %s", perm),
	}
}

func NotFound(resource string) *APIError {
	return &APIError{
		Status:  http.StatusNotFound,
		Code:    "NOT_FOUND",
		Message: fmt.Sprintf("%s not found", resource),
	}
}

func Conflict(msg string) *APIError {
	return &APIError{Status: http.StatusConflict, Code: "CONFLICT", Message: msg}
}

func Validation(msg string, fields map[string][]string) *APIError {
	return &APIError{
		Status:  http.StatusUnprocessableEntity,
		Code:    "VALIDATION_FAILED",
		Message: msg,
		Fields:  fields,
	}
}

func Locked(msg string) *APIError {
	return &APIError{Status: http.StatusLocked, Code: "LOCKED", Message: msg}
}

func RateLimited() *APIError {
	return &APIError{Status: http.StatusTooManyRequests, Code: "RATE_LIMITED", Message: "too many requests"}
}

func Internal(cause error) *APIError {
	return &APIError{
		Status:  http.StatusInternalServerError,
		Code:    "INTERNAL_ERROR",
		Message: "internal error",
		Cause:   cause,
	}
}
