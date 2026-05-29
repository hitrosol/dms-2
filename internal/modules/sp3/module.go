// Package sp3 implements the Sistem Pengelolaan Panduan Perusahaan module.
// SP3 manages company policy/SOP/technical-guide documents on top of the
// DMS-2 core platform. This file is the module entrypoint following the
// modulekit.Module contract.
package sp3

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/modules/sp3/ack"
	"dms-2/internal/modules/sp3/analytics"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/comment"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/email"
	sp3import "dms-2/internal/modules/sp3/import"
	"dms-2/internal/modules/sp3/image"
	"dms-2/internal/modules/sp3/mention"
	sp3pdf "dms-2/internal/modules/sp3/pdf"
	"dms-2/internal/modules/sp3/search"
	"dms-2/internal/modules/sp3/team"
	"dms-2/internal/modules/sp3/template"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/modules/sp3/workflow_notify"
	"dms-2/internal/platform/modulekit"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type Module struct {
	deps modulekit.Deps

	wsSvc   *workspace.Service
	teamSvc *team.Service
	docSvc  *document.Service
	docRepo *document.Repository // promoted so MountRoutes can pass to comment.NewService

	mentionRepo      *mention.Repository
	mentionSvc       *mention.Service
	emailRepo        *email.Repository
	emailWorker      *email.Worker
	workflowNotifier *workflow_notify.Notifier
	auditSvc         *audit.Service

	importSvc    *sp3import.Service
	importWorker *sp3import.Worker

	// For the internal collab handler — instantiated in Boot, mounted via
	// MountInternalRoutes (called from cmd/server/main.go at root level).
	collabHandler *document.CollabHandler
}

func New() *Module { return &Module{} }

func (m *Module) Name() string        { return "sp3" }
func (m *Module) Version() string     { return "0.2.0" }
func (m *Module) DependsOn() []string { return []string{"core"} }

func (m *Module) Migrations() fs.FS {
	sub, _ := fs.Sub(migrationsFS, ".")
	return sub
}

func (m *Module) Permissions() []modulekit.Permission  { return permissionCatalog }
func (m *Module) MenuItems() []modulekit.MenuItem      { return menuCatalog }
func (m *Module) Settings() []modulekit.SettingDefault { return settingsCatalog }

func (m *Module) Boot(ctx context.Context, deps modulekit.Deps) error {
	m.deps = deps

	// Audit infrastructure — must precede services that depend on it.
	m.auditSvc = audit.NewService(audit.NewRepository(deps.DB), email.NewDBResolver(deps.DB))

	wsRepo := workspace.NewRepository(deps.DB)
	m.wsSvc = workspace.NewService(wsRepo, wsAuditLogger{svc: m.auditSvc})

	teamRepo := team.NewRepository(deps.DB)
	m.teamSvc = team.NewService(teamRepo)

	m.docRepo = document.NewRepository(deps.DB)
	docCodec := document.NewHTTPYjsCodec()

	// Email outbox + worker
	coalesceWin := time.Duration(envInt("EMAIL_COALESCE_WINDOW_SEC", 60)) * time.Second
	m.emailRepo = email.NewRepository(deps.DB, coalesceWin)
	sender := email.NewSender(email.SMTPConfig{
		Host:     os.Getenv("SMTP_HOST"),
		Port:     envInt("SMTP_PORT", 587),
		User:     os.Getenv("SMTP_USER"),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     envDef("SMTP_FROM", "noreply@dms.local"),
		UseTLS:   os.Getenv("SMTP_TLS") != "false",
	})
	resolver := email.NewDBResolver(deps.DB)
	m.emailWorker = email.NewWorker(
		m.emailRepo,
		sender,
		resolver,
		time.Duration(envInt("EMAIL_WORKER_INTERVAL_SEC", 5))*time.Second,
		coalesceWin,
		10,
	)

	// Workflow notifier (workflow state-change emails + WS pushes)
	appBaseURL := envDef("APP_BASE_URL", "http://localhost:5173")
	m.workflowNotifier = workflow_notify.NewNotifier(
		m.wsSvc,                      // ResolveRoleMembers
		m.emailRepo,                  // Enqueue
		email.NewDBResolver(deps.DB), // ResolveEmail + ResolveUsername
		appBaseURL,
	)

	// docSvc wired after workflowNotifier + auditSvc so the real deps are passed.
	m.docSvc = document.NewService(m.docRepo, m.wsSvc, docCodec, m.workflowNotifier, docAuditLogger{svc: m.auditSvc})

	sessRepo := session.NewRepository(deps.DB)
	userRepo := user.NewRepository(deps.DB)
	m.collabHandler = document.NewCollabHandler(m.docSvc, sessRepo, userRepo)

	// Mention repo + service
	m.mentionRepo = mention.NewRepository(deps.DB)
	m.mentionSvc = mention.NewService(m.mentionRepo, m.docRepo, m.wsSvc)

	// Wire collab handler with real mention deps. mentionRepoAdapter bridges the
	// string-typed mentionApplier interface in the document package to the typed
	// SourceType in the mention package (avoids import cycle).
	m.collabHandler.SetMentionDeps(m.wsSvc, mentionRepoAdapter{r: m.mentionRepo}, m.emailRepo)

	// PDF import infrastructure (F17)
	importRepo := sp3import.NewRepository(deps.DB)
	searchSync := document.NewSearchSync(deps.DB)
	m.docSvc.SetSearchSync(searchSync) // body_text sync at snapshot time

	// PDF export: reuse the same sidecar codec; image dir mirrors image.Handler.
	imgDir := os.Getenv("SP3_UPLOAD_DIR")
	if imgDir == "" {
		imgDir = "./data/sp3-uploads"
	}
	m.docSvc.SetPDFRenderer(docCodec, imgDir)
	audAdapter := importAuditAdapter{audit: m.auditSvc}

	m.importSvc = sp3import.NewService(
		importRepo,
		importDocCreatorAdapter{docSvc: m.docSvc},
		importRoleAdapter{ws: m.wsSvc},
		audAdapter,
		envDef("SP3_IMPORT_STORAGE_DIR", "data/sp3/import"),
		envInt("SP3_IMPORT_MAX_PDF_MB", 50),
	)
	docAdapter := importDocAdapter{docSvc: m.docSvc, codec: docCodec, db: deps.DB}
	m.importWorker = sp3import.NewWorker(importRepo, docAdapter, searchSync, audAdapter)

	return nil
}

