package modulekit_test

import (
	"context"
	"io/fs"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/platform/modulekit"
)

type fakeMod struct {
	name string
}

func (f *fakeMod) Name() string                          { return f.name }
func (f *fakeMod) Version() string                       { return "1.0.0" }
func (f *fakeMod) DependsOn() []string                   { return nil }
func (f *fakeMod) Migrations() fs.FS                     { return nil }
func (f *fakeMod) Permissions() []modulekit.Permission   { return nil }
func (f *fakeMod) MenuItems() []modulekit.MenuItem       { return nil }
func (f *fakeMod) Settings() []modulekit.SettingDefault  { return nil }
func (f *fakeMod) Boot(ctx context.Context, _ modulekit.Deps) error {
	return nil
}
func (f *fakeMod) MountRoutes(_ chi.Router) {}

type fakeRoleMod struct {
	*fakeMod
	roles    []modulekit.RoleSpec
	attached map[int64][]string
}

func (f *fakeRoleMod) Roles() []modulekit.RoleSpec { return f.roles }
func (f *fakeRoleMod) RolesForPartner(_ context.Context, id int64) ([]string, error) {
	return f.attached[id], nil
}

func TestCollectRoleProviders_FiltersByInterface(t *testing.T) {
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(&fakeMod{name: "plain"}))
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "hris"},
		roles: []modulekit.RoleSpec{
			{Code: "hris.employee", Label: "Karyawan"},
		},
	}))

	entries := reg.CollectRoleProviders()
	require.Len(t, entries, 1)
	assert.Equal(t, "hris", entries[0].Module.Name())
	assert.Contains(t, entries[0].Specs, "hris.employee")
}

func TestCollectRoleProviders_Empty(t *testing.T) {
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(&fakeMod{name: "plain"}))
	assert.Empty(t, reg.CollectRoleProviders())
}
