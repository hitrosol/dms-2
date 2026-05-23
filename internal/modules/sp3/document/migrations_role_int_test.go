//go:build integration

package document_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	_ "dms-2/internal/modules/sp3" // register sp3 module so its migrations run
	"dms-2/internal/platform/testdb"
)

// Verifies the sp3_collab_writer role created by migration 0004 has the
// permissions we designed: INSERT + SELECT on the op log, no UPDATE/DELETE.
//
// Strategy: bring up a fresh testcontainer (so the role exists with the
// fixed password from testdb's ALTER DATABASE), then open a SECOND pool
// authenticated as that role and probe each statement.
func TestMigration0004_CollabRoleIsInsertOnlyOnOpLog(t *testing.T) {
	ctx := context.Background()
	superPool := testdb.New(t) // runs migrations as the test superuser; container is auto-cleaned

	// Discover the container's address so we can build a second DSN for the role.
	// testdb returns a pool but not the DSN — derive from the pool config.
	cfg := superPool.Config().ConnConfig
	collabDSN := buildDSN("sp3_collab_writer", "test_collab_pw", cfg.Host, cfg.Port, cfg.Database)
	collab, err := pgxpool.New(ctx, collabDSN)
	require.NoError(t, err, "connect as sp3_collab_writer (password must match testdb's ALTER DATABASE)")
	defer collab.Close()

	// Seed prerequisite rows (workspace, document, user) using the superuser pool,
	// then attempt operations from the collab pool.
	var partnerID, userID, docID int64
	require.NoError(t, superPool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Tester') RETURNING id`).Scan(&partnerID))
	require.NoError(t, superPool.QueryRow(ctx, `
		INSERT INTO core_user (partner_id, username, password_hash, must_change_password)
		VALUES ($1, 'tester', 'x', false) RETURNING id`, partnerID).Scan(&userID))
	var wsID int64
	require.NoError(t, superPool.QueryRow(ctx,
		`INSERT INTO sp3_workspace (name, slug) VALUES ('w', 'w') RETURNING id`).Scan(&wsID))
	require.NoError(t, superPool.QueryRow(ctx, `
		INSERT INTO sp3_document (workspace_id, title, type)
		VALUES ($1, 'd', 'sop') RETURNING id`, wsID).Scan(&docID))

	// INSERT — allowed
	_, err = collab.Exec(ctx,
		`INSERT INTO sp3_document_yjs_update (document_id, user_id, update_data, byte_len)
		 VALUES ($1, $2, '\x00'::bytea, 1)`, docID, userID)
	require.NoError(t, err, "INSERT should be allowed for collab role")

	// SELECT — allowed (Hocuspocus reads op log to load doc state)
	var n int
	err = collab.QueryRow(ctx,
		`SELECT COUNT(*) FROM sp3_document_yjs_update WHERE document_id = $1`, docID).Scan(&n)
	require.NoError(t, err)
	require.Equal(t, 1, n, "expected exactly one row")

	// UPDATE — denied
	_, err = collab.Exec(ctx,
		`UPDATE sp3_document_yjs_update SET update_data = '\xff'::bytea WHERE document_id = $1`, docID)
	require.Error(t, err)
	require.True(t, isPermissionDenied(err), "UPDATE should be permission_denied, got: %v", err)

	// DELETE — denied
	_, err = collab.Exec(ctx,
		`DELETE FROM sp3_document_yjs_update WHERE document_id = $1`, docID)
	require.Error(t, err)
	require.True(t, isPermissionDenied(err), "DELETE should be permission_denied, got: %v", err)

	// The role may UPDATE only the two whitelisted columns on sp3_document.
	_, err = collab.Exec(ctx,
		`UPDATE sp3_document SET yjs_state_cache = '\x01'::bytea WHERE id = $1`, docID)
	require.NoError(t, err, "UPDATE on yjs_state_cache should be allowed")

	// ... but NOT title.
	_, err = collab.Exec(ctx,
		`UPDATE sp3_document SET title = 'hacked' WHERE id = $1`, docID)
	require.Error(t, err)
	require.True(t, isPermissionDenied(err), "UPDATE on title should be permission_denied, got: %v", err)
}

func buildDSN(user, pass, host string, port uint16, db string) string {
	return "postgres://" + user + ":" + pass + "@" + host + ":" + portString(port) + "/" + db + "?sslmode=disable"
}

func portString(p uint16) string {
	// pgx port is uint16; convert with no extra deps
	var b [6]byte
	n := len(b)
	if p == 0 {
		return "0"
	}
	for p > 0 {
		n--
		b[n] = byte('0' + p%10)
		p /= 10
	}
	return string(b[n:])
}

func isPermissionDenied(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "42501"
	}
	return err != nil && strings.Contains(err.Error(), "permission denied")
}
