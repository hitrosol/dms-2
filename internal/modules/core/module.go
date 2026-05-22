// Package core is the always-installed foundation module. It provides identity,
// authentication, RBAC, menu registry, settings, and audit log.
package core

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/audit"
	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/core/group"
	"dms-2/internal/modules/core/menu"
	"dms-2/internal/modules/core/permission"
	"dms-2/internal/modules/core/partner"
	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/setting"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/modulekit"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type Module struct {
	deps modulekit.Deps

	partnerSvc    *partner.Service
	partnerRoleSvc *partner.RoleService
	userSvc       *user.Service
	groupSvc     *group.Service
	authSvc      *auth.Service
	checker      *permission.Checker
	permRepo     *permission.Repository
	implRepo     *group.ImplicationRepo
	menuRepo     *menu.Repository
	settingRepo  *setting.Repository
	settingStore *setting.Store
	auditRepo    *audit.Repository
	auditLogger  *audit.Logger
	sessionRepo  *session.Repository
	userRepo     *user.Repository
}

func New() *Module { return &Module{} }

func (m *Module) Name() string        { return "core" }
func (m *Module) Version() string     { return "0.1.0" }
func (m *Module) DependsOn() []string { return nil }

func (m *Module) Migrations() fs.FS {
	sub, _ := fs.Sub(migrationsFS, ".")
	return sub
}

func (m *Module) Permissions() []modulekit.Permission    { return permissionCatalog }
func (m *Module) MenuItems() []modulekit.MenuItem        { return menuCatalog }
func (m *Module) Settings() []modulekit.SettingDefault   { return settingsCatalog }

func (m *Module) Boot(ctx context.Context, deps modulekit.Deps) error {
	m.deps = deps

	partnerRepo := partner.NewRepository(deps.DB)
	m.userRepo = user.NewRepository(deps.DB)
	m.sessionRepo = session.NewRepository(deps.DB)
	groupRepo := group.NewRepository(deps.DB)
	m.implRepo = group.NewImplicationRepo(deps.DB)
	m.permRepo = permission.NewRepository(deps.DB)
	m.checker = permission.NewChecker(deps.DB)
	m.menuRepo = menu.NewRepository(deps.DB)
	m.settingRepo = setting.NewRepository(deps.DB)
	m.settingStore = setting.NewStore(m.settingRepo)
	m.auditRepo = audit.NewRepository(deps.DB)
	m.auditLogger = audit.NewLogger(m.auditRepo)

	m.partnerSvc = partner.NewService(partnerRepo)
	m.partnerRoleSvc = partner.NewRoleService(deps.Registry)
	m.userSvc = user.NewService(m.userRepo)
	m.groupSvc = group.NewService(groupRepo)

	authCfg := auth.ServiceConfig{
		AbsoluteTimeout:   12 * time.Hour,
		MaxFailedAttempts: 5,
		LockoutMinutes:    15,
	}
	authSvc := auth.NewService(m.userRepo, m.sessionRepo, authCfg)
	authSvc.UsePasswordOps(auth.NewPasswordOps(m.userRepo, m.sessionRepo))
	m.authSvc = authSvc

	if err := audit.EnsurePartitions(ctx, deps.DB); err != nil {
		return err
	}
	if err := m.settingStore.Refresh(ctx); err != nil {
		return err
	}

	return nil
}

// PostBootSync runs after all modules have booted. It syncs each module's
// declared permissions / menus / settings to the DB, and grants baseline
// permissions to core.admin.
func (m *Module) PostBootSync(ctx context.Context, mods []modulekit.Module) error {
	if err := permission.SyncFromModules(ctx, m.permRepo, mods); err != nil {
		return err
	}
	if err := menu.SyncFromModules(ctx, m.menuRepo, mods); err != nil {
		return err
	}
	if err := setting.SyncFromModules(ctx, m.settingRepo, mods); err != nil {
		return err
	}
	if err := m.settingStore.Refresh(ctx); err != nil {
		return err
	}

	// Grant baseline admin permissions to core.admin group
	admin, err := group.NewRepository(m.deps.DB).GetByCode(ctx, "core.admin")
	if err != nil {
		return err
	}
	adminPerms := []string{
		"core.partner.read", "core.partner.write", "core.partner.delete",
		"core.user.read", "core.user.write", "core.user.delete", "core.user.reset_password",
		"core.group.read", "core.group.write", "core.group.assign",
		"core.permission.read",
		"core.audit.read",
		"core.setting.read",
		"core.module.read",
		"core.session.read", "core.session.revoke",
	}
	for _, p := range adminPerms {
		if err := m.permRepo.GrantToGroup(ctx, admin.ID, p); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) MountRoutes(r chi.Router) {
	partnerHandler := partner.NewHandler(m.partnerSvc, m.partnerRoleSvc)
	userHandler := user.NewHandler(m.userSvc)
	groupHandler := group.NewHandler(m.groupSvc)
	permHandler := permission.NewHandler(m.permRepo, m.checker)
	menuHandler := menu.NewHandler(m.menuRepo, m.checker)
	settingHandler := setting.NewHandler(m.settingRepo, m.settingStore)
	auditHandler := audit.NewHandler(m.auditRepo)
	authHandler := auth.NewHandler(m.authSvc, false /* cookieSecure */, 12*3600 /* maxAge sec */)

	// /auth/* mounted at root (no auth required on login)
	authHandler.Mount(r)

	// Everything else requires a valid session
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth)

		partnerHandler.Mount(r)
		userHandler.Mount(r)
		groupHandler.Mount(r)
		permHandler.Mount(r)
		menuHandler.Mount(r)
		settingHandler.Mount(r)
		auditHandler.Mount(r)
	})
}

// CoreAPIs exposes Auth/Permission/Audit/Setting APIs for the modulekit.Deps
// second-pass fill (so subsequent modules can use them).
func (m *Module) CoreAPIs() (modulekit.AuthAPI, modulekit.PermissionAPI, modulekit.AuditAPI, modulekit.SettingAPI) {
	return coreAuthAPI{}, corePermAPI{checker: m.checker}, m.auditLogger, m.settingStore
}

// SessionMiddleware returns middleware that reads the session cookie and
// populates the user_id in context for downstream handlers.
func (m *Module) SessionMiddleware() func(http.Handler) http.Handler {
	return auth.SessionReader(m.sessionRepo)
}

type coreAuthAPI struct{}

func (coreAuthAPI) CurrentUserID(ctx context.Context) (int64, bool) {
	return auth.UserIDFromContext(ctx)
}

type corePermAPI struct{ checker *permission.Checker }

func (c corePermAPI) HasPermission(ctx context.Context, code string) bool {
	uid, _ := auth.UserIDFromContext(ctx)
	return c.checker.HasPermission(ctx, uid, code)
}

func init() { modulekit.Register(New()) }