// wsAuditLogger adapts audit.Service → workspace.AuditLogger.
type wsAuditLogger struct{ svc *audit.Service }

func (a wsAuditLogger) Log(ctx context.Context, e workspace.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID:  e.WorkspaceID,
		DocumentID:   e.DocumentID,
		Action:       e.Action,
		TargetKind:   e.TargetKind,
		TargetID:     e.TargetID,
		Metadata:     e.Metadata,
		Success:      e.Success,
		ErrorMessage: e.ErrorMessage,
	})
}

// docAuditLogger adapts audit.Service → document.AuditLogger.
type docAuditLogger struct{ svc *audit.Service }

func (a docAuditLogger) Log(ctx context.Context, e document.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID:  e.WorkspaceID,
		DocumentID:   e.DocumentID,
		Action:       e.Action,
		TargetKind:   e.TargetKind,
		TargetID:     e.TargetID,
		Metadata:     e.Metadata,
		Success:      e.Success,
		ErrorMessage: e.ErrorMessage,
	})
}

// auditAuthzAdapter satisfies audit.Authorizer using workspace.Service + docRepo.
type auditAuthzAdapter struct {
	ws      *workspace.Service
	docRepo *document.Repository
}

func (a auditAuthzAdapter) IsSuperuser(_ context.Context, _ int64) (bool, error) {
	// SP3 has no superuser concept yet; admin_sp3 via AdminWorkspaces covers global.
	return false, nil
}

func (a auditAuthzAdapter) IsWorkspaceMember(ctx context.Context, ws, uid int64) (bool, error) {
	return a.ws.IsWorkspaceMember(ctx, ws, uid)
}

func (a auditAuthzAdapter) HasAnyRole(ctx context.Context, ws, uid int64, roles []string) (bool, error) {
	res, err := a.ws.ResolveUserRoles(ctx, ws, uid)
	if err != nil { return false, err }
	for _, want := range roles {
		for _, have := range res.Roles {
			if want == have { return true, nil }
		}
	}
	return false, nil
}

func (a auditAuthzAdapter) AdminWorkspaces(ctx context.Context, uid int64) ([]int64, error) {
	all, err := a.ws.ListForUser(ctx, uid)
	if err != nil { return nil, err }
	var out []int64
	for _, w := range all {
		res, err := a.ws.ResolveUserRoles(ctx, w.ID, uid)
		if err != nil { continue }
		for _, r := range res.Roles {
			if r == "admin_sp3" {
				out = append(out, w.ID)
				break
			}
		}
	}
	return out, nil
}

