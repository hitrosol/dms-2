// Package modulekit provides the framework on which all modules (core,
// attachment, dms, hris, ...) are built. A Module declares metadata, its
// migrations, permissions, menu items, settings defaults, and how to
// boot/mount its HTTP routes.
package modulekit

import (
	"context"
	"io/fs"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module interface {
	Name() string
	Version() string
	DependsOn() []string

	Migrations() fs.FS
	Permissions() []Permission
	MenuItems() []MenuItem
	Settings() []SettingDefault

	Boot(ctx context.Context, deps Deps) error
	MountRoutes(r chi.Router)
}

type Permission struct {
	Code        string
	Module      string
	Resource    string
	Action      string
	Description string
}

type MenuItem struct {
	Code               string
	Parent             string
	Label              string
	Icon               string
	Route              string
	Sequence           int
	IsApp              bool
	RequireGroups      []string
	RequirePermissions []string
}

type SettingDefault struct {
	Key         string
	ValueType   string // "string" | "int" | "bool" | "json"
	Default     string
	Description string
	IsPublic    bool
}

// Deps are the shared dependencies every module receives at boot. Concrete
// implementations live in the core module; modulekit only knows interfaces.
type Deps struct {
	DB       *pgxpool.Pool
	Logger   *slog.Logger
	Registry *Registry
	Auth     AuthAPI
	Perm     PermissionAPI
	Audit    AuditAPI
	Setting  SettingAPI
}

type AuthAPI interface {
	CurrentUserID(ctx context.Context) (int64, bool)
}

type PermissionAPI interface {
	HasPermission(ctx context.Context, code string) bool
}

type AuditAPI interface {
	Log(ctx context.Context, entry AuditEntry)
}

type AuditEntry struct {
	Module       string
	Action       string
	ResourceType string
	ResourceID   string
	Metadata     map[string]any
	Success      bool
	ErrorMessage string
}

type SettingAPI interface {
	GetString(ctx context.Context, key, fallback string) string
	GetInt(ctx context.Context, key string, fallback int) int
	GetBool(ctx context.Context, key string, fallback bool) bool
}
