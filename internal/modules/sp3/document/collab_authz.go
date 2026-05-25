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

// PermissionTier maps the user's effective roles to a coarse connection tier:
//
//   "writer" — may take an editor slot subject to quota
//   "viewer" — limited to read-only live view
//   ""       — denied; must read via REST /published* endpoints
//
// Whether a "writer" actually gets editor mode (vs falls back to viewer at
// capacity) is decided downstream by ClaimEditorSlot, which deduplicates
// per user — extra tabs from the same writer never consume a new slot.
func PermissionTier(roles []string) string {
	if anyMatch(roles, collabWriteRoles) {
		return "writer"
	}
	if anyMatch(roles, collabLiveViewerRoles) {
		return "viewer"
	}
	return ""
}

// PermissionTierForStatus combines role-based tier with status-based lock.
// When the document is approved or archived, no caller — even drafter or
// admin_sp3 — gets editor mode at the protocol level. Viewer mode is still
// granted to roles that have it; biasa is still denied.
func PermissionTierForStatus(roles []string, status string) string {
	base := PermissionTier(roles)
	if base == "" {
		return ""
	}
	if status == "approved" || status == "archived" {
		// Downgrade writer to viewer; viewer stays viewer.
		if base == "writer" {
			return "viewer"
		}
	}
	return base
}

func anyMatch(roles []string, allowed map[string]bool) bool {
	for _, r := range roles {
		if allowed[r] {
			return true
		}
	}
	return false
}
