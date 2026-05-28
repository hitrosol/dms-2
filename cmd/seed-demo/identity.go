package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/modules/core/group"
	"dms-2/internal/modules/core/partner"
	"dms-2/internal/modules/core/user"
	"dms-2/internal/platform/crypto"
)

const demoPassword = "demo12345"

const (
	wsName = "Asuransi Nusantara"
	wsSlug = "asuransi"
)

// demoUser describes a single seeded user.
type demoUser struct {
	Username   string
	Name       string
	Email      string
	Gender     string // "male" | "female"
	City       string
	Role       string // workspace role: "admin_sp3" | "approver" | "reviewer" | "drafter"
	Team       string // "Pemasaran" | "Underwriting" | "Klaim"
	Superadmin bool   // also added to core.superadmin group
}

// seeded is the handoff between identity seeding and document seeding.
type seeded struct {
	WorkspaceID int64
	UserIDs     map[string]int64 // username -> core_user.id
}

func roster() []demoUser {
	return []demoUser{
		{"budi.santoso", "Budi Santoso", "budi.santoso@asuransi.local", "male", "Jakarta", "admin_sp3", "Underwriting", true},
		{"siti.rahmawati", "Siti Rahmawati", "siti.rahmawati@asuransi.local", "female", "Bandung", "approver", "Klaim", false},
		{"agus.wijaya", "Agus Wijaya", "agus.wijaya@asuransi.local", "male", "Surabaya", "approver", "Underwriting", false},
		{"dewi.lestari", "Dewi Lestari", "dewi.lestari@asuransi.local", "female", "Jakarta", "reviewer", "Pemasaran", false},
		{"rudi.hartono", "Rudi Hartono", "rudi.hartono@asuransi.local", "male", "Semarang", "reviewer", "Klaim", false},
		{"maya.putri", "Maya Putri", "maya.putri@asuransi.local", "female", "Jakarta", "drafter", "Pemasaran", false},
		{"fajar.nugroho", "Fajar Nugroho", "fajar.nugroho@asuransi.local", "male", "Yogyakarta", "drafter", "Underwriting", false},
		{"rina.kusuma", "Rina Kusuma", "rina.kusuma@asuransi.local", "female", "Medan", "drafter", "Klaim", false},
		{"eko.prasetyo", "Eko Prasetyo", "eko.prasetyo@asuransi.local", "male", "Bekasi", "drafter", "Pemasaran", false},
		{"lina.marlina", "Lina Marlina", "lina.marlina@asuransi.local", "female", "Depok", "drafter", "Underwriting", false},
	}
}

func teams() []string { return []string{"Pemasaran", "Underwriting", "Klaim"} }

// seedIdentity creates all users, the workspace, teams, memberships, and role
// assignments. Idempotent. Returns the workspace ID + username->id map.
func seedIdentity(ctx context.Context, pool *pgxpool.Pool) (*seeded, error) {
	userRepo := user.NewRepository(pool)
	partnerRepo := partner.NewRepository(pool)
	groupRepo := group.NewRepository(pool)

	ids := map[string]int64{}
	for _, u := range roster() {
		id, err := ensureUser(ctx, pool, userRepo, partnerRepo, groupRepo, u)
		if err != nil {
			return nil, fmt.Errorf("user %s: %w", u.Username, err)
		}
		ids[u.Username] = id
	}

	adminID := ids["budi.santoso"]
	wsID, err := ensureWorkspace(ctx, pool, adminID)
	if err != nil {
		return nil, fmt.Errorf("workspace: %w", err)
	}

	teamIDs := map[string]int64{}
	for _, t := range teams() {
		tid, err := ensureTeam(ctx, pool, wsID, t, adminID)
		if err != nil {
			return nil, fmt.Errorf("team %s: %w", t, err)
		}
		teamIDs[t] = tid
	}

	for _, u := range roster() {
		uid := ids[u.Username]
		if err := ensureMember(ctx, pool, wsID, uid); err != nil {
			return nil, fmt.Errorf("member %s: %w", u.Username, err)
		}
		if err := ensureRole(ctx, pool, wsID, uid, u.Role); err != nil {
			return nil, fmt.Errorf("role %s: %w", u.Username, err)
		}
		if err := ensureTeamMember(ctx, pool, teamIDs[u.Team], uid); err != nil {
			return nil, fmt.Errorf("team-member %s: %w", u.Username, err)
		}
	}

	return &seeded{WorkspaceID: wsID, UserIDs: ids}, nil
}

