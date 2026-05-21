package menu

import (
	"context"

	"dms-2/internal/platform/modulekit"
)

// SyncFromModules upserts each module's declared menu items.
// Two passes: first all items (so parents exist), then groups/perms.
func SyncFromModules(ctx context.Context, repo *Repository, mods []modulekit.Module) error {
	// Pass 1: upsert menus
	idMap := map[string]int64{} // module + ":" + code → id
	for _, m := range mods {
		for _, it := range m.MenuItems() {
			id, err := repo.Upsert(ctx, m.Name(), it.Code, it.Label, it.Icon, it.Route, it.Parent, it.Sequence, it.IsApp)
			if err != nil {
				return err
			}
			idMap[m.Name()+":"+it.Code] = id
		}
	}
	// Pass 2: groups/perms
	for _, m := range mods {
		for _, it := range m.MenuItems() {
			id := idMap[m.Name()+":"+it.Code]
			if err := repo.AssignGroups(ctx, id, it.RequireGroups); err != nil {
				return err
			}
			if err := repo.AssignPermissions(ctx, id, it.RequirePermissions); err != nil {
				return err
			}
		}
	}
	return nil
}
