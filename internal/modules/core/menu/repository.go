package menu

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// Upsert idempotently inserts a menu item by (module, code).
// Returns the inserted/updated id.
func (r *Repository) Upsert(ctx context.Context, module, code, label, icon, route string, parentCode string, sequence int, isApp bool) (int64, error) {
	var parentID *int64
	if parentCode != "" {
		var pid int64
		err := r.db.QueryRow(ctx, `SELECT id FROM core_menus WHERE module=$1 AND code=$2`, module, parentCode).Scan(&pid)
		if err == nil {
			parentID = &pid
		}
	}
	var iconArg, routeArg any
	if icon != "" { iconArg = icon } else { iconArg = nil }
	if route != "" { routeArg = route } else { routeArg = nil }

	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO core_menus (module, code, parent_id, label, icon, route, sequence, is_app)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (module, code) DO UPDATE SET
			parent_id=EXCLUDED.parent_id, label=EXCLUDED.label,
			icon=EXCLUDED.icon, route=EXCLUDED.route,
			sequence=EXCLUDED.sequence, is_app=EXCLUDED.is_app
		RETURNING id
	`, module, code, parentID, label, iconArg, routeArg, sequence, isApp).Scan(&id)
	return id, err
}

// AssignGroups replaces the set of allowed groups for a menu by group codes.
func (r *Repository) AssignGroups(ctx context.Context, menuID int64, groupCodes []string) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM core_menu_groups WHERE menu_id=$1`, menuID); err != nil {
		return err
	}
	if len(groupCodes) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_menu_groups (menu_id, group_id)
		SELECT $1, id FROM core_groups WHERE code = ANY($2)
		ON CONFLICT DO NOTHING
	`, menuID, groupCodes)
	return err
}

// AssignPermissions replaces required permissions for a menu.
func (r *Repository) AssignPermissions(ctx context.Context, menuID int64, perms []string) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM core_menu_permissions WHERE menu_id=$1`, menuID); err != nil {
		return err
	}
	if len(perms) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO core_menu_permissions (menu_id, permission_code)
		SELECT $1, code FROM core_permissions WHERE code = ANY($2)
		ON CONFLICT DO NOTHING
	`, menuID, perms)
	return err
}

// ListVisibleForUser returns the FLAT list of menus visible to the user; the
// handler builds the tree.
func (r *Repository) ListVisibleForUser(ctx context.Context, userID int64, isSuper bool) ([]*Menu, error) {
	q := `
		SELECT m.id, m.module, m.code, m.parent_id, m.label, m.icon, m.route, m.sequence, m.is_app, m.active
		FROM core_menus m
		WHERE m.active = TRUE
		  AND ($2 = TRUE OR (
			NOT EXISTS (SELECT 1 FROM core_menu_groups mg WHERE mg.menu_id = m.id)
			OR EXISTS (
				SELECT 1 FROM core_menu_groups mg
				JOIN core_user_groups ug ON ug.group_id = mg.group_id
				WHERE mg.menu_id = m.id AND ug.user_id = $1
			)
		  ))
		  AND ($2 = TRUE OR NOT EXISTS (
			SELECT 1 FROM core_menu_permissions mp
			WHERE mp.menu_id = m.id
			  AND mp.permission_code NOT IN (
				SELECT DISTINCT gp.permission_code FROM core_group_permissions gp
				JOIN core_user_groups ug ON ug.group_id = gp.group_id
				WHERE ug.user_id = $1
			  )
		  ))
		ORDER BY COALESCE(m.parent_id, 0), m.sequence
	`
	rows, err := r.db.Query(ctx, q, userID, isSuper)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []*Menu
	for rows.Next() {
		var m Menu
		if err := rows.Scan(&m.ID, &m.Module, &m.Code, &m.ParentID, &m.Label, &m.Icon, &m.Route, &m.Sequence, &m.IsApp, &m.Active); err != nil {
			return nil, err
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}
