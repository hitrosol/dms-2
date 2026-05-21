package permission

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Checker resolves and caches effective permissions for a user. The cache is
// keyed by user_id and invalidated by version bumps.
type Checker struct {
	db   *pgxpool.Pool
	mu   sync.RWMutex
	data map[int64]userPerms
	// SuperadminCode allows a hardcoded short-circuit.
	SuperadminCode string
}

type userPerms struct {
	codes      map[string]struct{}
	superadmin bool
}

func NewChecker(db *pgxpool.Pool) *Checker {
	return &Checker{db: db, data: map[int64]userPerms{}, SuperadminCode: "core.superadmin"}
}

// HasPermission resolves once and caches; explicit Invalidate clears entries.
func (c *Checker) HasPermission(ctx context.Context, userID int64, code string) bool {
	if userID == 0 {
		return false
	}
	c.mu.RLock()
	p, ok := c.data[userID]
	c.mu.RUnlock()
	if !ok {
		loaded, err := c.load(ctx, userID)
		if err != nil {
			return false
		}
		c.mu.Lock()
		c.data[userID] = loaded
		c.mu.Unlock()
		p = loaded
	}
	if p.superadmin {
		return true
	}
	_, has := p.codes[code]
	return has
}

func (c *Checker) Invalidate(userID int64) {
	c.mu.Lock()
	delete(c.data, userID)
	c.mu.Unlock()
}

func (c *Checker) InvalidateAll() {
	c.mu.Lock()
	c.data = map[int64]userPerms{}
	c.mu.Unlock()
}

// IsSuperadmin returns true if the user is a superadmin. Loads if not cached.
func (c *Checker) IsSuperadmin(ctx context.Context, userID int64) bool {
	if userID == 0 {
		return false
	}
	c.mu.RLock()
	p, ok := c.data[userID]
	c.mu.RUnlock()
	if !ok {
		loaded, err := c.load(ctx, userID)
		if err != nil {
			return false
		}
		c.mu.Lock()
		c.data[userID] = loaded
		c.mu.Unlock()
		p = loaded
	}
	return p.superadmin
}

func (c *Checker) load(ctx context.Context, userID int64) (userPerms, error) {
	// 1. Effective groups (transitive)
	groupRows, err := c.db.Query(ctx, `
		WITH RECURSIVE direct AS (
			SELECT g.id, g.code FROM core_groups g
			JOIN core_user_groups ug ON g.id = ug.group_id
			WHERE ug.user_id = $1
		),
		closure AS (
			SELECT id, code FROM direct
			UNION
			SELECT g.id, g.code
			FROM core_groups g
			JOIN core_group_implications i ON g.id = i.implied_group_id
			JOIN closure c ON c.id = i.group_id
		)
		SELECT id, code FROM closure
	`, userID)
	if err != nil {
		return userPerms{}, err
	}
	defer groupRows.Close()

	var groupIDs []int64
	isSuper := false
	for groupRows.Next() {
		var id int64
		var code string
		if err := groupRows.Scan(&id, &code); err != nil {
			return userPerms{}, err
		}
		groupIDs = append(groupIDs, id)
		if code == c.SuperadminCode {
			isSuper = true
		}
	}
	if isSuper {
		return userPerms{superadmin: true, codes: map[string]struct{}{}}, nil
	}
	if len(groupIDs) == 0 {
		return userPerms{codes: map[string]struct{}{}}, nil
	}

	// 2. Permissions for those groups
	rows, err := c.db.Query(ctx, `
		SELECT DISTINCT permission_code FROM core_group_permissions WHERE group_id = ANY($1)
	`, groupIDs)
	if err != nil {
		return userPerms{}, err
	}
	defer rows.Close()
	codes := map[string]struct{}{}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return userPerms{}, err
		}
		codes[code] = struct{}{}
	}
	return userPerms{codes: codes}, nil
}

// EffectivePermissionsCodes returns the set of codes for a user.
// For a superadmin, returns ["*"].
func (c *Checker) EffectivePermissionsCodes(ctx context.Context, userID int64) ([]string, error) {
	_ = c.HasPermission(ctx, userID, "") // trigger load
	c.mu.RLock()
	p := c.data[userID]
	c.mu.RUnlock()
	if p.superadmin {
		return []string{"*"}, nil
	}
	out := make([]string, 0, len(p.codes))
	for code := range p.codes {
		out = append(out, code)
	}
	return out, nil
}