func (a auditAuthzAdapter) DocWorkspace(ctx context.Context, docID int64) (int64, error) {
	doc, err := a.docRepo.Get(ctx, docID)
	if err != nil { return 0, err }
	return doc.WorkspaceID, nil
}

// analyticsAuthzAdapter satisfies analytics.Authorizer using workspace.Service.
type analyticsAuthzAdapter struct{ ws *workspace.Service }

func (a analyticsAuthzAdapter) HasAnyRole(ctx context.Context, ws, uid int64, roles []string) (bool, error) {
	res, err := a.ws.ResolveUserRoles(ctx, ws, uid)
	if err != nil {
		return false, err
	}
	for _, want := range roles {
		for _, have := range res.Roles {
			if want == have {
				return true, nil
			}
		}
	}
	return false, nil
}

func (a analyticsAuthzAdapter) AdminWorkspaces(ctx context.Context, uid int64) ([]int64, error) {
	all, err := a.ws.ListForUser(ctx, uid)
	if err != nil {
		return nil, err
	}
	var out []int64
	for _, w := range all {
		res, err := a.ws.ResolveUserRoles(ctx, w.ID, uid)
		if err != nil {
			continue
		}
		for _, r := range res.Roles {
			if r == "admin_sp3" {
				out = append(out, w.ID)
				break
			}
		}
	}
	return out, nil
}

// ackAuditLogger adapts audit.Service → ack.AuditLogger.
type ackAuditLogger struct{ svc *audit.Service }

func (a ackAuditLogger) Log(ctx context.Context, e ack.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}

// templateAuditLogger adapts audit.Service → template.AuditLogger.
type templateAuditLogger struct{ svc *audit.Service }

func (a templateAuditLogger) Log(ctx context.Context, e template.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}

// commentAuditLogger adapts audit.Service → comment.AuditLogger.
type commentAuditLogger struct{ svc *audit.Service }

func (a commentAuditLogger) Log(ctx context.Context, e comment.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}

// mentionRepoAdapter bridges the mention.Repository's typed SourceType
// signature to the document package's string-typed mentionApplier interface
// (document → mention import cycle prevents direct satisfaction).
type mentionRepoAdapter struct{ r *mention.Repository }

func (a mentionRepoAdapter) Apply(ctx context.Context, docID int64, sourceType string,
	sourceID int64, users []int64, by *int64,
) ([]int64, []int64, error) {
	return a.r.Apply(ctx, docID, mention.SourceType(sourceType), sourceID, users, by)
}

// templateAuth adapts workspace.Service → template.Authorizer.
// Drafter+ (drafter, reviewer, approver, admin_sp3) can write templates.
// Any workspace member can read them.
type templateAuth struct{ ws *workspace.Service }

func (a templateAuth) CanRead(ctx context.Context, userID, workspaceID int64) (bool, error) {
	return a.ws.IsWorkspaceMember(ctx, workspaceID, userID)
}

func (a templateAuth) CanWrite(ctx context.Context, userID, workspaceID int64) (bool, error) {
	res, err := a.ws.ResolveUserRoles(ctx, workspaceID, userID)
	if err != nil {
		return false, err
	}
	for _, r := range res.Roles {
		switch r {
		case "drafter", "reviewer", "approver", "admin_sp3":
			return true, nil
		}
	}
	return false, nil
}

// envInt + envDef are Boot-local helpers to read env vars with fallback defaults.
func envInt(name string, dflt int) int {
	v := os.Getenv(name)
	if v == "" {
		return dflt
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return dflt
	}
	return n
}

func envDef(name, dflt string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return dflt
}

