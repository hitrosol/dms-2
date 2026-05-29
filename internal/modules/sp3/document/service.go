package document

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"

	"dms-2/internal/modules/sp3/numbering"
	"dms-2/internal/modules/sp3/workflow_notify"
	"dms-2/internal/modules/sp3/workspace"
)

var (
	ErrForbidden          = errors.New("document: forbidden")
	ErrInvalidInput       = errors.New("document: invalid input")
	ErrWorkspaceNotFound  = errors.New("document: workspace not found")
	ErrTransitionConflict = errors.New("document: status changed concurrently")
)

// TransitionResult is the payload returned after a successful transition.
type TransitionResult struct {
	Document *Document `json:"document"`
	Snapshot *Snapshot `json:"snapshot"`
}

// AvailableTransitions describes which transitions the caller may trigger from
// the current state.
type AvailableTransitions struct {
	CurrentStatus string       `json:"current_status"`
	Available     []Transition `json:"available"`
}

// effectiveViewerKind classifies a workspace-member's roles for visibility:
//
//	"biasa"   — only "user" role (or empty); strictly read-only, sees only approved
//	"working" — has at least one role beyond "user" (drafter/reviewer/approver/admin_sp3)
func effectiveViewerKind(roles []string) string {
	for _, r := range roles {
		if r != "user" {
			return "working"
		}
	}
	return "biasa"
}

// Roles that allow VIEWING documents in a workspace.
var readRoles = map[string]bool{
	"user": true, "drafter": true, "reviewer": true, "approver": true, "admin_sp3": true,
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
	MaterializeDiff(ctx context.Context, chunks, prevChunks [][]byte, authors map[int64]AuthorInfo) (json.RawMessage, error)
}

// WorkflowNotifier is the narrow surface document.Service uses to fire
// transition emails (F15). Implemented by *workflow_notify.Notifier. May be
// nil — Service treats nil as "no email", useful for tests and phased rollout.
type WorkflowNotifier interface {
	OnTransition(ctx context.Context, doc workflow_notify.DocLike, from, to string, actorUserID int64, note string)
}

// AuditLogger is the narrow contract for emitting audit events from this
// service. Wired in module.go to the concrete audit.Service. May be nil
// (tests).
type AuditLogger interface {
	Log(ctx context.Context, entry AuditEntry)
}

// AuditEntry mirrors audit.Entry but is declared locally so the document
// package doesn't import audit (and avoids a cycle).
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

// PDFRenderer turns materialized TipTap JSON + page metadata into PDF bytes.
// Implemented by HTTPYjsCodec.RenderPDF; nil disables export (returns error).
type PDFRenderer interface {
	RenderPDF(ctx context.Context, contentJSON json.RawMessage, meta PDFMeta) ([]byte, error)
}

// docLikeAdapter wraps *Document to satisfy workflow_notify.DocLike. Defined
// here (not in workflow_notify) to keep the dependency direction
// document → workflow_notify (which is also the direction the spec wants).
type docLikeAdapter struct{ doc *Document }

func (a docLikeAdapter) ID() int64          { return a.doc.ID }
func (a docLikeAdapter) WorkspaceID() int64 { return a.doc.WorkspaceID }
func (a docLikeAdapter) Title() string      { return a.doc.Title }
func (a docLikeAdapter) CreatedBy() int64 {
	if a.doc.CreatedBy == nil {
		return 0
	}
	return *a.doc.CreatedBy
}

type Service struct {
	repo       *Repository
	roles      RoleResolver
	codec      Materializer
	pdf        PDFRenderer // may be nil — export returns ErrInvalidInput when nil
	imageDir   string      // dir backing /api/v1/sp3/image, for asset inlining
	notifier   WorkflowNotifier // may be nil — no-op when nil
	auditLog   AuditLogger      // may be nil — no-op when nil (tests)
	searchSync *SearchSync      // may be nil — no-op when nil (tests)
	validate   *validator.Validate
}

func NewService(repo *Repository, roles RoleResolver, codec Materializer, notifier WorkflowNotifier, auditLog AuditLogger) *Service {
	return &Service{
		repo:     repo,
		roles:    roles,
		codec:    codec,
		notifier: notifier,
		auditLog: auditLog,
		validate: validator.New(validator.WithRequiredStructEnabled()),
	}
}

