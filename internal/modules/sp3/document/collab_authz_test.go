package document

import "testing"

func TestDecideMode(t *testing.T) {
	cases := []struct {
		name        string
		roles       []string
		editorCount int
		wantMode    string
		wantAllow   bool
	}{
		{"admin under quota", []string{"admin_sp3"}, 2, "editor", true},
		{"drafter under quota", []string{"drafter"}, 4, "editor", true},
		{"drafter at quota", []string{"drafter"}, 5, "viewer", true},
		{"drafter over quota (defensive)", []string{"drafter"}, 6, "viewer", true},
		{"reviewer always viewer", []string{"reviewer"}, 0, "viewer", true},
		{"approver always viewer", []string{"approver"}, 5, "viewer", true},
		{"user-biasa denied", []string{"user"}, 0, "", false},
		{"empty roles denied (non-member)", []string{}, 0, "", false},
		{"multi-role takes write precedence", []string{"reviewer", "drafter"}, 1, "editor", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mode, allow := decideMode(c.roles, c.editorCount)
			if mode != c.wantMode || allow != c.wantAllow {
				t.Errorf("decideMode(%v,%d) = (%q,%v), want (%q,%v)",
					c.roles, c.editorCount, mode, allow, c.wantMode, c.wantAllow)
			}
		})
	}
}
