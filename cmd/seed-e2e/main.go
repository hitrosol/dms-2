// Package main seeds a dedicated E2E fixture set: e2e_admin (superadmin),
// e2e_biasa (workspace user), an "E2E Workspace" with both users, and an
// "E2E Document" the Playwright suite uses as a stable target. Idempotent —
// safe to re-run; updates passwords + role assignments if rows already exist.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/core/group"
	"dms-2/internal/modules/core/partner"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/config"
	"dms-2/internal/platform/crypto"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/log"
)

const (
	e2eUsername = "e2e_admin"
	e2ePassword = "e2epass123"
	e2eName     = "E2E Admin"
	e2eEmail    = "e2e_admin@dms.local"

	biasaUsername = "e2e_biasa"
	biasaPassword = "e2epass123"
	biasaName     = "E2E Biasa"
	biasaEmail    = "e2e_biasa@dms.local"

	reviewerUsername = "e2e_reviewer"
	reviewerPassword = "e2epass123"
	reviewerName     = "E2E Reviewer"
	reviewerEmail    = "e2e_reviewer@dms.local"

	approverUsername = "e2e_approver"
	approverPassword = "e2epass123"
	approverName     = "E2E Approver"
	approverEmail    = "e2e_approver@dms.local"

	wsName = "E2E Workspace"
	wsSlug = "e2e-workspace"

	docTitle         = "E2E Document"
	docApprovedTitle = "E2E Approved Document"
	docType          = "sop"
)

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

	userRepo := user.NewRepository(pool)
	partnerRepo := partner.NewRepository(pool)
	groupRepo := group.NewRepository(pool)

	adminID, err := ensureUser(ctx, pool, logger, userRepo, partnerRepo, groupRepo,
		e2eUsername, e2ePassword, e2eName, e2eEmail, true)
	if err != nil {
		logger.Error("seed admin", "err", err)
		os.Exit(1)
	}

	biasaID, err := ensureUser(ctx, pool, logger, userRepo, partnerRepo, groupRepo,
		biasaUsername, biasaPassword, biasaName, biasaEmail, false)
	if err != nil {
		logger.Error("seed biasa", "err", err)
		os.Exit(1)
	}

	reviewerID, err := ensureUser(ctx, pool, logger, userRepo, partnerRepo, groupRepo,
		reviewerUsername, reviewerPassword, reviewerName, reviewerEmail, false)
	if err != nil {
		logger.Error("seed reviewer", "err", err)
		os.Exit(1)
	}

	approverID, err := ensureUser(ctx, pool, logger, userRepo, partnerRepo, groupRepo,
		approverUsername, approverPassword, approverName, approverEmail, false)
	if err != nil {
		logger.Error("seed approver", "err", err)
		os.Exit(1)
	}

	wsID, err := ensureWorkspace(ctx, pool, adminID)
	if err != nil {
		logger.Error("seed workspace", "err", err)
		os.Exit(1)
	}
	logger.Info("seed-e2e: workspace", "slug", wsSlug, "id", wsID)

	if err := ensureMember(ctx, pool, wsID, adminID); err != nil {
		logger.Error("add admin member", "err", err)
		os.Exit(1)
	}
	if err := ensureMember(ctx, pool, wsID, biasaID); err != nil {
		logger.Error("add biasa member", "err", err)
		os.Exit(1)
	}
	if err := ensureMember(ctx, pool, wsID, reviewerID); err != nil {
		logger.Error("add reviewer member", "err", err)
		os.Exit(1)
	}
	if err := ensureMember(ctx, pool, wsID, approverID); err != nil {
		logger.Error("add approver member", "err", err)
		os.Exit(1)
	}

	if err := ensureRole(ctx, pool, wsID, adminID, "admin_sp3"); err != nil {
		logger.Error("assign admin_sp3", "err", err)
		os.Exit(1)
	}
	if err := ensureRole(ctx, pool, wsID, biasaID, "user"); err != nil {
		logger.Error("assign user role", "err", err)
		os.Exit(1)
	}
	if err := ensureRole(ctx, pool, wsID, reviewerID, "reviewer"); err != nil {
		logger.Error("assign reviewer role", "err", err)
		os.Exit(1)
	}
	if err := ensureRole(ctx, pool, wsID, approverID, "approver"); err != nil {
		logger.Error("assign approver role", "err", err)
		os.Exit(1)
	}

	docID, err := ensureDocument(ctx, pool, wsID, adminID, docTitle)
	if err != nil {
		logger.Error("seed document", "err", err)
		os.Exit(1)
	}
	logger.Info("seed-e2e: document", "title", docTitle, "id", docID)

	approvedDocID, err := ensureDocument(ctx, pool, wsID, adminID, docApprovedTitle)
	if err != nil {
		logger.Error("seed approved document", "err", err)
		os.Exit(1)
	}
	logger.Info("seed-e2e: document", "title", docApprovedTitle, "id", approvedDocID)

	if err := ensureApprovedSnapshot(ctx, pool, logger, approvedDocID, adminID); err != nil {
		logger.Error("seed approved snapshot", "err", err)
		os.Exit(1)
	}
}

