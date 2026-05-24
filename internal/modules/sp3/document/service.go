package document

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/modules/sp3/workspace"
)

var (
	ErrForbidden         = errors.New("document: forbidden")
	ErrInvalidInput      = errors.New("document: invalid input")
	ErrWorkspaceNotFound = errors.New("document: workspace not found")
)

// Roles that allow VIEWING documents in a workspace.
var readRoles = map[string]bool{
	"drafter": true, "reviewer": true, "approver": true, "admin_sp3": true,
}

// Roles that allow CREATE/UPDATE.
var writeRoles = map[string]bool{
	"drafter": true, "admin_sp3": true,
}

// Roles that allow DELETE (in addition to document creator).
var deleteRoles = map[string]bool{
	"admin_sp3": true,
}

// RoleResolver is the workspace dependency: resolves a user's effective roles
// in a workspace (union of direct user grants + team-based grants).
type RoleResolver interface {
	ResolveUserRoles(ctx context.Context, workspaceID, userID int64) (*workspace.ResolvedRoles, error)
	// WorkspaceExists returns true if the workspace row exists. Used to
	// distinguish 404-workspace from 403-not-member.
	WorkspaceExists(ctx context.Context, workspaceID int64) (bool, error)
}

// Materializer converts Yjs state chunks (cache + per-update binaries) into
// a single merged update + TipTap JSON via the Hocuspocus sidecar — Yjs
// updates are varint-prefixed messages that must be applied sequentially,
// not byte-concatenated. The HTTPYjsCodec (yjs_codec.go) does the HTTP
// roundtrip; tests can supply a fake.
type Materializer interface {
	Materialize(ctx context.Context, docID int64, chunks [][]byte) (*MaterializeDoc, error)
}

type Service struct {
	repo     *Repository
	roles    RoleResolver
	codec    Materializer
	validate *validator.Validate
}

func NewService(repo *Repository, roles RoleResolver, codec Materializer) *Service {
	return &Service{
		repo:     repo,
		roles:    roles,
		codec:    codec,
		validate: validator.New(validator.WithRequiredStructEnabled()),
	}
}

// hasAny returns true if any role in `held` is in the allowed set.
func hasAny(held []string, allowed map[string]bool) bool {
	for _, r := range held {
		if allowed[r] {
			return true
		}
	}
	return false
}

// requireRoles checks the caller has at least one of the `allowed` roles
// in the workspace. Returns ErrForbidden when no match.
// Membership is enforced because ResolveUserRoles only returns roles when
// the user actually has assignments — a non-member has empty roles, which
// fails hasAny() naturally.
func (s *Service) requireRoles(ctx context.Context, workspaceID, userID int64, allowed map[string]bool) error {
	rr, err := s.roles.ResolveUserRoles(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if !hasAny(rr.Roles, allowed) {
		return ErrForbidden
	}
	return nil
}

func (s *Service) Create(ctx context.Context, workspaceID, userID int64, in CreateInput) (*Document, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if err := s.requireRoles(ctx, workspaceID, userID, writeRoles); err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, workspaceID, in)
}

func (s *Service) Get(ctx context.Context, docID, userID int64) (*Document, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	return doc, nil
}

func (s *Service) ListForWorkspace(ctx context.Context, workspaceID, userID int64) ([]*Document, error) {
	// Read role check first; gives empty array for pure 'user' role.
	rr, err := s.roles.ResolveUserRoles(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	if !hasAny(rr.Roles, readRoles) {
		// Distinguish non-member (no membership = forbidden) from
		// member-but-only-'user' (return empty, which is the visibility rule).
		// `ResolveUserRoles` returns empty for both, so we need an extra hint.
		// Approach: if user has ANY assigned role (including bare 'user'),
		// the workspace is "visible" → return empty list. Otherwise 403.
		// `user` is a valid role per Plan 1's validRoles; check held includes it.
		if len(rr.Roles) == 0 {
			return nil, ErrForbidden
		}
		// Member with non-read roles only (e.g., pure 'user').
		return []*Document{}, nil
	}
	return s.repo.ListForWorkspace(ctx, workspaceID)
}

func (s *Service) Update(ctx context.Context, docID, userID int64, in UpdateInput) (*Document, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, writeRoles); err != nil {
		return nil, err
	}
	if in.Title != nil {
		if err := s.repo.UpdateTitle(ctx, docID, *in.Title); err != nil {
			return nil, err
		}
	}
	return s.repo.Get(ctx, docID)
}

