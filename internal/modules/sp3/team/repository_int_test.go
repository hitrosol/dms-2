//go:build integration

package team_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3" // register sp3 module so its migrations run
	"dms-2/internal/modules/sp3/team"
	"dms-2/internal/platform/testdb"
)

func TestRepository_CRUD(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Seed a workspace via direct SQL — the team FK requires a real row.
	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('W', 'w') RETURNING id`,
	).Scan(&wsID))

	repo := team.NewRepository(pool)

	desc := "QA team description"
	tm, err := repo.Create(ctx, wsID, team.CreateInput{Name: "QA", Description: &desc})
	require.NoError(t, err)
	if tm.ID == 0 {
		t.Fatal("ID not set")
	}
	if tm.WorkspaceID != wsID || tm.Name != "QA" {
		t.Fatalf("unexpected team: %+v", tm)
	}

	// Duplicate name in same workspace -> ErrNameTaken (via errors.Is).
	_, err = repo.Create(ctx, wsID, team.CreateInput{Name: "QA"})
	if !errors.Is(err, team.ErrNameTaken) {
		t.Fatalf("expected ErrNameTaken, got %v", err)
	}

	// Get
	got, err := repo.Get(ctx, tm.ID)
	require.NoError(t, err)
	if got.Name != "QA" {
		t.Fatalf("Get returned wrong name: %s", got.Name)
	}

	// Update
	newName := "Quality"
	upd, err := repo.Update(ctx, tm.ID, team.UpdateInput{Name: &newName})
	require.NoError(t, err)
	if upd.Name != "Quality" {
		t.Fatalf("Update did not apply: %+v", upd)
	}

	// ListByWorkspace
	teams, err := repo.ListByWorkspace(ctx, wsID)
	require.NoError(t, err)
	if len(teams) != 1 {
		t.Fatalf("expected 1 team, got %d", len(teams))
	}

	// Delete
	require.NoError(t, repo.Delete(ctx, tm.ID))
	if _, err := repo.Get(ctx, tm.ID); !errors.Is(err, team.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got: %v", err)
	}

	// Delete non-existent -> ErrNotFound
	if err := repo.Delete(ctx, 999999); !errors.Is(err, team.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing delete, got: %v", err)
	}
}

func TestRepository_Members(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Seed workspace.
	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('Members', 'members') RETURNING id`,
	).Scan(&wsID))

	// Seed core_partner + core_user so sp3_team_member FK is satisfied.
	var partnerID int64
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_partner (kind, name) VALUES ('person', 'Doni')
		RETURNING id`).Scan(&partnerID))
	var uid int64
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'doni', 'x', false) RETURNING id`, partnerID).Scan(&uid))

	repo := team.NewRepository(pool)
	tm, err := repo.Create(ctx, wsID, team.CreateInput{Name: "Ops"})
	require.NoError(t, err)

	// AddMember + ListMembers.
	require.NoError(t, repo.AddMember(ctx, tm.ID, uid))
	members, err := repo.ListMembers(ctx, tm.ID)
	require.NoError(t, err)
	if len(members) != 1 || members[0].UserID != uid {
		t.Fatalf("expected 1 member with userID=%d, got %+v", uid, members)
	}

	// Idempotent: AddMember again is a no-op.
	require.NoError(t, repo.AddMember(ctx, tm.ID, uid))
	members2, err := repo.ListMembers(ctx, tm.ID)
	require.NoError(t, err)
	if len(members2) != 1 {
		t.Fatalf("AddMember should be idempotent; got %d members", len(members2))
	}

	// RemoveMember.
	require.NoError(t, repo.RemoveMember(ctx, tm.ID, uid))
	members3, err := repo.ListMembers(ctx, tm.ID)
	require.NoError(t, err)
	if len(members3) != 0 {
		t.Fatalf("expected 0 members after remove, got %d", len(members3))
	}
}