// ensureUser creates or refreshes a user by username. addToSuperadmin=true
// only when bootstrapping the e2e_admin (regular E2E users stay platform-only).
// Returns the user ID.
func ensureUser(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger,
	userRepo *user.Repository, partnerRepo *partner.Repository, groupRepo *group.Repository,
	username, password, name, email string, addToSuperadmin bool,
) (int64, error) {
	hash, err := crypto.HashPassword(password)
	if err != nil {
		return 0, fmt.Errorf("hash pwd: %w", err)
	}

	existing, err := userRepo.GetByUsername(ctx, username)
	if err == nil && existing != nil {
		if err := userRepo.UpdatePasswordHash(ctx, existing.ID, hash, false); err != nil {
			return 0, fmt.Errorf("refresh password: %w", err)
		}
		if _, err := pool.Exec(ctx,
			`UPDATE core_user SET failed_attempts=0, locked_until=NULL, active=TRUE WHERE id=$1`,
			existing.ID); err != nil {
			return 0, fmt.Errorf("unlock user: %w", err)
		}
		logger.Info("seed-e2e: refreshed", "username", username, "user_id", existing.ID)
		return existing.ID, nil
	}
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		return 0, fmt.Errorf("lookup user: %w", err)
	}

	emailLocal := email
	p, err := partnerRepo.Create(ctx, partner.CreateInput{
		Kind: partner.KindPerson, Name: name, Email: &emailLocal,
	})
	if err != nil {
		return 0, fmt.Errorf("create partner: %w", err)
	}

	u, err := userRepo.Create(ctx, p.ID, username, hash)
	if err != nil {
		return 0, fmt.Errorf("create user: %w", err)
	}
	if err := userRepo.UpdatePasswordHash(ctx, u.ID, hash, false); err != nil {
		return 0, fmt.Errorf("clear must_change: %w", err)
	}

	if addToSuperadmin {
		super, err := groupRepo.GetByCode(ctx, "core.superadmin")
		if err != nil {
			return 0, fmt.Errorf("get superadmin: %w", err)
		}
		if err := groupRepo.AssignUser(ctx, u.ID, super.ID, u.ID); err != nil {
			return 0, fmt.Errorf("assign group: %w", err)
		}
	}
	logger.Info("seed-e2e: created", "username", username, "user_id", u.ID)
	return u.ID, nil
}

// ensureWorkspace inserts the E2E Workspace if absent. Idempotent on slug.
func ensureWorkspace(ctx context.Context, pool *pgxpool.Pool, createdBy int64) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO sp3_workspace (name, slug, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, wsName, wsSlug, createdBy).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("workspace upsert: %w", err)
	}
	return id, nil
}

// ensureMember inserts a workspace member row if absent. Idempotent.
func ensureMember(ctx context.Context, pool *pgxpool.Pool, wsID, userID int64) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_member (workspace_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, wsID, userID)
	if err != nil {
		return fmt.Errorf("member upsert: %w", err)
	}
	return nil
}

// ensureRole upserts a workspace-scoped role assignment. principal_type='user'.
func ensureRole(ctx context.Context, pool *pgxpool.Pool, wsID, userID int64, role string) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_role_assignment (workspace_id, principal_type, principal_id, role)
		VALUES ($1, 'user', $2, $3)
		ON CONFLICT DO NOTHING`, wsID, userID, role)
	if err != nil {
		return fmt.Errorf("role upsert: %w", err)
	}
	return nil
}

// ensureApprovedSnapshot drives the seed doc to 'approved' so the biasa user has
// at least one published version visible on first run. Idempotent: skips if an
// approved snapshot already exists for the document.
func ensureApprovedSnapshot(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, docID, adminID int64) error {
	var existing int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM sp3_document_snapshot
		  WHERE document_id = $1 AND workflow_status = 'approved'`,
		docID).Scan(&existing); err != nil {
		return fmt.Errorf("count approved snapshots: %w", err)
	}
	if existing > 0 {
		logger.Info("seed-e2e: approved snapshot already present", "doc_id", docID)
		return nil
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO sp3_document_snapshot
		  (document_id, taken_by, kind, label, workflow_status, yjs_state, content_json, transition_note)
		VALUES ($1, $2, 'transition', NULL, 'approved', '\x'::bytea, '{}'::jsonb, 'Seed approved version')
	`, docID, adminID); err != nil {
		return fmt.Errorf("insert approved snapshot: %w", err)
	}

	if _, err := pool.Exec(ctx,
		`UPDATE sp3_document SET status='approved' WHERE id=$1`, docID); err != nil {
		return fmt.Errorf("update document status: %w", err)
	}

	logger.Info("seed-e2e: drove document to approved", "doc_id", docID)
	return nil
}

// ensureDocument inserts a document if absent (by workspace_id + title).
// Empty content; tests fill it in via UI.
func ensureDocument(ctx context.Context, pool *pgxpool.Pool, wsID, createdBy int64, title string) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO sp3_document (workspace_id, title, type, created_by, updated_by)
			SELECT $1::bigint, $2::varchar, $3::sp3_document_type, $4::bigint, $4::bigint
			WHERE NOT EXISTS (
				SELECT 1 FROM sp3_document WHERE workspace_id = $1::bigint AND title = $2::varchar
			)
			RETURNING id
		)
		SELECT id FROM ins
		UNION ALL
		SELECT id FROM sp3_document WHERE workspace_id = $1::bigint AND title = $2::varchar
		LIMIT 1`, wsID, title, docType, createdBy).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("document upsert: %w", err)
	}
	return id, nil
}
