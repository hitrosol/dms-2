//go:build integration

package audit_test

import (
	"context"
	"net"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/audit"
	"dms-2/internal/platform/testdb"
)

func seedActorAndWs(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (int64, int64) {
	t.Helper()
	var pid, uid, wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	return uid, wsID
}

func TestRepo_InsertAndList(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedActorAndWs(t, ctx, pool)
	repo := audit.NewRepository(pool)

	username := "u"
	ip := net.ParseIP("10.0.0.1")
	ua := "go-test"
	err := repo.Insert(ctx, audit.Entry{
		WorkspaceID: &wsID,
		Action:      "doc.create",
		TargetKind:  "document",
		Metadata:    map[string]any{"title": "x"},
		Success:     true,
	}, &uid, &username, &ip, &ua)
	require.NoError(t, err)

	rows, err := repo.List(ctx, audit.ListParams{WorkspaceID: &wsID})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "doc.create", rows[0].Action)
	require.Equal(t, uid, *rows[0].ActorUserID)
}

func TestRepo_FilterByActionPrefix(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedActorAndWs(t, ctx, pool)
	repo := audit.NewRepository(pool)

	for _, action := range []string{"doc.create", "doc.rename", "workflow.transition", "comment.create"} {
		require.NoError(t, repo.Insert(ctx, audit.Entry{
			WorkspaceID: &wsID, Action: action, Success: true,
		}, &uid, nil, nil, nil))
	}

	rows, err := repo.List(ctx, audit.ListParams{WorkspaceID: &wsID, ActionPrefix: "doc."})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	for _, r := range rows {
		require.Contains(t, []string{"doc.create", "doc.rename"}, r.Action)
	}
}

func TestRepo_CursorPagination(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	uid, wsID := seedActorAndWs(t, ctx, pool)
	repo := audit.NewRepository(pool)

	for i := 0; i < 5; i++ {
		require.NoError(t, repo.Insert(ctx, audit.Entry{
			WorkspaceID: &wsID, Action: "doc.create", Success: true,
		}, &uid, nil, nil, nil))
	}

	page1, err := repo.List(ctx, audit.ListParams{WorkspaceID: &wsID, Limit: 2})
	require.NoError(t, err)
	require.Len(t, page1, 2)

	page2, err := repo.List(ctx, audit.ListParams{WorkspaceID: &wsID, Limit: 2, Cursor: page1[1].ID})
	require.NoError(t, err)
	require.Len(t, page2, 2)
	require.Less(t, page2[0].ID, page1[1].ID)
}