// SetSearchSync wires the FTS body-text syncer. Optional — when nil the
// service simply skips body-text upserts. Kept out of NewService so the
// existing call sites and tests don't churn.
func (s *Service) SetSearchSync(ss *SearchSync) { s.searchSync = ss }

// SetPDFRenderer wires the PDF render backend and the image-asset directory
// used to inline images into the exported PDF. Kept out of NewService so
// existing call sites and tests don't churn.
func (s *Service) SetPDFRenderer(p PDFRenderer, imageDir string) {
	s.pdf = p
	s.imageDir = imageDir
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

// emitAudit is a thin helper that no-ops when auditLog is nil (tests).
func (s *Service) emitAudit(ctx context.Context, e AuditEntry) {
	if s.auditLog == nil {
		return
	}
	if e.ErrorMessage == "" {
		e.Success = true
	}
	s.auditLog.Log(ctx, e)
}

func (s *Service) Create(ctx context.Context, workspaceID, userID int64, in CreateInput) (*Document, error) {
	if err := s.validate.Struct(&in); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if err := s.requireRoles(ctx, workspaceID, userID, writeRoles); err != nil {
		return nil, err
	}
	doc, err := s.repo.Create(ctx, workspaceID, in)
	if err != nil {
		return nil, err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID,
		DocumentID:  &doc.ID,
		Action:      "doc.create",
		TargetKind:  "document",
		TargetID:    &doc.ID,
		Metadata:    map[string]any{"title": doc.Title, "type": doc.Type},
	})
	return doc, nil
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

// GetByID fetches a document without role checks. For internal/sidecar callers
// that are already authenticated via InternalTokenMiddleware.
func (s *Service) GetByID(ctx context.Context, docID int64) (*Document, error) {
	return s.repo.Get(ctx, docID)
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
	return s.repo.ListForWorkspace(ctx, workspaceID, userID)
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
	oldTitle := doc.Title
	if in.Title != nil {
		if err := s.repo.UpdateTitle(ctx, docID, *in.Title); err != nil {
			return nil, err
		}
	}
	updated, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if in.Title != nil && *in.Title != oldTitle {
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &updated.WorkspaceID,
			DocumentID:  &updated.ID,
			Action:      "doc.rename",
			TargetKind:  "document",
			TargetID:    &updated.ID,
			Metadata:    map[string]any{"old": oldTitle, "new": *in.Title},
		})
	}
	return updated, nil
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
	if err := s.repo.Archive(ctx, docID); err != nil {
		return err
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID,
		DocumentID:  &docID,
		Action:      "doc.archive",
		TargetKind:  "document",
		TargetID:    &docID,
	})
	return nil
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
//
// Quota semantics: one slot per unique user, not per connection. A user
// opening the same doc in multiple tabs reuses their existing slot.
func (s *Service) VerifyCollabConnection(ctx context.Context, docID, userID int64, displayName string) (*CollabVerification, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }

	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil { return nil, err }

	var mode string
	switch PermissionTierForStatus(rr.Roles, doc.Status) {
	case "writer":
		ok, err := s.repo.ClaimEditorSlot(ctx, docID, userID)
		if err != nil { return nil, err }
		if ok {
			mode = "editor"
		} else {
			mode = "viewer"
		}
	case "viewer":
		mode = "viewer"
	default:
		return nil, ErrForbidden
	}

	return &CollabVerification{
		UserID:      userID,
		Mode:        mode,
		DisplayName: displayName,
		Color:       pickColor(userID),
	}, nil
}

// ReleaseCollabEditor drops one connection for (docID, userID). The user
// keeps their slot until their last tab disconnects.
func (s *Service) ReleaseCollabEditor(ctx context.Context, docID, userID int64) error {
	return s.repo.ReleaseEditorSlot(ctx, docID, userID)
}

// ReconcileEditorSessions is called by the periodic heartbeat from
// Hocuspocus with the authoritative per-doc, per-user connection map.
// Anything not present is purged. Recovers from sidecar restarts and
// missed onDisconnect callbacks.
func (s *Service) ReconcileEditorSessions(ctx context.Context, sessions map[int64]map[int64]int) error {
	return s.repo.ReconcileEditorSessions(ctx, sessions)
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

	snap, err := s.repo.CreateSnapshot(ctx, SnapshotInput{
		DocumentID: docID, TakenBy: userID, Kind: in.Kind, Label: in.Label,
		WorkflowStatus: doc.Status, YjsState: mat.MergedState, ContentJSON: mat.ContentJSON,
		LastUpdateID: lastUpdateID,
	})
	if err != nil { return nil, err }
	s.syncSearchText(ctx, docID, mat.ContentJSON)
	return snap, nil
}

