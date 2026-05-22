// Package main creates the first superadmin user if no user exists.
package main

import (
	"context"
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

	// Check if any user exists.
	var count int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM core_user`).Scan(&count); err != nil {
		logger.Error("count users", "err", err)
		os.Exit(1)
	}
	if count > 0 {
		logger.Info("seed: users already exist, skipping")
		return
	}

	pwd := os.Getenv("SEED_ADMIN_PASSWORD")
	if pwd == "" {
		random, err := crypto.RandomBase64URL(12)
		if err != nil {
			logger.Error("random pwd", "err", err)
			os.Exit(1)
		}
		if len(random) > 16 {
			pwd = random[:16]
		} else {
			pwd = random
		}
		fmt.Fprintln(os.Stderr, "GENERATED ADMIN PASSWORD:", pwd)
	}
	name := getenvOr("SEED_ADMIN_NAME", "Admin Demo")
	email := getenvOr("SEED_ADMIN_EMAIL", "admin@dms.local")
	username := getenvOr("SEED_ADMIN_USERNAME", "admin")

	partnerRepo := partner.NewRepository(pool)
	userRepo := user.NewRepository(pool)
	groupRepo := group.NewRepository(pool)

	emailPtr := &email
	p, err := partnerRepo.Create(ctx, partner.CreateInput{
		Kind:  partner.KindPerson,
		Name:  name,
		Email: emailPtr,
	})
	if err != nil {
		logger.Error("create partner", "err", err)
		os.Exit(1)
	}

	hash, err := crypto.HashPassword(pwd)
	if err != nil {
		logger.Error("hash pwd", "err", err)
		os.Exit(1)
	}

	u, err := userRepo.Create(ctx, p.ID, username, hash)
	if err != nil {
		logger.Error("create user", "err", err)
		os.Exit(1)
	}

	// must_change_password = true so admin is forced to change on first login
	if err := userRepo.UpdatePasswordHash(ctx, u.ID, hash, true); err != nil {
		logger.Error("set must_change_password", "err", err)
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

	logger.Info("seed: admin created", "username", username, "user_id", u.ID)
}

func getenvOr(k, fb string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fb
}
