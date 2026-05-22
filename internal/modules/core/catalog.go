package core

import "dms-2/internal/platform/modulekit"

func mkPerm(resource, action, desc string) modulekit.Permission {
	return modulekit.Permission{
		Code: "core." + resource + "." + action, Module: "core",
		Resource: resource, Action: action, Description: desc,
	}
}

var permissionCatalog = []modulekit.Permission{
	mkPerm("partner", "read", "Read partner records"),
	mkPerm("partner", "write", "Create/update partner records"),
	mkPerm("partner", "delete", "Delete partner records"),

	mkPerm("user", "read", "Read user records"),
	mkPerm("user", "write", "Create/update user records"),
	mkPerm("user", "delete", "Delete user records"),
	mkPerm("user", "reset_password", "Admin reset user password"),

	mkPerm("group", "read", "Read groups"),
	mkPerm("group", "write", "Create/update groups"),
	mkPerm("group", "delete", "Delete groups"),
	mkPerm("group", "assign", "Assign user ↔ group"),

	mkPerm("permission", "read", "Read permission catalog"),
	mkPerm("permission", "grant", "Grant/revoke permissions to groups"),

	mkPerm("audit", "read", "Read audit log"),

	mkPerm("setting", "read", "Read system settings"),
	mkPerm("setting", "write", "Update system settings"),

	mkPerm("module", "read", "Read module registry"),
	mkPerm("module", "install", "Install/enable modules"),
	mkPerm("module", "upgrade", "Upgrade module versions"),

	mkPerm("session", "read", "View active sessions"),
	mkPerm("session", "revoke", "Revoke sessions"),
}

var menuCatalog = []modulekit.MenuItem{
	{Code: "core.admin", Label: "Administration", Icon: "settings", IsApp: true, Sequence: 100,
		RequireGroups: []string{"core.admin"}},

	{Code: "core.admin.users", Parent: "core.admin", Label: "Users",
		Route: "/admin/users", Sequence: 10,
		RequirePermissions: []string{"core.user.read"}},
	{Code: "core.admin.partner", Parent: "core.admin", Label: "Partners",
		Route: "/admin/partner", Sequence: 20,
		RequirePermissions: []string{"core.partner.read"}},
	{Code: "core.admin.sessions", Parent: "core.admin", Label: "Sessions",
		Route: "/admin/sessions", Sequence: 30,
		RequirePermissions: []string{"core.session.read"}},

	{Code: "core.admin.groups", Parent: "core.admin", Label: "Groups",
		Route: "/admin/groups", Sequence: 40,
		RequirePermissions: []string{"core.group.read"}},
	{Code: "core.admin.permissions", Parent: "core.admin", Label: "Permissions",
		Route: "/admin/permissions", Sequence: 50,
		RequirePermissions: []string{"core.permission.read"}},

	{Code: "core.admin.modules", Parent: "core.admin", Label: "Modules",
		Route: "/admin/modules", Sequence: 60,
		RequirePermissions: []string{"core.module.read"}},
	{Code: "core.admin.settings", Parent: "core.admin", Label: "Settings",
		Route: "/admin/settings", Sequence: 70,
		RequirePermissions: []string{"core.setting.read"}},
	{Code: "core.admin.audit", Parent: "core.admin", Label: "Audit Log",
		Route: "/admin/audit", Sequence: 80,
		RequirePermissions: []string{"core.audit.read"}},
}

var settingsCatalog = []modulekit.SettingDefault{
	{Key: "core.session.idle_timeout_min", ValueType: "int", Default: "30", Description: "Idle session timeout (minutes)"},
	{Key: "core.session.absolute_timeout_min", ValueType: "int", Default: "720", Description: "Absolute session timeout (minutes)"},
	{Key: "core.session.max_per_user", ValueType: "int", Default: "10", Description: "Max concurrent sessions per user"},
	{Key: "core.password.min_length", ValueType: "int", Default: "10", Description: "Minimum password length"},
	{Key: "core.password.bcrypt_cost", ValueType: "int", Default: "12", Description: "bcrypt cost factor"},
	{Key: "core.login.max_failed_attempts", ValueType: "int", Default: "5", Description: "Max failed login attempts"},
	{Key: "core.login.lockout_minutes", ValueType: "int", Default: "15", Description: "Lockout duration (minutes)"},
	{Key: "core.system.timezone", ValueType: "string", Default: "Asia/Jakarta", Description: "System default timezone", IsPublic: true},
	{Key: "core.system.default_lang", ValueType: "string", Default: "id", Description: "System default language", IsPublic: true},
	{Key: "core.system.app_name", ValueType: "string", Default: "DMS Platform", Description: "App name", IsPublic: true},
	{Key: "core.audit.retention_months", ValueType: "int", Default: "24", Description: "Audit log retention months"},
}