// CreateAutoSnapshot is invoked by the collab sidecar after a debounce
// period of editor inactivity. Bypasses role checks (system-initiated) and
// no-ops if the latest snapshot already covers the current state.
func (s *Service) CreateAutoSnapshot(ctx context.Context, docID, userID int64) (*Snapshot, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }
	chunks, lastUpdateID, err := s.repo.LoadStateWithReplay(ctx, docID)
	if err != nil { return nil, err }
	if lastUpdateID == nil { return nil, nil } // empty doc, nothing to snapshot

	prev, err := s.repo.LatestSnapshotUpdateID(ctx, docID)
	if err != nil { return nil, err }
	if prev == *lastUpdateID { return nil, nil } // already covered

	mat, err := s.codec.Materialize(ctx, docID, chunks)
	if err != nil { return nil, fmt.Errorf("materialize: %w", err) }
	snap, err := s.repo.CreateSnapshot(ctx, SnapshotInput{
		DocumentID: docID, TakenBy: userID, Kind: "auto", Label: nil,
		WorkflowStatus: doc.Status,
		YjsState:       mat.MergedState,
		ContentJSON:    mat.ContentJSON,
		LastUpdateID:   lastUpdateID,
	})
	if err != nil { return nil, err }
	s.syncSearchText(ctx, docID, mat.ContentJSON)
	return snap, nil
}

// syncSearchText pushes the materialized body text into sp3_document_search
// so FTS body queries work. Best-effort: failure is logged but doesn't
// fail the surrounding snapshot operation.
func (s *Service) syncSearchText(ctx context.Context, docID int64, body json.RawMessage) {
	if s.searchSync == nil || len(body) == 0 {
		return
	}
	if err := s.searchSync.SyncFromBodyJSON(ctx, docID, body); err != nil {
		slog.Warn("sp3 search sync failed", "doc_id", docID, "err", err)
	}
}

// UpdateSnapshotLabel renames or unlabels (when label is nil/empty) a snapshot.
// Requires writer role on the doc's workspace — the action is auditable.
func (s *Service) UpdateSnapshotLabel(ctx context.Context, snapshotID, userID int64, label *string) error {
	sn, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil { return err }
	doc, err := s.repo.Get(ctx, sn.DocumentID)
	if err != nil { return err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, writeRoles); err != nil {
		return err
	}
	if label != nil && *label == "" { label = nil }
	return s.repo.UpdateSnapshotLabel(ctx, snapshotID, label)
}

func (s *Service) ListSnapshots(ctx context.Context, docID, userID int64, limit int) ([]SnapshotSummary, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil { return nil, err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	return s.repo.ListSnapshots(ctx, docID, limit)
}

// SnapshotDiff is the per-author annotated view of a snapshot's content,
// computed against the immediately-preceding snapshot. Inserted text runs
// carry a diffNew mark with the author's username + color so the frontend
// can highlight them.
type SnapshotDiff struct {
	Snapshot    *Snapshot       `json:"snapshot"`
	ContentJSON json.RawMessage `json:"content_json"`
}

func (s *Service) GetSnapshotDiff(ctx context.Context, snapshotID, userID int64) (*SnapshotDiff, error) {
	sn, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil { return nil, err }
	doc, err := s.repo.Get(ctx, sn.DocumentID)
	if err != nil { return nil, err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}

	prev, err := s.repo.GetPreviousSnapshot(ctx, snapshotID)
	if err != nil { return nil, err }

	clientMap, err := s.repo.ListClientUserMap(ctx, sn.DocumentID)
	if err != nil { return nil, err }
	authors := make(map[int64]AuthorInfo, len(clientMap))
	for cid, ca := range clientMap {
		authors[cid] = AuthorInfo{
			UserID:   ca.UserID,
			Username: ca.Username,
			Color:    pickColor(ca.UserID),
		}
	}

	chunks := [][]byte{}
	if len(sn.YjsState) > 0 { chunks = append(chunks, sn.YjsState) }
	prevChunks := [][]byte{}
	if prev != nil && len(prev.YjsState) > 0 { prevChunks = append(prevChunks, prev.YjsState) }

	enriched, err := s.codec.MaterializeDiff(ctx, chunks, prevChunks, authors)
	if err != nil { return nil, fmt.Errorf("materialize diff: %w", err) }

	// Strip yjs_state from the snapshot we hand back — caller only needs the
	// metadata + the enriched content.
	out := *sn
	out.YjsState = nil
	return &SnapshotDiff{Snapshot: &out, ContentJSON: enriched}, nil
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

// PDFExport is the result of an export: the PDF bytes plus a suggested
// download filename.
type PDFExport struct {
	Data     []byte
	Filename string
}

// statusLabelForFile maps a workflow status to a short filename token.
func statusLabelForFile(status string) string {
	switch status {
	case "draft":
		return "draft"
	case "in_review":
		return "review"
	case "pending_approval":
		return "pending"
	case "approved":
		return "approved"
	case "archived":
		return "archived"
	default:
		if status == "" {
			return "dokumen"
		}
		return status
	}
}

// slugify produces a filesystem-safe lowercase slug from a title.
func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "dokumen"
	}
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	return out
}

