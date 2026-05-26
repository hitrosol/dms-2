//go:build integration

package template_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/template"
	"dms-2/internal/platform/testdb"
)

func TestRepo_CreateListGet(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid, uid, wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))

	repo := template.NewRepository(pool)
	body := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph"}]}`)
	tpl, err := repo.Create(ctx, &wsID, uid, template.CreateInput{
		Name: "My SOP", Type: "sop", BodyJSON: body,
	})
	require.NoError(t, err)
	require.NotZero(t, tpl.ID)
	require.Equal(t, "My SOP", tpl.Name)
	require.Equal(t, wsID, *tpl.WorkspaceID)

	all, err := repo.ListForWorkspace(ctx, wsID, nil)
	require.NoError(t, err)
	found := false
	for _, t2 := range all {
		if t2.ID == tpl.ID {
			found = true
			break
		}
	}
	require.True(t, found, "created template should be in list")

	got, err := repo.Get(ctx, tpl.ID)
	require.NoError(t, err)
	require.Equal(t, "My SOP", got.Name)
}

func TestRepo_SystemTemplatesIncludedInList(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))

	body := json.RawMessage(`{"type":"doc","content":[]}`)
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_document_template (workspace_id, name, type, body_json)
		 VALUES (NULL, 'Sys SOP', 'sop', $1)`, []byte(body))
	require.NoError(t, err)

	repo := template.NewRepository(pool)
	all, err := repo.ListForWorkspace(ctx, wsID, nil)
	require.NoError(t, err)
	hasSys := false
	for _, t2 := range all {
		if t2.WorkspaceID == nil && t2.Name == "Sys SOP" {
			hasSys = true
			break
		}
	}
	require.True(t, hasSys, "system templates must appear in workspace listing")
}

func TestRepo_ListTypeFilter(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))
	body := json.RawMessage(`{"type":"doc","content":[]}`)
	_, err := pool.Exec(ctx,
		`INSERT INTO sp3_document_template (workspace_id, name, type, body_json)
		 VALUES ($1, 'SOP A', 'sop', $2), ($1, 'Keb A', 'kebijakan', $2)`,
		wsID, []byte(body))
	require.NoError(t, err)

	repo := template.NewRepository(pool)
	typ := "sop"
	out, err := repo.ListForWorkspace(ctx, wsID, &typ)
	require.NoError(t, err)
	for _, t2 := range out {
		require.Equal(t, "sop", t2.Type)
	}
}
