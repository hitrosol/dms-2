package modulekit

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseMigrationFilename(t *testing.T) {
	v, name, isUp, err := parseMigrationFilename("0001_init.up.sql")
	require.NoError(t, err)
	assert.Equal(t, 1, v)
	assert.Equal(t, "init", name)
	assert.True(t, isUp)

	v, name, isUp, err = parseMigrationFilename("0042_add_must_change_password.down.sql")
	require.NoError(t, err)
	assert.Equal(t, 42, v)
	assert.Equal(t, "add_must_change_password", name)
	assert.False(t, isUp)

	_, _, _, err = parseMigrationFilename("garbage.sql")
	assert.Error(t, err)
}

func TestListPendingMigrations(t *testing.T) {
	fsys := fstest.MapFS{
		"migrations/0001_init.up.sql":   {Data: []byte("CREATE TABLE x()")},
		"migrations/0001_init.down.sql": {Data: []byte("DROP TABLE x")},
		"migrations/0002_add.up.sql":    {Data: []byte("ALTER TABLE x ADD y INT")},
		"migrations/0002_add.down.sql":  {Data: []byte("ALTER TABLE x DROP y")},
	}
	pending, err := listPendingMigrations(fsys, 1) // already applied 0001
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, 2, pending[0].Version)
	assert.Equal(t, "add", pending[0].Name)
	assert.Equal(t, "ALTER TABLE x ADD y INT", string(pending[0].SQL))
}

func TestChecksum_Deterministic(t *testing.T) {
	a := checksum([]byte("hello"))
	b := checksum([]byte("hello"))
	c := checksum([]byte("world"))
	assert.Equal(t, a, b)
	assert.NotEqual(t, a, c)
	assert.Len(t, a, 64) // sha256 hex
}
