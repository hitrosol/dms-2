package document

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		name  string
		from  string
		to    string
		roles []string
		want  bool
	}{
		{"drafter sends to review", "draft", "in_review", []string{"drafter"}, true},
		{"reviewer approves review", "in_review", "pending_approval", []string{"reviewer"}, true},
		{"reviewer returns to draft", "in_review", "draft", []string{"reviewer"}, true},
		{"approver returns to review", "pending_approval", "in_review", []string{"approver"}, true},
		{"approver final-approves", "pending_approval", "approved", []string{"approver"}, true},
		{"drafter starts revision", "approved", "draft", []string{"drafter"}, true},
		{"admin archives approved", "approved", "archived", []string{"admin_sp3"}, true},
		{"admin reopens archived", "archived", "draft", []string{"admin_sp3"}, true},

		{"admin sends to review", "draft", "in_review", []string{"admin_sp3"}, true},
		{"admin approves final", "pending_approval", "approved", []string{"admin_sp3"}, true},
		{"admin archives draft - INVALID transition", "draft", "archived", []string{"admin_sp3"}, false},

		{"drafter cannot approve review", "in_review", "pending_approval", []string{"drafter"}, false},
		{"reviewer cannot final-approve", "pending_approval", "approved", []string{"reviewer"}, false},
		{"approver cannot start revision", "approved", "draft", []string{"approver"}, false},
		{"user cannot transition anything", "draft", "in_review", []string{"user"}, false},
		{"empty roles", "draft", "in_review", []string{}, false},

		{"draft to approved skipping states", "draft", "approved", []string{"admin_sp3"}, false},
		{"approved to in_review", "approved", "in_review", []string{"admin_sp3"}, false},
		{"archived to approved", "archived", "approved", []string{"admin_sp3"}, false},

		{"user+drafter combined", "draft", "in_review", []string{"user", "drafter"}, true},
		{"reviewer+approver combined sends to review", "in_review", "pending_approval", []string{"reviewer", "approver"}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CanTransition(tc.from, tc.to, tc.roles)
			require.Equal(t, tc.want, got, "from=%s to=%s roles=%v", tc.from, tc.to, tc.roles)
		})
	}
}

func TestAllowedTransitionsForRole(t *testing.T) {
	got := AllowedTransitionsForRole("in_review", []string{"admin_sp3"})
	require.Len(t, got, 2)

	got = AllowedTransitionsForRole("in_review", []string{"drafter"})
	require.Len(t, got, 0)

	got = AllowedTransitionsForRole("draft", []string{"reviewer"})
	require.Len(t, got, 0)

	got = AllowedTransitionsForRole("draft", []string{"drafter"})
	require.Len(t, got, 1)
	require.Equal(t, "in_review", got[0].To)

	got = AllowedTransitionsForRole("pending_approval", []string{"approver"})
	require.Len(t, got, 2)

	got = AllowedTransitionsForRole("approved", []string{"admin_sp3"})
	require.Len(t, got, 2)

	for _, status := range []string{"draft", "in_review", "pending_approval", "approved", "archived"} {
		got = AllowedTransitionsForRole(status, []string{"user"})
		require.Len(t, got, 0, "user should have no actions in %s", status)
	}
}
