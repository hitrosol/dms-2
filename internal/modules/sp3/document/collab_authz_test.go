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
			got := PermissionTier(c.roles)
			if got != c.want {
				t.Errorf("PermissionTier(%v) = %q, want %q", c.roles, got, c.want)
			}
		})
	}
}

func TestPermissionTierForStatus(t *testing.T) {
	cases := []struct {
		roles  []string
		status string
		want   string
	}{
		{[]string{"drafter"}, "draft", "writer"},
		{[]string{"drafter"}, "in_review", "writer"},
		{[]string{"drafter"}, "pending_approval", "writer"},
		{[]string{"drafter"}, "approved", "viewer"},
		{[]string{"drafter"}, "archived", "viewer"},
		{[]string{"admin_sp3"}, "approved", "viewer"},
		{[]string{"reviewer"}, "approved", "viewer"},
		{[]string{"reviewer"}, "draft", "viewer"},
		{[]string{"user"}, "approved", ""}, // denied regardless of status
		{[]string{"user"}, "draft", ""},
	}
	for _, tc := range cases {
		got := PermissionTierForStatus(tc.roles, tc.status)
		if got != tc.want {
			t.Errorf("roles=%v status=%s: got %q want %q", tc.roles, tc.status, got, tc.want)
		}
	}
}