// ExportPDF materializes the live document and renders it to PDF. Watermark
// uses the document's current workflow status. Biasa viewers are blocked
// (they must export the published version instead).
func (s *Service) ExportPDF(ctx context.Context, docID, userID int64) (*PDFExport, error) {
	if s.pdf == nil {
		return nil, fmt.Errorf("%w: pdf export not configured", ErrInvalidInput)
	}
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	rr, err := s.roles.ResolveUserRoles(ctx, doc.WorkspaceID, userID)
	if err != nil {
		return nil, err
	}
	if effectiveViewerKind(rr.Roles) == "biasa" {
		return nil, ErrForbidden
	}

	chunks, _, err := s.repo.LoadStateWithReplay(ctx, docID)
	if err != nil {
		return nil, err
	}
	var content json.RawMessage = json.RawMessage(`{"type":"doc","content":[]}`)
	if len(chunks) > 0 {
		mat, err := s.codec.Materialize(ctx, docID, chunks)
		if err != nil {
			return nil, fmt.Errorf("materialize: %w", err)
		}
		content = mat.ContentJSON
	}
	content = InlineImageAssets(content, s.imageDir)

	meta := s.metaFor(ctx, doc, doc.Status, userID)
	data, err := s.pdf.RenderPDF(ctx, content, meta)
	if err != nil {
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
			Action: "doc.export_pdf", TargetKind: "document", TargetID: &doc.ID,
			ErrorMessage: err.Error(),
		})
		return nil, fmt.Errorf("render pdf: %w", err)
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: "doc.export_pdf", TargetKind: "document", TargetID: &doc.ID,
		Metadata: map[string]any{"status": doc.Status},
	})
	return &PDFExport{
		Data:     data,
		Filename: slugify(doc.Title) + "_" + statusLabelForFile(doc.Status) + "_" + time.Now().Format("20060102") + ".pdf",
	}, nil
}

// ExportSnapshotPDF renders a stored snapshot (any version) to PDF using its
// already-materialized content_json. Watermark uses the snapshot's status.
func (s *Service) ExportSnapshotPDF(ctx context.Context, snapshotID, userID int64) (*PDFExport, error) {
	if s.pdf == nil {
		return nil, fmt.Errorf("%w: pdf export not configured", ErrInvalidInput)
	}
	sn, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	doc, err := s.repo.Get(ctx, sn.DocumentID)
	if err != nil {
		return nil, err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	content := InlineImageAssets(sn.ContentJSON, s.imageDir)
	meta := s.metaFor(ctx, doc, sn.WorkflowStatus, userID)
	data, err := s.pdf.RenderPDF(ctx, content, meta)
	if err != nil {
		s.emitAudit(ctx, AuditEntry{
			WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
			Action: "doc.export_pdf", TargetKind: "snapshot", TargetID: &sn.ID,
			ErrorMessage: err.Error(),
		})
		return nil, fmt.Errorf("render pdf: %w", err)
	}
	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID, DocumentID: &doc.ID,
		Action: "doc.export_pdf", TargetKind: "snapshot", TargetID: &sn.ID,
		Metadata: map[string]any{"status": sn.WorkflowStatus, "snapshot_id": sn.ID},
	})
	return &PDFExport{
		Data:     data,
		Filename: slugify(doc.Title) + "_" + statusLabelForFile(sn.WorkflowStatus) + "_v" + strconv.FormatInt(sn.ID, 10) + ".pdf",
	}, nil
}

