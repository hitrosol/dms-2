// Package main seeds a dedicated E2E test user (`e2e_admin`) so the
// Playwright suite doesn't have to rotate the human admin's password
// on every run. Idempotent — safe to re-run; updates password hash if
// the user already exists.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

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

	hash, err := crypto.HashPassword(e2ePassword)
	if err != nil {
		logger.Error("hash pwd", "err", err)
		os.Exit(1)
	}

	existing, err := userRepo.GetByUsername(ctx, e2eUsername)
	if err == nil && existing != nil {
		// Already exists — refresh password + clear lock/must-change so
		// the suite can log in cleanly even if a previous run mutated it.
		if err := userRepo.UpdatePasswordHash(ctx, existing.ID, hash, false); err != nil {
			logger.Error("refresh e2e password", "err", err)
			os.Exit(1)
		}
		if _, err := pool.Exec(ctx,
			`UPDATE core_user SET failed_attempts=0, locked_until=NULL, active=TRUE WHERE id=$1`,
			existing.ID); err != nil {
			logger.Error("unlock e2e user", "err", err)
			os.Exit(1)
		}
		logger.Info("seed-e2e: refreshed", "username", e2eUsername, "user_id", existing.ID)
		return
	}
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		logger.Error("lookup e2e user", "err", err)
		os.Exit(1)
	}

	email := e2eEmail
	p, err := partnerRepo.Create(ctx, partner.CreateInput{
		Kind:  partner.KindPerson,
		Name:  e2eName,
		Email: &email,
	})
	if err != nil {
		logger.Error("create partner", "err", err)
		os.Exit(1)
	}

	u, err := userRepo.Create(ctx, p.ID, e2eUsername, hash)
	if err != nil {
		logger.Error("create user", "err", err)
		os.Exit(1)
	}
	// must_change_password = false — E2E should never need rotation.
	if err := userRepo.UpdatePasswordHash(ctx, u.ID, hash, false); err != nil {
		logger.Error("clear must_change", "err", err)
		os.Exit(1)
	}

	super, err := groupRepo.GetByCode(ctx, "core.superadmin")
	if err != nil {
		logger.Error("get superadmin group", "err", err)
		os.Exit(1)
	}
	if err := groupRepo.AssignUser(ctx, u.ID, super.ID, u.ID); err != nil {
		logger.Error("assign group", "err", err)
		os.Exit(1)
	}

	logger.Info("seed-e2e: created", "username", e2eUsername, "user_id", u.ID)
}