func (m *Module) MountRoutes(r chi.Router) {
	wsHandler := workspace.NewHandler(m.wsSvc)
	teamHandler := team.NewHandler(m.teamSvc)
	docHandler := document.NewHandler(m.docSvc)
	imgHandler := image.NewHandler()
	pdfHandler := sp3pdf.NewHandler()
	commentRepo := comment.NewRepository(m.deps.DB)
	commentSvc := comment.NewService(commentRepo, m.docRepo, m.wsSvc, m.mentionRepo, m.emailRepo, m.wsSvc, commentAuditLogger{svc: m.auditSvc})
	commentHandler := comment.NewHandler(commentSvc)

	mentionHandler := mention.NewHandler(m.mentionSvc)

	ackRepo := ack.NewRepository(m.deps.DB)
	ackSvc := ack.NewService(ackRepo, m.docRepo, m.wsSvc, ackAuditLogger{svc: m.auditSvc})
	ackHandler := ack.NewHandler(ackSvc)

	tplRepo := template.NewRepository(m.deps.DB)
	tplSvc := template.NewService(tplRepo, templateAuth{ws: m.wsSvc}, templateAuditLogger{svc: m.auditSvc})
	tplHandler := template.NewHandler(tplSvc)

	// modulekit.MountAll already wraps non-core modules in r.Route("/" + mod.Name()),
	// so this handler is invoked with `r` already scoped under /sp3.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth)

		// Document workspace-scoped routes (/sp3/workspace/{id}/document) and
		// template routes (/sp3/workspace/{id}/template) are nested into the
		// workspace handler's existing /{id} group via extension callbacks to
		// avoid a chi parallel-Route collision.
		importHandler := sp3import.NewHandler(m.importSvc)
		searchSvc := search.NewService(m.deps.DB, importSearchRoleAdapter{ws: m.wsSvc})
		searchHandler := search.NewHandler(searchSvc)

		wsHandler.Mount(r,
			docHandler.MountWorkspaceScoped,
			tplHandler.MountWorkspaceScoped,
			importHandler.MountWorkspaceScoped,
			searchHandler.MountWorkspaceScoped,
		)

		// Global cross-workspace search: GET /sp3/search?q=…
		// Filters by sp3_workspace_member so users only see docs from
		// workspaces they belong to.
		searchHandler.MountGlobal(r)

		// Favorited documents across workspaces: GET /sp3/favorites/documents
		docHandler.MountFavorites(r)

		// Doc-scoped: /sp3/import/{docID}/file
		importHandler.MountDocScoped(r)

		teamHandler.Mount(r)

		// Document by-id routes:
		//   GET/PATCH/DELETE /sp3/document/{id}
		//   GET /sp3/document/{id}/revision[/{rid}]
		//   GET/POST /sp3/document/{id}/comment
		r.Route("/document/{id}", func(rr chi.Router) {
			docHandler.MountDocumentRoutes(rr)
			commentHandler.MountDocumentScoped(rr)
			ackHandler.MountDocumentScoped(rr)
			mentionHandler.MountDocumentScoped(rr)
		})

		// Comment mutation routes (PATCH, DELETE):
		//   PATCH  /sp3/comment/{cid}
		//   DELETE /sp3/comment/{cid}
		commentHandler.MountCommentScoped(r)

		// Mention mark-seen route:
		//   POST /sp3/mentions/{id}/seen
		mentionHandler.MountRootScoped(r)

		// Inline image upload + serve:
		//   POST /sp3/image
		//   GET  /sp3/image/{filename}
		imgHandler.Mount(r)

		// Inline PDF embed upload + serve:
		//   POST /sp3/pdf
		//   GET  /sp3/pdf/{filename}
		pdfHandler.Mount(r)

		// Audit log query endpoint:
		//   GET /sp3/audit
		auditRepo := audit.NewRepository(m.deps.DB)
		auditHandler := audit.NewHandler(auditRepo, auditAuthzAdapter{ws: m.wsSvc, docRepo: m.docRepo})
		auditHandler.Mount(r)

		// Analytics endpoints:
		//   GET /sp3/analytics/...
		analyticsRepo := analytics.NewRepository(m.deps.DB)
		analyticsSvc := analytics.NewService(analyticsRepo, analyticsAuthzAdapter{ws: m.wsSvc})
		analyticsHandler := analytics.NewHandler(analyticsSvc)
		analyticsHandler.Mount(r)
	})
}

// MountInternalRoutes mounts the Hocuspocus-facing internal endpoints. Caller
// is responsible for applying the InternalTokenMiddleware before calling this
// (the router passed here is already protected).
//
// Mounted paths (relative to caller's router): /verify, /release, /heartbeat.
func (m *Module) MountInternalRoutes(r chi.Router) {
	m.collabHandler.Mount(r)
}

// StartBackground starts long-lived goroutines (email worker etc). Returns a
// stop function that cancels those goroutines. Should be called once after Boot;
// defer the returned stop.
func (m *Module) StartBackground(ctx context.Context) func() {
	stopEmail := func() {}
	if m.emailWorker != nil {
		stopEmail = m.emailWorker.Start(ctx)
	}
	stopImport := func() {}
	if m.importWorker != nil {
		stopImport = m.importWorker.Start(ctx)
	}
	return func() {
		stopImport()
		stopEmail()
	}
}

