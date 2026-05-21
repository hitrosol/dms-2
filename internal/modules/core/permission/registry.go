package permission

import (
	"context"

	"dms-2/internal/platform/modulekit"
)

// SyncFromModules upserts each module's declared permissions into the DB.
func SyncFromModules(ctx context.Context, repo *Repository, mods []modulekit.Module) error {
	for _, m := range mods {
		for _, p := range m.Permissions() {
			if err := repo.Upsert(ctx, Permission{
				Code: p.Code, Module: p.Module, Resource: p.Resource, Action: p.Action,
				Description: optStr(p.Description),
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
