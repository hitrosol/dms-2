package document

// Transition describes a legal state-machine edge. Plain data — no behavior.
type Transition struct {
	From         string `json:"from"`
	To           string `json:"to"`
	RequiredRole string `json:"required_role"` // Caller must have this role OR admin_sp3.
	Label        string `json:"label"`         // UI button label.
}

// ValidTransitions maps a current status to the set of legal outgoing transitions.
// Each entry encodes both the target state and the role required to trigger it.
//
// admin_sp3 is always allowed (handled in hasRole).
var ValidTransitions = map[string][]Transition{
	"draft": {
		{From: "draft", To: "in_review", RequiredRole: "drafter", Label: "Kirim ke Review"},
	},
	"in_review": {
		{From: "in_review", To: "draft", RequiredRole: "reviewer", Label: "Kembalikan ke Draft"},
		{From: "in_review", To: "pending_approval", RequiredRole: "reviewer", Label: "Setujui Review"},
	},
	"pending_approval": {
		{From: "pending_approval", To: "in_review", RequiredRole: "approver", Label: "Kembalikan ke Review"},
		{From: "pending_approval", To: "approved", RequiredRole: "approver", Label: "Setujui Final"},
	},
	"approved": {
		{From: "approved", To: "draft", RequiredRole: "drafter", Label: "Revisi (Siklus Baru)"},
		{From: "approved", To: "archived", RequiredRole: "admin_sp3", Label: "Arsipkan"},
	},
	"archived": {
		{From: "archived", To: "draft", RequiredRole: "admin_sp3", Label: "Buka Kembali"},
	},
}

// hasRole returns true if callerRoles contains either the wanted role or admin_sp3.
func hasRole(callerRoles []string, want string) bool {
	for _, r := range callerRoles {
		if r == want || r == "admin_sp3" {
			return true
		}
	}
	return false
}

// CanTransition validates a proposed (from → to) move against the caller's roles.
// Returns true iff the transition is in ValidTransitions[from] and the caller's
// roles satisfy its RequiredRole.
func CanTransition(from, to string, callerRoles []string) bool {
	for _, t := range ValidTransitions[from] {
		if t.To == to && hasRole(callerRoles, t.RequiredRole) {
			return true
		}
	}
	return false
}

// AllowedTransitionsForRole returns the subset of ValidTransitions[from] that the
// caller's roles can trigger. Empty slice if none.
func AllowedTransitionsForRole(from string, callerRoles []string) []Transition {
	out := []Transition{}
	for _, t := range ValidTransitions[from] {
		if hasRole(callerRoles, t.RequiredRole) {
			out = append(out, t)
		}
	}
	return out
}
