package document

import "testing"

func TestPermissionTier(t *testing.T) {
	cases := []struct {
		name  string
		roles []string
		want  string
	}{
		{"admin_sp3 → writer", []string{"admin_sp3"}, "writer"},
		{"drafter → writer", []string{"drafter"}, "writer"},
		{"reviewer → viewer", []string{"reviewer"}, "viewer"},
		{"approver → viewer", []string{"approver"}, "viewer"},
		{"user-biasa → denied", []string{"user"}, ""},
		{"empty → denied", []string{}, ""},
		{"multi-role takes write precedence", []string{"reviewer", "drafter"}, "writer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := permissionTier(c.roles)
			if got != c.want {
				t.Errorf("permissionTier(%v) = %q, want %q", c.roles, got, c.want)
			}
		})
	}
}
