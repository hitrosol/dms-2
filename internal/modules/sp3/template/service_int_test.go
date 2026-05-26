//go:build integration

package template_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3"
	"dms-2/internal/modules/sp3/template"
	"dms-2/internal/platform/testdb"
)

type allowAuth struct{}

func (allowAuth) CanRead(ctx context.Context, u, w int64) (bool, error)  { return true, nil }
func (allowAuth) CanWrite(ctx context.Context, u, w int64) (bool, error) { return true, nil }

func TestService_SystemTemplateImmutable(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var wsID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w','w') RETURNING id`).Scan(&wsID))

	body := json.RawMessage(`{"type":"doc","content":[]}`)
	var sysID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_document_template (workspace_id, name, type, body_json)
		 VALUES (NULL, 'Sys', 'sop', $1) RETURNING id`, []byte(body)).Scan(&sysID))

	svc := template.NewService(template.NewRepository(pool), allowAuth{}, nil)
	newName := "Renamed"
	_, err := svc.Update(ctx, 1, wsID, sysID, template.UpdateInput{Name: &newName})
	require.True(t, errors.Is(err, template.ErrSystemImmutable), "Update: %v", err)

	require.True(t, errors.Is(svc.Delete(ctx, 1, wsID, sysID), template.ErrSystemImmutable))
}

func TestService_CrossWorkspaceUpdateRejected(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	var pid, uid, wsA, wsB int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person','u') RETURNING id`).Scan(&pid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		 VALUES ($1,'u','x',false) RETURNING id`, pid).Scan(&uid))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('A','a') RETURNING id`).Scan(&wsA))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('B','b') RETURNING id`).Scan(&wsB))

	repo := template.NewRepository(pool)
	body := json.RawMessage(`{"type":"doc","content":[]}`)
	tpl, err := repo.Create(ctx, &wsA, uid, template.CreateInput{Name: "TA", Type: "sop", BodyJSON: body})
	require.NoError(t, err)

	svc := template.NewService(repo, allowAuth{}, nil)
	newName := "Hijacked"
	_, err = svc.Update(ctx, uid, wsB, tpl.ID, template.UpdateInput{Name: &newName})
	require.True(t, errors.Is(err, template.ErrNotFound), "cross-ws update: %v", err)
}
