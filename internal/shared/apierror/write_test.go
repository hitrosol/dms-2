package apierror

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrite_APIError(t *testing.T) {
	rr := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	Write(rr, r, NotFound("user"))

	assert.Equal(t, 404, rr.Code)
	var body map[string]map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "NOT_FOUND", body["error"]["code"])
	assert.Equal(t, "user not found", body["error"]["message"])
}

func TestWrite_GenericError_Returns500(t *testing.T) {
	rr := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	Write(rr, r, errors.New("boom"))

	assert.Equal(t, 500, rr.Code)
	var body map[string]map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "INTERNAL_ERROR", body["error"]["code"])
}

func TestWrite_IncludesTraceID(t *testing.T) {
	rr := httptest.NewRecorder()
	ctx := context.WithValue(context.Background(), traceIDKey{}, "trace-xyz")
	r := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	Write(rr, r, NotFound("foo"))
	assert.Contains(t, rr.Body.String(), `"trace_id":"trace-xyz"`)
}
