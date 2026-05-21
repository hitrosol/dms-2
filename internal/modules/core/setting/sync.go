package setting

import (
	"context"

	"dms-2/internal/platform/modulekit"
)

// SyncFromModules inserts default values for any key not yet stored.
// Admin overrides are preserved.
func SyncFromModules(ctx context.Context, repo *Repository, mods []modulekit.Module) error {
	for _, m := range mods {
		for _, d := range m.Settings() {
			s := Setting{
				Key: d.Key, Module: m.Name(), Value: d.Default, ValueType: d.ValueType,
				IsPublic: d.IsPublic,
			}
			if d.Description != "" {
				desc := d.Description
				s.Description = &desc
			}
			if err := repo.InsertIfAbsent(ctx, s); err != nil {
				return err
			}
		}
	}
	return nil
}
