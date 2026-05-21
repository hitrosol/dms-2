package modulekit

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeMod struct {
	name string
	deps []string
}

func (f *fakeMod) Name() string                            { return f.name }
func (f *fakeMod) Version() string                         { return "0.1.0" }
func (f *fakeMod) DependsOn() []string                     { return f.deps }
func (f *fakeMod) Migrations() fs.FS                       { return fstest.MapFS{} }
func (f *fakeMod) Permissions() []Permission               { return nil }
func (f *fakeMod) MenuItems() []MenuItem                   { return nil }
func (f *fakeMod) Settings() []SettingDefault              { return nil }
func (f *fakeMod) Boot(_ context.Context, _ Deps) error    { return nil }
func (f *fakeMod) MountRoutes(_ chi.Router)                {}

func TestRegistry_RegisterAndAll(t *testing.T) {
	reg := NewRegistry()
	a := &fakeMod{name: "a"}
	b := &fakeMod{name: "b"}
	require.NoError(t, reg.Register(a))
	require.NoError(t, reg.Register(b))
	all := reg.All()
	assert.Len(t, all, 2)
}

func TestRegistry_RejectsDuplicate(t *testing.T) {
	reg := NewRegistry()
	require.NoError(t, reg.Register(&fakeMod{name: "core"}))
	err := reg.Register(&fakeMod{name: "core"})
	assert.ErrorIs(t, err, ErrDuplicateModule)
}

func TestRegistry_GetByName(t *testing.T) {
	reg := NewRegistry()
	m := &fakeMod{name: "core"}
	_ = reg.Register(m)
	got, ok := reg.Get("core")
	assert.True(t, ok)
	assert.Equal(t, m, got)
}
