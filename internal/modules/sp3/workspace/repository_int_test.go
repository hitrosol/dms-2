//go:build integration

package workspace_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3" // register sp3 module so its migrations run
	"dms-2/internal/modules/sp3/workspace"
	"dms-2/internal/platform/testdb"
)

func TestRepository_CreateGetUpdateDelete(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := workspace.NewRepository(pool)

	// Create
	desc := "Tata kelola perusahaan"
	ws, err := repo.Create(ctx, workspace.CreateInput{
		Name: "HRD Workspace", Slug: "hrd", Description: &desc,
	})
	require.NoError(t, err)
	if ws.ID == 0 || ws.Slug != "hrd" {
		t.Fatalf("unexpected workspace: %+v", ws)
	}

	// Slug collision -> ErrSlugTaken (via errors.Is, not equality)
	_, err = repo.Create(ctx, workspace.CreateInput{Name: "Dup", Slug: "hrd"})
	if !errors.Is(err, workspace.ErrSlugTaken) {
		t.Fatalf("expected ErrSlugTaken, got: %v", err)
	}

	// Get
	got, err := repo.Get(ctx, ws.ID, 0)
	require.NoError(t, err)
	if got.Name != "HRD Workspace" {
		t.Fatalf("Get returned wrong name: %s", got.Name)
	}

	// Update
	newName := "HRD Updated"
	upd, err := repo.Update(ctx, ws.ID, 0, workspace.UpdateInput{Name: &newName})
	require.NoError(t, err)
	if upd.Name != "HRD Updated" {
		t.Fatalf("Update did not apply: %+v", upd)
	}

	// Delete
	require.NoError(t, repo.Delete(ctx, ws.ID))
	if _, err := repo.Get(ctx, ws.ID, 0); !errors.Is(err, workspace.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got: %v", err)
	}

	// Delete non-existent -> ErrNotFound
	if err := repo.Delete(ctx, 999999); !errors.Is(err, workspace.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing delete, got: %v", err)
	}
}

func TestRepository_MemberAndRoleResolution(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	repo := workspace.NewRepository(pool)

	// Seed two person partners + matching core_user rows so the FKs in
	// sp3_workspace_member are satisfied.
	var partnerA, partnerB int64
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_partner (kind, name) VALUES ('person', 'Budi')
		RETURNING id`).Scan(&partnerA))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_partner (kind, name) VALUES ('person', 'Cici')
		RETURNING id`).Scan(&partnerB))

	var u1, u2 int64
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'budi', 'x', false) RETURNING id`, partnerA).Scan(&u1))
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'cici', 'x', false) RETURNING id`, partnerB).Scan(&u2))

	ws, err := repo.Create(ctx, workspace.CreateInput{Name: "Test", Slug: "test"})
	require.NoError(t, err)

	// Add members.
	require.NoError(t, repo.AddMember(ctx, ws.ID, u1))
	require.NoError(t, repo.AddMember(ctx, ws.ID, u2))

	// IsMember positive + negative.
	ok, err := repo.IsMember(ctx, ws.ID, u1)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = repo.IsMember(ctx, ws.ID, 999999)
	require.NoError(t, err)
	require.False(t, ok)

	// Direct grant: u1 = drafter.
	if _, err := repo.GrantRole(ctx, ws.ID, "drafter", "user", u1); err != nil {
		t.Fatal(err)
	}

	// Create team, add u2 as member, grant team = reviewer.
	var teamID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_team (workspace_id, name) VALUES ($1, 'QA') RETURNING id`, ws.ID,
	).Scan(&teamID))
	_, err = pool.Exec(ctx,
		`INSERT INTO sp3_team_member (team_id, user_id) VALUES ($1, $2)`, teamID, u2)
	require.NoError(t, err)

	if _, err := repo.GrantRole(ctx, ws.ID, "reviewer", "team", teamID); err != nil {
		t.Fatal(err)
	}

	// Resolve roles.
	rolesU1, err := repo.ResolveUserRoles(ctx, ws.ID, u1)
	require.NoError(t, err)
	if len(rolesU1) != 1 || rolesU1[0] != "drafter" {
		t.Fatalf("u1 expected [drafter], got %v", rolesU1)
	}
	rolesU2, err := repo.ResolveUserRoles(ctx, ws.ID, u2)
	require.NoError(t, err)
	if len(rolesU2) != 1 || rolesU2[0] != "reviewer" {
		t.Fatalf("u2 expected [reviewer] via team, got %v", rolesU2)
	}

	// Grant u1 also as reviewer via direct: should appear in resolved roles.
	if _, err := repo.GrantRole(ctx, ws.ID, "reviewer", "user", u1); err != nil {
		t.Fatal(err)
	}
	rolesU1, err = repo.ResolveUserRoles(ctx, ws.ID, u1)
	require.NoError(t, err)
	if len(rolesU1) != 2 {
		t.Fatalf("u1 expected [drafter,reviewer], got %v", rolesU1)
	}

	// ListRoleAssignments returns 3 entries (drafter+u1, reviewer+team, reviewer+u1).
	assigns, err := repo.ListRoleAssignments(ctx, ws.ID)
	require.NoError(t, err)
	if len(assigns) != 3 {
		t.Fatalf("expected 3 assignments, got %d: %+v", len(assigns), assigns)
	}

	// Revoke one of them; expect 2 remaining.
	require.NoError(t, repo.RevokeRole(ctx, assigns[0].ID))
	assigns2, err := repo.ListRoleAssignments(ctx, ws.ID)
	require.NoError(t, err)
	if len(assigns2) != 2 {
		t.Fatalf("expected 2 assignments after revoke, got %d", len(assigns2))
	}
}
