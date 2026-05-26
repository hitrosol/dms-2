package ack

import (
	"context"
	"errors"
	"fmt"

	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/workspace"
)

var (
	ErrForbidden = errors.New("ack: forbidden")
	ErrNotFound  = errors.New("ack: not found")
)

// docRepo is the narrow document.Repository dependency.
type docRepo interface {
	Get(ctx context.Context, id int64) (*document.Document, error)
}

type roleResolver interface {
	ResolveUserRoles(ctx context.Context, workspaceID, userID int64) (*workspace.ResolvedRoles, error)
}

// AuditLogger emits audit events. Wired by module.go. May be nil.
type AuditLogger interface {
	Log(ctx context.Context, entry AuditEntry)
}

type AuditEntry struct {
	WorkspaceID  *int64
	DocumentID   *int64
	Action       string
	TargetKind   string
	TargetID     *int64
	Metadata     map[string]any
	Success      bool
	ErrorMessage string
}

type Service struct {
	repo     *Repository
	docs     docRepo
	roles    roleResolver
	auditLog AuditLogger
}

func NewService(repo *Repository, docs docRepo, roles roleResolver, auditLog AuditLogger) *Service {
	return &Service{repo: repo, docs: docs, roles: roles, auditLog: auditLog}
}

// requireWorkspaceMember ensures the caller has any role in the doc's
// workspace — ack is open to all members (admins, drafters, reviewers,
// approvers, and user biasa). Returns the doc and whether the caller has
// non-biasa privileges (for owner-only fields like the Pending list).
func (s *Service) requireMember(ctx context.Context, docID, userID int64) (*document.Document, bool, error) {
	doc, err := s.docs.Get(ctx, docID)
	if err != nil {
		return nil, false, err
	}
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil {
		return nil, false, err
	}
	if len(rr.Roles) == 0 {
		return nil, false, ErrForbidden
	}
	hasOwnerView := false
	for _, r := range rr.Roles {
		switch r {
		case "drafter", "reviewer", "approver", "admin_sp3":
			hasOwnerView = true
		}
	}
	return doc, hasOwnerView, nil
}

// Ack records the caller's acknowledgement of the document's latest approved
// snapshot. Idempotent — re-acking the same snapshot is a no-op that returns
// the original ack_at. Returns ErrNoApprovedVersion if the doc isn't approved
// yet.
func (s *Service) Ack(ctx context.Context, docID, userID int64) (*Status, error) {
	doc, _, err := s.requireMember(ctx, docID, userID)
	if err != nil {
		return nil, err
	}
	snapID, _, err := s.repo.LatestApprovedSnapshotID(ctx, docID)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.Upsert(ctx, userID, snapID); err != nil {
		return nil, err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: "ack.ack", TargetKind: "snapshot", TargetID: &snapID,
		Metadata: map[string]any{"snapshot_id": snapID},
	})
	return s.statusFor(ctx, doc, userID)
}

// Unack removes the caller's ack for the latest approved snapshot.
// Idempotent — deleting a non-existent ack is OK.
func (s *Service) Unack(ctx context.Context, docID, userID int64) (*Status, error) {
	doc, _, err := s.requireMember(ctx, docID, userID)
	if err != nil {
		return nil, err
	}
	snapID, _, err := s.repo.LatestApprovedSnapshotID(ctx, docID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Delete(ctx, userID, snapID); err != nil {
		return nil, err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: "ack.unack", TargetKind: "snapshot", TargetID: &snapID,
		Metadata: map[string]any{"snapshot_id": snapID},
	})
	return s.statusFor(ctx, doc, userID)
}

// GetStatus returns the full ack payload — caller's status + owner insights.
// Status payload always returns a stable shape: LatestSnapshotID is nil when
// the doc has never been approved.
func (s *Service) GetStatus(ctx context.Context, docID, userID int64) (*Status, error) {
	doc, _, err := s.requireMember(ctx, docID, userID)
	if err != nil {
		return nil, err
	}
	return s.statusFor(ctx, doc, userID)
}

// statusFor assembles the full Status payload. Tolerates a doc without any
// approved version yet — returns LatestSnapshotID=nil with empty lists.
func (s *Service) statusFor(ctx context.Context, doc *document.Document, userID int64) (*Status, error) {
	out := &Status{
		Acknowledged: []AckEntry{},
		Pending:      []AckEntry{},
		Versions:     []VersionBreakdown{},
	}
	total, err := s.repo.WorkspaceMemberCount(ctx, doc.WorkspaceID)
	if err != nil {
		return nil, err
	}
	out.TotalEligible = total

	// Per-version breakdown is independent of the latest snapshot — it
	// always lists every approved version (chronological, latest first).
	versions, err := s.repo.VersionsWithAckCount(ctx, doc.ID)
	if err != nil {
		return nil, err
	}
	// VersionsWithAckCount returns ASC; flip to DESC so the latest is first
	// and mark IsLatest on the now-leading entry.
	for i, j := 0, len(versions)-1; i < j; i, j = i+1, j-1 {
		versions[i], versions[j] = versions[j], versions[i]
	}
	if len(versions) > 0 {
		versions[0].IsLatest = true
	}
	out.Versions = versions

	snapID, approvedAt, err := s.repo.LatestApprovedSnapshotID(ctx, doc.ID)
	if err != nil {
		if errors.Is(err, ErrNoApprovedVersion) {
			// No approved version yet — return empty acknowledged/pending and
			// my-ack as nil. Versions list is also empty in this branch.
			return out, nil
		}
		return nil, fmt.Errorf("latest snapshot: %w", err)
	}
	out.LatestSnapshotID = &snapID
	out.LatestApprovedAt = &approvedAt

	acked, err := s.repo.AcksForSnapshot(ctx, snapID)
	if err != nil {
		return nil, err
	}
	out.Acknowledged = acked
	out.AckCount = len(acked)

	pending, err := s.repo.WorkspaceMembersMissingAck(ctx, doc.WorkspaceID, snapID)
	if err != nil {
		return nil, err
	}
	out.Pending = pending

	myID, myAt, err := s.repo.MyLatestAck(ctx, userID, doc.ID)
	if err != nil {
		return nil, err
	}
	if myID != nil && *myID == snapID {
		out.MyAck = myAt
	}
	out.MyAckSnapshotID = myID
	return out, nil
}

func (s *Service) emitAudit(ctx context.Context, e AuditEntry) {
	if s.auditLog == nil {
		return
	}
	if e.ErrorMessage == "" {
		e.Success = true
	}
	s.auditLog.Log(ctx, e)
}
