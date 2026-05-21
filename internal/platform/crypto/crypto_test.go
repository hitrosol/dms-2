package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashAndVerify_RoundTrip(t *testing.T) {
	hash, err := HashPassword("hunter2longenough")
	require.NoError(t, err)
	assert.NotEqual(t, "hunter2longenough", hash)
	assert.True(t, VerifyPassword(hash, "hunter2longenough"))
	assert.False(t, VerifyPassword(hash, "wrong"))
}

func TestRandomBytes_Length(t *testing.T) {
	b, err := RandomBytes(32)
	require.NoError(t, err)
	assert.Len(t, b, 32)
}

func TestRandomBase64URL_Length(t *testing.T) {
	s, err := RandomBase64URL(32)
	require.NoError(t, err)
	assert.NotEmpty(t, s)
	// base64url(32 bytes) without padding = 43 chars
	assert.Equal(t, 43, len(s))
}
