// Package sp3 implements the Sistem Pengelolaan Panduan Perusahaan module.
// SP3 manages company policy/SOP/technical-guide documents on top of the
// DMS-2 core platform. This file is the module entrypoint following the
// modulekit.Module contract.
package sp3

import (
	"context"
	"embed"
	"io/fs"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/sp3/team"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/modulekit"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type Module struct {
	deps modulekit.Deps

	wsSvc   *workspace.Service
	teamSvc *team.Service
}

func New() *Module { return &Module{} }

func (m *Module) Name() string        { return "sp3" }
func (m *Module) Version() string     { return "0.1.0" }
func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Migrations() fs.FS {
	sub, _ := fs.Sub(migrationsFS, ".")
	return sub
}

func (m *Module) Permissions() []modulekit.Permission  { return permissionCatalog }
func (m *Module) MenuItems() []modulekit.MenuItem      { return menuCatalog }
func (m *Module) Settings() []modulekit.SettingDefault { return settingsCatalog }

func (m *Module) Boot(ctx context.Context, deps modulekit.Deps) error {
	m.deps = deps

	wsRepo := workspace.NewRepository(deps.DB)
	m.wsSvc = workspace.NewService(wsRepo)

	teamRepo := team.NewRepository(deps.DB)
	m.teamSvc = team.NewService(teamRepo)

	return nil
}

func (m *Module) MountRoutes(r chi.Router) {
	wsHandler := workspace.NewHandler(m.wsSvc)
	teamHandler := team.NewHandler(m.teamSvc)

	// modulekit.MountAll already wraps non-core modules in r.Route("/" + mod.Name()),
	// so this handler is invoked with `r` already scoped under /sp3. Do NOT add
	// another /sp3 here or routes end up at /api/v1/sp3/sp3/workspace (404).
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth)
		wsHandler.Mount(r)
		teamHandler.Mount(r)
	})
}

func init() { modulekit.Register(New()) }
