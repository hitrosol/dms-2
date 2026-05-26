// Package sp3 implements the Sistem Pengelolaan Panduan Perusahaan module.
// SP3 manages company policy/SOP/technical-guide documents on top of the
// DMS-2 core platform. This file is the module entrypoint following the
// modulekit.Module contract.
package sp3

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"

	"github.com/go-chi/chi/v5"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/modules/core/session"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/modules/sp3/ack"
	"dms-2/internal/modules/sp3/comment"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/image"
	"dms-2/internal/modules/sp3/mention"
	sp3pdf "dms-2/internal/modules/sp3/pdf"
	"dms-2/internal/modules/sp3/team"
	"dms-2/internal/modules/sp3/workspace"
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

	wsRepo := workspace.NewRepository(deps.DB)
	m.wsSvc = workspace.NewService(wsRepo)

	teamRepo := team.NewRepository(deps.DB)
	m.teamSvc = team.NewService(teamRepo)

	m.docRepo = document.NewRepository(deps.DB)
	docCodec := document.NewHTTPYjsCodec()
	m.docSvc = document.NewService(m.docRepo, m.wsSvc, docCodec)

	sessRepo := session.NewRepository(deps.DB)
	userRepo := user.NewRepository(deps.DB)
	m.collabHandler = document.NewCollabHandler(m.docSvc, sessRepo, userRepo)
	// TODO(T14): SetMentionDeps will be called here once mention.Repository and
	// email.Repository are constructed at module boot. Currently nil deps cause
	// /mentions endpoint to return 200 with no work — sidecar treats that as success.
	//
	// ADAPTER REQUIRED: document.mentionApplier uses sourceType `string`
	// (intentional, to avoid mention→document→mention import cycle), but
	// mention.Repository.Apply takes mention.SourceType (`type SourceType string`).
	// Go does not consider these assignable across interface boundaries.
	// T14 must define a small adapter:
	//
	//   type mentionRepoAdapter struct{ r *mention.Repository }
	//   func (a mentionRepoAdapter) Apply(ctx context.Context, docID int64, sourceType string,
	//       sourceID int64, users []int64, by *int64) ([]int64, []int64, error) {
	//       return a.r.Apply(ctx, docID, mention.SourceType(sourceType), sourceID, users, by)
	//   }

	return nil
}

// TEMPORARY: noop deps for comment service. Task 14 replaces these with the
// real email outbox + mention repository wiring.
type noopMentionRepo struct{}

func (noopMentionRepo) Apply(_ context.Context, _ int64, _ mention.SourceType, _ int64, _ []int64, _ *int64) ([]int64, []int64, error) {
	return nil, nil, nil
}
func (noopMentionRepo) RevokeAllForSource(_ context.Context, _ mention.SourceType, _ int64) error {
	return nil
}

type noopEnqueuer struct{}

func (noopEnqueuer) Enqueue(_ context.Context, _ email.EnqueueInput, _ string) error {
	return nil
}

func (m *Module) MountRoutes(r chi.Router) {
	wsHandler := workspace.NewHandler(m.wsSvc)
	teamHandler := team.NewHandler(m.teamSvc)
	docHandler := document.NewHandler(m.docSvc)
	imgHandler := image.NewHandler()
	pdfHandler := sp3pdf.NewHandler()
	commentRepo := comment.NewRepository(m.deps.DB)
	slog.Warn("sp3/comment: mention extraction and email enqueue are stubbed; Task 14 will wire real implementations")
	// TODO(T14): replace noopMentionRepo{} + noopEnqueuer{} with real mention.Repository + email.Repository.
	commentSvc := comment.NewService(commentRepo, m.docRepo, m.wsSvc, noopMentionRepo{}, noopEnqueuer{}, m.wsSvc)
	commentHandler := comment.NewHandler(commentSvc)

	ackRepo := ack.NewRepository(m.deps.DB)
	ackSvc := ack.NewService(ackRepo, m.docRepo, m.wsSvc)
	ackHandler := ack.NewHandler(ackSvc)

	// modulekit.MountAll already wraps non-core modules in r.Route("/" + mod.Name()),
	// so this handler is invoked with `r` already scoped under /sp3.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth)

		// Document workspace-scoped routes (/sp3/workspace/{id}/document) are
		// nested into the workspace handler's existing /{id} group via the
		// extension callback to avoid a chi parallel-Route collision.
		wsHandler.Mount(r, docHandler.MountWorkspaceScoped)
		teamHandler.Mount(r)

		// Document by-id routes:
		//   GET/PATCH/DELETE /sp3/document/{id}
		//   GET /sp3/document/{id}/revision[/{rid}]
		//   GET/POST /sp3/document/{id}/comment
		r.Route("/document/{id}", func(rr chi.Router) {
			docHandler.MountDocumentRoutes(rr)
			commentHandler.MountDocumentScoped(rr)
			ackHandler.MountDocumentScoped(rr)
		})

		// Comment mutation routes (PATCH, DELETE):
		//   PATCH  /sp3/comment/{cid}
		//   DELETE /sp3/comment/{cid}
		commentHandler.MountCommentScoped(r)

		// Inline image upload + serve:
		//   POST /sp3/image
		//   GET  /sp3/image/{filename}
		imgHandler.Mount(r)

		// Inline PDF embed upload + serve:
		//   POST /sp3/pdf
		//   GET  /sp3/pdf/{filename}
		pdfHandler.Mount(r)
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

func init() { modulekit.Register(New()) }
