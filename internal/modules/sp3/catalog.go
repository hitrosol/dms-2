package sp3

import "dms-2/internal/platform/modulekit"

func mkPerm(resource, action, desc string) modulekit.Permission {
	return modulekit.Permission{
		Code: "sp3." + resource + "." + action, Module: "sp3",
		Resource: resource, Action: action, Description: desc,
	}
}

// Permissions registered globally. Workspace-level capabilities (drafter/reviewer/
// approver/admin_sp3/user) are NOT registered as core permissions — they are
// resolved per-workspace via sp3_workspace_role_assignment.
var permissionCatalog = []modulekit.Permission{
	mkPerm("workspace", "create", "Create new SP3 workspace"),
	mkPerm("workspace", "list_all", "List all workspaces in system (super-admin)"),
	mkPerm("template", "system_manage", "Manage system-scope templates"),
}

var menuCatalog = []modulekit.MenuItem{
	{Code: "sp3", Label: "Panduan Perusahaan", Icon: "book", IsApp: true, Sequence: 200},
	{Code: "sp3.workspaces", Parent: "sp3", Label: "Workspaces",
		Route: "/sp3/workspaces", Sequence: 10},
}

var settingsCatalog = []modulekit.SettingDefault{
	{Key: "sp3.numbering.default_pattern", ValueType: "string",
		Default: "{TYPE}/{DEPT}/{YYYY}/{NNN}",
		Description: "Default document numbering pattern for new workspaces"},
}
