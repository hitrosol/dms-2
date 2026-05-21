package log

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_JSONInProd(t *testing.T) {
	var buf bytes.Buffer
	l := NewWithWriter(&buf, "production")
	l.Info("hello", "key", "value")
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, "hello", got["msg"])
	assert.Equal(t, "value", got["key"])
}

func TestContextRequestID(t *testing.T) {
	ctx := WithRequestID(context.Background(), "req-123")
	assert.Equal(t, "req-123", RequestIDFromContext(ctx))
}

func TestContextUserID(t *testing.T) {
	ctx := WithUserID(context.Background(), int64(42))
	id, ok := UserIDFromContext(ctx)
	assert.True(t, ok)
	assert.Equal(t, int64(42), id)
}

func TestLogger_AutoIncludesRequestID(t *testing.T) {
	var buf bytes.Buffer
	l := NewWithWriter(&buf, "production")
	ctx := WithRequestID(context.Background(), "req-abc")
	l.InfoContext(ctx, "msg")
	assert.True(t, strings.Contains(buf.String(), "req-abc"))
}
