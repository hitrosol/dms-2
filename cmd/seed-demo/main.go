// Package main seeds realistic insurance-industry demo data for client
// presentations: 10 users, an "Asuransi Nusantara" workspace with 3 teams,
// and 12 documents (3 types x 4) with TipTap bodies, Mermaid diagrams, and a
// natural workflow/audit trail. Idempotent. REQUIRES the Hocuspocus sidecar
// to be running (body seeding + workflow materialization call it).
package main

import (
	"context"
	"fmt"
	"os"

	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/modules/sp3/document"
	"dms-2/internal/modules/sp3/email"
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/config"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/log"
)

// wsNoopAudit satisfies workspace.AuditLogger. Workspace rows are created via
// direct SQL in identity.go, so this logger is never actually invoked; it
// exists only to construct workspace.Service as the document RoleResolver.
type wsNoopAudit struct{}

func (wsNoopAudit) Log(_ context.Context, _ workspace.AuditEntry) {}

// docAudit relays document service audit events to the real audit.Service so
// the demo has an authentic audit trail.
type docAudit struct{ svc *audit.Service }

func (a docAudit) Log(ctx context.Context, e document.AuditEntry) {
	a.svc.Log(ctx, audit.Entry{
		WorkspaceID: e.WorkspaceID, DocumentID: e.DocumentID,
		Action: e.Action, TargetKind: e.TargetKind, TargetID: e.TargetID,
		Metadata: e.Metadata, Success: e.Success, ErrorMessage: e.ErrorMessage,
	})
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	logger := log.New(cfg.Env)
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Wire the real document service (notifier=nil → no SMTP fan-out).
	auditSvc := audit.NewService(audit.NewRepository(pool), email.NewDBResolver(pool))
	wsSvc := workspace.NewService(workspace.NewRepository(pool), wsNoopAudit{})
	docRepo := document.NewRepository(pool)
	codec := document.NewHTTPYjsCodec()
	docSvc := document.NewService(docRepo, wsSvc, codec, nil, docAudit{svc: auditSvc})
	search := document.NewSearchSync(pool)
	docSvc.SetSearchSync(search)

	s, err := seedIdentity(ctx, pool)
	if err != nil {
		logger.Error("seed identity", "err", err)
		os.Exit(1)
	}
	logger.Info("seed-demo: identity done", "workspace_id", s.WorkspaceID, "users", len(s.UserIDs))

	if err := seedDocuments(ctx, pool, docSvc, search, codec, s, logger); err != nil {
		logger.Error("seed documents", "err", err)
		os.Exit(1)
	}

	logger.Info("seed-demo: done",
		"login", "budi.santoso / "+demoPassword+" (superadmin)",
		"workspace_slug", wsSlug)
}
