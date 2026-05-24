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

// permissionTier maps the user's effective roles to a coarse connection tier:
//
//   "writer" — may take an editor slot subject to quota
//   "viewer" — limited to read-only live view
//   ""       — denied; must read via REST /published* endpoints
//
// Whether a "writer" actually gets editor mode (vs falls back to viewer at
// capacity) is decided downstream by ClaimEditorSlot, which deduplicates
// per user — extra tabs from the same writer never consume a new slot.
func permissionTier(roles []string) string {
	if anyMatch(roles, collabWriteRoles) {
		return "writer"
	}
	if anyMatch(roles, collabLiveViewerRoles) {
		return "viewer"
	}
	return ""
}

func anyMatch(roles []string, allowed map[string]bool) bool {
	for _, r := range roles {
		if allowed[r] {
			return true
		}
	}
	return false
}
