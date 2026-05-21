package permission

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestChecker_AbsentUserReturnsFalse(t *testing.T) {
	c := &Checker{data: map[int64]userPerms{}, SuperadminCode: "core.superadmin"}
	assert.False(t, c.HasPermission(context.Background(), 0, "anything"))
}

func TestChecker_SuperadminTrueShortCircuits(t *testing.T) {
	c := &Checker{data: map[int64]userPerms{
		7: {superadmin: true, codes: map[string]struct{}{}},
	}, SuperadminCode: "core.superadmin"}
	assert.True(t, c.HasPermission(context.Background(), 7, "core.user.delete"))
}

func TestChecker_InvalidateDropsEntry(t *testing.T) {
	c := &Checker{data: map[int64]userPerms{
		5: {codes: map[string]struct{}{"core.user.read": {}}},
	}, SuperadminCode: "core.superadmin"}
	assert.True(t, c.HasPermission(context.Background(), 5, "core.user.read"))
	c.Invalidate(5)
	// After invalidate, cache miss triggers load — load will fail because no DB,
	// but err handler returns false. So this verifies invalidation drops the cache.
	c.mu.RLock()
	_, present := c.data[5]
	c.mu.RUnlock()
	assert.False(t, present)
}