// metaFor assembles PDF page metadata, resolving the exporter's username.
func (s *Service) metaFor(ctx context.Context, doc *Document, status string, exporterID int64) PDFMeta {
	docNum := ""
	if doc.DocumentNumber != nil {
		docNum = *doc.DocumentNumber
	}
	return PDFMeta{
		Title:          doc.Title,
		DocumentNumber: docNum,
		Status:         status,
		ExporterName:   s.repo.GetUsername(ctx, exporterID),
		ExportDate:     time.Now().Format("2006-01-02 15:04"),
	}
}

// GetPreviousApprovedSnapshot returns the closest approved snapshot taken
// before snapshotID for the same document. Returns (nil, nil) when there is
// no prior approved version — the caller renders an empty-state. Used by the
// workflow audit UI to anchor a "what changed since the last approval" view.
// yjs_state is stripped from the response — only the materialized content
// matters for the audit diff and the binary payload is wasted bytes here.
func (s *Service) GetPreviousApprovedSnapshot(ctx context.Context, snapshotID, userID int64) (*Snapshot, error) {
	anchor, err := s.repo.GetSnapshot(ctx, snapshotID)
	if err != nil { return nil, err }
	doc, err := s.repo.Get(ctx, anchor.DocumentID)
	if err != nil { return nil, err }
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return nil, err
	}
	prev, err := s.repo.GetPreviousApprovedSnapshot(ctx, snapshotID)
	if err != nil || prev == nil { return prev, err }
	prev.YjsState = nil
	return prev, nil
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

// TransitionDoc moves a document from its current status to `to`, atomically:
//  1. Validates caller's workspace roles allow the transition.
//  2. Materializes current Yjs state to snapshot content.
//  3. In a single DB transaction: insert snapshot (kind='transition') +
//     UPDATE sp3_document.status WHERE status = currentStatus (optimistic
//     concurrency); on row-count 0 → ErrTransitionConflict.
//  4. Commits and returns updated doc + snapshot.
func (s *Service) TransitionDoc(ctx context.Context, workspaceID, docID, callerUserID int64, to, note string) (*TransitionResult, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if doc.WorkspaceID != workspaceID {
		return nil, ErrNotFound
	}

	resolved, err := s.roles.ResolveUserRoles(ctx, workspaceID, callerUserID)
	if err != nil {
		return nil, err
	}
	if !CanTransition(doc.Status, to, resolved.Roles) {
		return nil, ErrForbidden
	}

	if len(note) > 2000 {
		return nil, fmt.Errorf("%w: transition note too long", ErrInvalidInput)
	}

	// Materialize current Yjs state — mirrors CreateSnapshot's pattern.
	chunks, lastUpdateID, err := s.repo.LoadStateWithReplay(ctx, docID)
	if err != nil {
		return nil, err
	}
	mat, err := s.codec.Materialize(ctx, docID, chunks)
	if err != nil {
		return nil, fmt.Errorf("materialize: %w", err)
	}

	tx, err := s.repo.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("transition begin: %w", err)
	}
	defer tx.Rollback(ctx)

	var notePtr *string
	if note != "" {
		notePtr = &note
	}

	snap, err := s.repo.CreateSnapshotInTx(ctx, tx, SnapshotInput{
		DocumentID:     docID,
		TakenBy:        callerUserID,
		Kind:           "transition",
		Label:          nil,
		WorkflowStatus: to,
		YjsState:       mat.MergedState,
		ContentJSON:    mat.ContentJSON,
		LastUpdateID:   lastUpdateID,
		TransitionNote: notePtr,
	})
	if err != nil {
		return nil, err
	}

	ok, err := s.repo.UpdateStatus(ctx, tx, docID, doc.Status, to)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrTransitionConflict
	}

	// Auto-numbering: on first transition to 'approved', allocate the
	// per-(workspace, type, year) sequence and stamp the rendered number on
	// the document. Idempotent — once document_number is set, later cycles
	// (e.g., Revisi → Approve again) keep the same number.
	if to == "approved" && doc.DocumentNumber == nil {
		pattern, deptCode, err := s.repo.GetWorkspaceNumberingConfigTx(ctx, tx, doc.WorkspaceID)
		if err != nil {
			return nil, fmt.Errorf("numbering: %w", err)
		}
		now := time.Now()
		year := now.Year()
		counter, err := s.repo.AllocateNumberingCounterTx(ctx, tx, doc.WorkspaceID, doc.Type, year)
		if err != nil {
			return nil, fmt.Errorf("numbering: %w", err)
		}
		dept := ""
		if deptCode != nil {
			dept = *deptCode
		}
		number := numbering.Render(pattern, doc.Type, dept, year, int(now.Month()), counter)
		if err := s.repo.SetDocumentNumberTx(ctx, tx, docID, number); err != nil {
			return nil, fmt.Errorf("numbering: %w", err)
		}
	}

	// Capture FROM status before commit — doc.Status holds the pre-transition
	// value used as optimistic-concurrency precondition in UpdateStatus.
	fromStatus := doc.Status

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("transition commit: %w", err)
	}

	doc, err = s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}

	// F15: best-effort async fan-out of workflow email notifications.
	// Runs in background with a fresh context so the transition can return
	// immediately; errors are logged inside the notifier, never propagated.
	if s.notifier != nil {
		go s.notifier.OnTransition(
			context.Background(),
			docLikeAdapter{doc: doc},
			fromStatus,
			to,
			callerUserID,
			note,
		)
	}

	s.emitAudit(ctx, AuditEntry{
		WorkspaceID: &doc.WorkspaceID,
		DocumentID:  &doc.ID,
		Action:      "workflow.transition",
		TargetKind:  "document",
		TargetID:    &doc.ID,
		Metadata: map[string]any{
			"from": fromStatus,
			"to":   to,
			"note": note,
		},
	})

	return &TransitionResult{Document: doc, Snapshot: snap}, nil
}