// Delete (soft) — caller must be admin_sp3 OR be the document creator.
func (s *Service) Delete(ctx context.Context, docID, userID int64) error {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return err
	}
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil {
		return err
	}
	allowed := hasAny(rr.Roles, deleteRoles)
	if !allowed && (doc.CreatedBy == nil || *doc.CreatedBy != userID) {
		return ErrForbidden
	}
	return s.repo.Archive(ctx, docID)
}

// CollabVerification is the data returned to Hocuspocus after a session +
// permission check has succeeded (or been bumped from editor → viewer).
type CollabVerification struct {
	UserID      int64  `json:"user_id"`
	Mode        string `json:"mode"`         // "editor" | "viewer"
	DisplayName string `json:"display_name"`
	Color       string `json:"color"`
}

// VerifyCollabConnection runs Hocuspocus's session+permission verification
// flow. Returns the verification payload OR a typed error mapped by the
// handler to HTTP status (401/403/404).
func (s *Service) VerifyCollabConnection(ctx context.Context, docID, userID int64, displayName string) (*CollabVerification, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }

	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil { return nil, err }

	current, err := s.repo.GetEditorCount(ctx, docID)
	if err != nil { return nil, err }

	mode, allow := decideMode(rr.Roles, current)
	if !allow { return nil, ErrForbidden }

	if mode == "editor" {
		// Atomic check-and-increment — race-safe under SELECT FOR UPDATE.
		_, ok, err := s.repo.TryIncrementEditorCount(ctx, docID)
		if err != nil { return nil, err }
		if !ok {
			// Race: someone took the last slot between GetEditorCount and increment.
			mode = "viewer"
		}
	}

	return &CollabVerification{
		UserID:      userID,
		Mode:        mode,
		DisplayName: displayName,
		Color:       pickColor(userID),
	}, nil
}

// ReleaseCollabEditor decrements the editor count for the document.
// Idempotent — no error if count is already zero.
func (s *Service) ReleaseCollabEditor(ctx context.Context, docID int64) error {
	return s.repo.DecrementEditorCount(ctx, docID)
}

// ReconcileEditorCounts is called by the periodic heartbeat from Hocuspocus
// with the authoritative list of active editor sessions per document. Any
// document with stale counts (e.g. Hocuspocus restarted) is reset.
func (s *Service) ReconcileEditorCounts(ctx context.Context, counts map[int64]int) error {
	for docID, count := range counts {
		if err := s.repo.ResetEditorCount(ctx, docID, count); err != nil {
			return err
		}
	}
	return nil
}

// pickColor returns a deterministic hex color from a small palette indexed
// by userID — stable across sessions so the same user always gets the same
// cursor color.
func pickColor(userID int64) string {
	palette := []string{
		"#7c3aed", "#0ea5e9", "#22c55e", "#f59e0b", "#ef4444",
		"#ec4899", "#14b8a6", "#8b5cf6", "#f97316", "#06b6d4",
	}
	if userID < 0 { userID = -userID }
	return palette[int(userID)%len(palette)]
}