// importDocCreatorAdapter implements sp3import.DocCreator using document.Service.
type importDocCreatorAdapter struct{ docSvc *document.Service }

func (a importDocCreatorAdapter) Create(ctx context.Context, wsID, uid int64, title, docType string) (int64, error) {
	doc, err := a.docSvc.Create(ctx, wsID, uid, document.CreateInput{Title: title, Type: docType})
	if err != nil {
		return 0, err
	}
	return doc.ID, nil
}

// importRoleAdapter implements sp3import.RoleChecker using workspace.Service.
type importRoleAdapter struct{ ws *workspace.Service }

func (a importRoleAdapter) HasAnyRole(ctx context.Context, wsID, uid int64, roles []string) (bool, error) {
	res, err := a.ws.ResolveUserRoles(ctx, wsID, uid)
	if err != nil {
		return false, err
	}
	for _, want := range roles {
		for _, have := range res.Roles {
			if want == have {
				return true, nil
			}
		}
	}
	return false, nil
}

// importAuditAdapter satisfies sp3import.ImportLogger by relaying to audit.Service.
type importAuditAdapter struct{ audit *audit.Service }

func (a importAuditAdapter) Log(ctx context.Context, action string, docID int64, metadata map[string]any) {
	if a.audit == nil {
		return
	}
	a.audit.Log(ctx, audit.Entry{
		DocumentID: &docID,
		Action:     action,
		TargetKind: "import",
		TargetID:   &docID,
		Metadata:   metadata,
	})
}

// importDocAdapter implements sp3import.DocStore (worker side).
// Body lives in Yjs (collab sidecar). The worker seeds the empty doc by:
//   1. Asking the sidecar to build a fresh Y.Doc from extracted TipTap JSON
//      and return its encoded update binary (codec.Seed).
//   2. INSERT-ing that binary into sp3_document_yjs_update. The editor's
//      next GetForLoad picks it up via LoadStateWithReplay.
//
// This runs once per import. If a user already touched the doc (oplog
// non-empty) the seed would clobber that — guard at INSERT time.
type importDocAdapter struct {
	docSvc *document.Service
	codec  *document.HTTPYjsCodec
	db     *pgxpool.Pool
}

func (a importDocAdapter) UpdateBodyJSON(ctx context.Context, docID, userID int64, body json.RawMessage) error {
	if len(body) == 0 {
		return nil
	}
	update, err := a.codec.Seed(ctx, body)
	if err != nil {
		return fmt.Errorf("seed yjs: %w", err)
	}
	if len(update) == 0 {
		return nil
	}
	// Skip if the doc already has live edits — never overwrite user content.
	var existing int
	if err := a.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM sp3_document_yjs_update WHERE document_id = $1 LIMIT 1`,
		docID).Scan(&existing); err != nil {
		return fmt.Errorf("check existing updates: %w", err)
	}
	if existing > 0 {
		return nil
	}
	if _, err := a.db.Exec(ctx,
		`INSERT INTO sp3_document_yjs_update (document_id, user_id, update_data, byte_len)
		 VALUES ($1, $2, $3, $4)`,
		docID, userID, update, len(update)); err != nil {
		return fmt.Errorf("insert yjs seed: %w", err)
	}
	if _, err := a.db.Exec(ctx,
		`UPDATE sp3_document SET updated_at = now() WHERE id = $1`, docID); err != nil {
		return fmt.Errorf("touch doc: %w", err)
	}
	return nil
}

func (a importDocAdapter) TransitionToApproved(ctx context.Context, docID, uid int64, note string) error {
	doc, err := a.docSvc.GetByID(ctx, docID)
	if err != nil {
		return err
	}
	_, err = a.docSvc.TransitionDoc(ctx, doc.WorkspaceID, docID, uid, "approved", note)
	return err
}

// importSearchRoleAdapter implements search.RoleChecker.
type importSearchRoleAdapter struct{ ws *workspace.Service }

func (a importSearchRoleAdapter) IsWorkspaceMember(ctx context.Context, wsID, uid int64) (bool, error) {
	return a.ws.IsWorkspaceMember(ctx, wsID, uid)
}

func init() { modulekit.Register(New()) }