// AvailableTransitions returns the legal next transitions for the caller given
// the document's current status and the caller's workspace roles.
func (s *Service) AvailableTransitions(ctx context.Context, workspaceID, docID, callerUserID int64) (*AvailableTransitions, error) {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if doc.WorkspaceID != workspaceID {
		return nil, ErrNotFound
	}

	resolved, err := s.roles.ResolveUserRoles(ctx, workspaceID, callerUserID)
	if err != nil {
		return nil, err
	}
	if len(resolved.Roles) == 0 {
		return nil, ErrForbidden
	}

	return &AvailableTransitions{
		CurrentStatus: doc.Status,
		Available:     AllowedTransitionsForRole(doc.Status, resolved.Roles),
	}, nil
}

// EffectiveViewerKind exposes the viewerKind classifier for handler use.
func (s *Service) EffectiveViewerKind(ctx context.Context, workspaceID, callerUserID int64) (string, error) {
	resolved, err := s.roles.ResolveUserRoles(ctx, workspaceID, callerUserID)
	if err != nil {
		return "", err
	}
	if len(resolved.Roles) == 0 {
		return "", ErrForbidden
	}
	return effectiveViewerKind(resolved.Roles), nil
}

// ListForWorkspaceByViewer dispatches to ListForWorkspace or ListForWorkspaceForBiasa
// based on the caller's effective viewer kind.
func (s *Service) ListForWorkspaceByViewer(ctx context.Context, workspaceID, callerUserID int64) ([]*Document, error) {
	kind, err := s.EffectiveViewerKind(ctx, workspaceID, callerUserID)
	if err != nil {
		return nil, err
	}
	if kind == "biasa" {
		return s.repo.ListForWorkspaceForBiasa(ctx, workspaceID)
	}
	return s.repo.ListForWorkspace(ctx, workspaceID, callerUserID)
}

// FavoriteDoc / UnfavoriteDoc toggle a per-user document favorite. Requires
// read access to the document's workspace.
func (s *Service) FavoriteDoc(ctx context.Context, docID, userID int64) error {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return err
	}
	return s.repo.AddFavorite(ctx, docID, userID)
}

func (s *Service) UnfavoriteDoc(ctx context.Context, docID, userID int64) error {
	doc, err := s.repo.Get(ctx, docID)
	if err != nil {
		return err
	}
	if err := s.requireRoles(ctx, doc.WorkspaceID, userID, readRoles); err != nil {
		return err
	}
	return s.repo.RemoveFavorite(ctx, docID, userID)
}

// ListFavoriteDocs returns the caller's favorited documents across workspaces
// they belong to. Per-user favorites + membership join gate access.
func (s *Service) ListFavoriteDocs(ctx context.Context, userID int64) ([]*Document, error) {
	return s.repo.ListFavorites(ctx, userID)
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