// GetForLoad returns metadata + the Yjs state needed to bootstrap the editor.
// The cache+oplog chunks are merged via Hocuspocus into a single update so
// the client can apply it with one Y.applyUpdate call.
func (s *Service) GetForLoad(ctx context.Context, docID, userID int64) (*DocumentLoad, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	chunks, _, err := s.repo.LoadStateWithReplay(ctx, docID)
	if err != nil { return nil, err }
	if len(chunks) == 0 {
		return &DocumentLoad{Document: doc, YjsState: nil}, nil
	}
	mat, err := s.codec.Materialize(ctx, docID, chunks)
	if err != nil { return nil, fmt.Errorf("materialize: %w", err) }
	return &DocumentLoad{Document: doc, YjsState: mat.MergedState}, nil
}

func (s *Service) CreateSnapshot(ctx context.Context, docID, userID int64, in CreateSnapshotInput) (*Snapshot, error) {
	if in.Kind == "" { in.Kind = "manual" }
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, writeRoles); err != nil {
		return nil, err
	}
	chunks, lastUpdateID, err := s.repo.LoadStateWithReplay(ctx, docID)
	if err != nil { return nil, err }

	mat, err := s.codec.Materialize(ctx, docID, chunks)
	if err != nil { return nil, fmt.Errorf("materialize: %w", err) }

	return s.repo.CreateSnapshot(ctx, SnapshotInput{
		DocumentID: docID, TakenBy: userID, Kind: in.Kind, Label: in.Label,
		WorkflowStatus: doc.Status, YjsState: mat.MergedState, ContentJSON: mat.ContentJSON,
		LastUpdateID: lastUpdateID,
	})
}

func (s *Service) ListSnapshots(ctx context.Context, docID, userID int64, limit int) ([]SnapshotSummary, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	return s.repo.ListSnapshots(ctx, docID, limit)
}

func (s *Service) GetSnapshot(ctx context.Context, snapshotID, userID int64) (*Snapshot, error) {
	sn, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil { return nil, err }
	doc, err := s.repo.Get(ctx, sn.DocumentID)
	if err != nil { return nil, err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	return sn, nil
}

// RestoreFromSnapshot creates a NEW snapshot capturing the restored state.
// It does NOT rewrite history — the op log preserves every edit before
// the restore. The frontend re-loads the document, and Hocuspocus applies
// the restored state as a fresh Yjs update authored by the restoring user.
func (s *Service) RestoreFromSnapshot(ctx context.Context, snapshotID, userID int64) (*Snapshot, error) {
	sn, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil { return nil, err }
	doc, err := s.repo.Get(ctx, sn.DocumentID)
	if err != nil { return nil, err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, writeRoles); err != nil {
		return nil, err
	}
	label := "Restore dari snapshot #" + strconv.FormatInt(sn.ID, 10)
	return s.repo.CreateSnapshot(ctx, SnapshotInput{
		DocumentID:     doc.ID,
		TakenBy:        userID,
		Kind:           "manual",
		Label:          &label,
		WorkflowStatus: doc.Status,
		YjsState:       sn.YjsState,
		ContentJSON:    sn.ContentJSON,
		LastUpdateID:   nil,
	})
}

func (s *Service) GetPublished(ctx context.Context, docID, userID int64) (*Snapshot, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil { return nil, err }
	if len(rr.Roles) == 0 { return nil, ErrForbidden }
	return s.repo.GetLatestPublishedSnapshot(ctx, docID)
}

func (s *Service) ListPublished(ctx context.Context, docID, userID int64) ([]SnapshotSummary, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil { return nil, err }
	if len(rr.Roles) == 0 { return nil, ErrForbidden }
	return s.repo.ListPublishedSnapshots(ctx, docID)
}

func (s *Service) GetPublishedByID(ctx context.Context, snapshotID, userID int64) (*Snapshot, error) {
	sn, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil { return nil, err }
	if sn.WorkflowStatus != "approved" {
		// Hide non-approved snapshots as 404 for the published path
		return nil, ErrNotFound
	}
	doc, err := s.repo.Get(ctx, sn.DocumentID)
	if err != nil { return nil, err }
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil { return nil, err }
	if len(rr.Roles) == 0 { return nil, ErrForbidden }
	return sn, nil
}
