package partner_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/modules/core/partner"
	"dms-2/internal/platform/modulekit"
)

type fakeMod struct{ name string }

func (f *fakeMod) Name() string                                              { return f.name }
func (f *fakeMod) Version() string                                           { return "1.0.0" }
func (f *fakeMod) DependsOn() []string                                       { return nil }
func (f *fakeMod) Migrations() fs.FS                                         { return nil }
func (f *fakeMod) Permissions() []modulekit.Permission                       { return nil }
func (f *fakeMod) MenuItems() []modulekit.MenuItem                           { return nil }
func (f *fakeMod) Settings() []modulekit.SettingDefault                      { return nil }
func (f *fakeMod) Boot(_ context.Context, _ modulekit.Deps) error            { return nil }
func (f *fakeMod) MountRoutes(_ chi.Router)                                  {}

type fakeRoleMod struct {
	*fakeMod
	roles    []modulekit.RoleSpec
	attached map[int64][]string
	err      error
}

func (f *fakeRoleMod) Roles() []modulekit.RoleSpec { return f.roles }
func (f *fakeRoleMod) RolesForPartner(_ context.Context, id int64) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.attached[id], nil
}

func TestAttachedRoles_MergesAcrossModules(t *testing.T) {
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "erp"},
		roles:   []modulekit.RoleSpec{{Code: "erp.customer", Label: "Customer", ProfileURL: "/erp/customer/{partner_id}"}},
		attached: map[int64][]string{42: {"erp.customer"}},
	}))
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "rme"},
		roles:   []modulekit.RoleSpec{{Code: "rme.patient", Label: "Pasien", ProfileURL: "/rme/patient/{partner_id}"}},
		attached: map[int64][]string{42: {"rme.patient"}},
	}))

	rs := partner.NewRoleService(reg)
	out, err := rs.AttachedRoles(context.Background(), 42)
	require.NoError(t, err)
	require.Len(t, out, 2)
	for _, r := range out {
		assert.Contains(t, r.ProfileURL, "/42")
	}
}

func TestAttachedRoles_SkipsBrokenModule(t *testing.T) {
	reg := modulekit.NewRegistry()
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "broken"},
		roles:   []modulekit.RoleSpec{{Code: "x", Label: "X"}},
		err:     errors.New("boom"),
	}))
	require.NoError(t, reg.Register(&fakeRoleMod{
		fakeMod: &fakeMod{name: "ok"},
		roles:   []modulekit.RoleSpec{{Code: "ok.r", Label: "OK"}},
		attached: map[int64][]string{1: {"ok.r"}},
	}))

	rs := partner.NewRoleService(reg)
	out, err := rs.AttachedRoles(context.Background(), 1)
	require.NoError(t, err)
	require.Len(t, out, 1)
	assert.Equal(t, "ok.r", out[0].Code)
}

func TestAttachedRoles_Empty(t *testing.T) {
	rs := partner.NewRoleService(modulekit.NewRegistry())
	out, err := rs.AttachedRoles(context.Background(), 1)
	require.NoError(t, err)
	assert.Empty(t, out)
}
