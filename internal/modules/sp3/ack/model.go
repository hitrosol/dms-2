// Package ack implements F13 "sudah dibaca" acknowledgements. A workspace
// member can mark each approved snapshot of a document as read; owners and
// admins see who has and hasn't acknowledged the current version.
package ack

import "time"

// AckEntry is one (user, snapshot) ack row joined with the user's name.
type AckEntry struct {
	UserID   int64     `json:"user_id"`
	Username string    `json:"username"`
	AckAt    time.Time `json:"ack_at"`
}

// VersionBreakdown captures ack counts for a single approved snapshot of
// the document — used by the owner-facing per-version analytics view.
type VersionBreakdown struct {
	SnapshotID     int64     `json:"snapshot_id"`
	ApprovedAt     time.Time `json:"approved_at"`
	ApprovedBy     *string   `json:"approved_by_username,omitempty"`
	AckCount       int       `json:"ack_count"`
	IsLatest       bool      `json:"is_latest"`
}

// Status is the per-document ack payload returned by the read endpoint.
// `LatestSnapshotID` is null when the document has never been approved —
// callers should hide the ack UI in that case.
type Status struct {
	LatestSnapshotID *int64             `json:"latest_snapshot_id"`
	LatestApprovedAt *time.Time         `json:"latest_approved_at,omitempty"`
	MyAck            *time.Time         `json:"my_ack,omitempty"`        // when the requester acked latest version
	MyAckSnapshotID  *int64             `json:"my_ack_snapshot_id,omitempty"` // which version I last acked (may be older than latest)
	TotalEligible    int                `json:"total_eligible"`           // workspace member count
	AckCount         int                `json:"ack_count"`                // who acked the latest version
	Acknowledged     []AckEntry         `json:"acknowledged"`             // users who acked latest, with timestamps
	Pending          []AckEntry         `json:"pending"`                  // workspace members who haven't acked latest; AckAt is zero
	Versions         []VersionBreakdown `json:"versions"`                 // chronological, latest first
}
