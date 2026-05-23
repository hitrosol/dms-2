package document

// MaxConcurrentEditors caps simultaneous edit-mode connections per document.
// Schema CHECK on sp3_document.active_editor_count mirrors this value (0..5).
// Bumping requires migration to relax the CHECK.
const MaxConcurrentEditors = 5

// writeRoles can edit (subject to quota). Same set as existing svc writeRoles
// — copied here to avoid coupling collab logic to the service's role tables.
var collabWriteRoles = map[string]bool{"drafter": true, "admin_sp3": true}

// liveViewerRoles can connect read-only to see edits in real-time.
var collabLiveViewerRoles = map[string]bool{"reviewer": true, "approver": true}

// decideMode chooses the WS connection mode based on the user's effective
// roles in the workspace and the current editor headcount.
//
// Returns (mode, allowConnect). Mode is "editor" or "viewer" when allowed.
// User-biasa (role "user" only) and non-members are denied entirely — they
// must read via REST /published* endpoints instead.
func decideMode(roles []string, currentEditorCount int) (mode string, allowConnect bool) {
	if anyMatch(roles, collabWriteRoles) {
		if currentEditorCount >= MaxConcurrentEditors {
			return "viewer", true
		}
		return "editor", true
	}
	if anyMatch(roles, collabLiveViewerRoles) {
		return "viewer", true
	}
	return "", false
}

func anyMatch(roles []string, allowed map[string]bool) bool {
	for _, r := range roles {
		if allowed[r] {
			return true
		}
	}
	return false
}
