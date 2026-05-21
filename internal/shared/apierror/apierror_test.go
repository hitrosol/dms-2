package apierror

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNotFound(t *testing.T) {
	e := NotFound("user")
	assert.Equal(t, http.StatusNotFound, e.Status)
	assert.Equal(t, "NOT_FOUND", e.Code)
}

func TestForbidden(t *testing.T) {
	e := Forbidden("core.user.read")
	assert.Equal(t, http.StatusForbidden, e.Status)
	assert.Equal(t, "FORBIDDEN", e.Code)
	assert.Contains(t, e.Message, "core.user.read")
}

func TestValidation_FieldsExposed(t *testing.T) {
	fields := map[string][]string{"username": {"required"}}
	e := Validation("invalid", fields)
	assert.Equal(t, http.StatusUnprocessableEntity, e.Status)
	assert.Equal(t, "VALIDATION_FAILED", e.Code)
	assert.Equal(t, fields, e.Fields)
}

func TestUnwrap(t *testing.T) {
	cause := errors.New("boom")
	e := Internal(cause)
	assert.ErrorIs(t, e, cause)
}
