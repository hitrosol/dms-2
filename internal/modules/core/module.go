// Package core is the always-installed foundation module. It provides identity,
// authentication, RBAC, menu registry, settings, and audit log.
package core

import (
	"context"
	"embed"
	"io/fs"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/platform/modulekit"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type Module struct {
	deps modulekit.Deps
}

func New() *Module { return &Module{} }

func (m *Module) Name() string         { return "core" }
func (m *Module) Version() string      { return "0.1.0" }
func (m *Module) DependsOn() []string  { return nil }

func (m *Module) Migrations() fs.FS {
	sub, _ := fs.Sub(migrationsFS, ".")
	return sub
}

func (m *Module) Permissions() []modulekit.Permission { return permissionCatalog }

func (m *Module) MenuItems() []modulekit.MenuItem { return menuCatalog }

func (m *Module) Settings() []modulekit.SettingDefault { return settingsCatalog }

func (m *Module) Boot(ctx context.Context, deps modulekit.Deps) error {
	m.deps = deps
	return nil
}

func (m *Module) MountRoutes(r chi.Router) {
	// individual sub-package routes mounted in later tasks
}

// init registers the module with the default registry so other code can find it
// via blank import: `import _ "dms-2/internal/modules/core"`.
func init() { modulekit.Register(New()) }