func ensureUser(ctx context.Context, pool *pgxpool.Pool, userRepo *user.Repository,
	partnerRepo *partner.Repository, groupRepo *group.Repository, u demoUser) (int64, error) {
	hash, err := crypto.HashPassword(demoPassword)
	if err != nil {
		return 0, fmt.Errorf("hash: %w", err)
	}
	existing, err := userRepo.GetByUsername(ctx, u.Username)
	if err == nil && existing != nil {
		if err := userRepo.UpdatePasswordHash(ctx, existing.ID, hash, false); err != nil {
			return 0, fmt.Errorf("refresh pwd: %w", err)
		}
		if _, err := pool.Exec(ctx,
			`UPDATE core_user SET failed_attempts=0, locked_until=NULL, active=TRUE WHERE id=$1`,
			existing.ID); err != nil {
			return 0, fmt.Errorf("unlock: %w", err)
		}
		return existing.ID, nil
	}
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		return 0, fmt.Errorf("lookup: %w", err)
	}
	email := u.Email
	p, err := partnerRepo.Create(ctx, partner.CreateInput{
		Kind:    partner.KindPerson,
		Name:    u.Name,
		Email:   &email,
		Address: &partner.AddressInput{City: &u.City},
		Person:  &partner.PersonFieldsInput{Gender: &u.Gender},
	})
	if err != nil {
		return 0, fmt.Errorf("partner: %w", err)
	}
	created, err := userRepo.Create(ctx, p.ID, u.Username, hash)
	if err != nil {
		return 0, fmt.Errorf("user: %w", err)
	}
	if err := userRepo.UpdatePasswordHash(ctx, created.ID, hash, false); err != nil {
		return 0, fmt.Errorf("clear must_change: %w", err)
	}
	if u.Superadmin {
		super, err := groupRepo.GetByCode(ctx, "core.superadmin")
		if err != nil {
			return 0, fmt.Errorf("get superadmin: %w", err)
		}
		if err := groupRepo.AssignUser(ctx, created.ID, super.ID, created.ID); err != nil {
			return 0, fmt.Errorf("assign superadmin: %w", err)
		}
	}
	return created.ID, nil
}

func ensureWorkspace(ctx context.Context, pool *pgxpool.Pool, createdBy int64) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("workspace begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL app.current_user_id = '%d'", createdBy)); err != nil {
		return 0, fmt.Errorf("workspace set guc: %w", err)
	}
	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO sp3_workspace (name, slug, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, wsName, wsSlug, createdBy).Scan(&id); err != nil {
		return 0, fmt.Errorf("workspace upsert: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("workspace commit: %w", err)
	}
	return id, nil
}

func ensureTeam(ctx context.Context, pool *pgxpool.Pool, wsID int64, name string, createdBy int64) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("team begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL app.current_user_id = '%d'", createdBy)); err != nil {
		return 0, fmt.Errorf("team set guc: %w", err)
	}
	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO sp3_team (workspace_id, name, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
		ON CONFLICT (workspace_id, name) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, wsID, name, createdBy).Scan(&id); err != nil {
		return 0, fmt.Errorf("team upsert: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("team commit: %w", err)
	}
	return id, nil
}

func ensureMember(ctx context.Context, pool *pgxpool.Pool, wsID, userID int64) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_member (workspace_id, user_id)
		VALUES ($1, $2) ON CONFLICT DO NOTHING`, wsID, userID)
	return err
}

func ensureTeamMember(ctx context.Context, pool *pgxpool.Pool, teamID, userID int64) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_team_member (team_id, user_id)
		VALUES ($1, $2) ON CONFLICT DO NOTHING`, teamID, userID)
	return err
}

func ensureRole(ctx context.Context, pool *pgxpool.Pool, wsID, userID int64, role string) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO sp3_workspace_role_assignment (workspace_id, principal_type, principal_id, role)
		VALUES ($1, 'user', $2, $3) ON CONFLICT DO NOTHING`, wsID, userID, role)
	return err
}
