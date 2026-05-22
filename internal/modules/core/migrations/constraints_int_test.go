//go:build integration

package migrations_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"dms-2/internal/platform/testdb"
)

func TestPartnerKindConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Person with legal_form (org field) should fail
	_, err := pool.Exec(ctx,
		`INSERT INTO core_partner (kind, name, legal_form) VALUES ('person', 'Budi', 'PT')`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "partner_kind_person_fields")

	// Organization with gender (person field) should fail
	_, err = pool.Exec(ctx,
		`INSERT INTO core_partner (kind, name, gender) VALUES ('organization', 'PT', 'male')`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "partner_kind_org_fields")

	// Valid person insert should succeed
	_, err = pool.Exec(ctx,
		`INSERT INTO core_partner (kind, name, gender, birth_date) VALUES ('person', 'Budi', 'male', '1985-03-15')`)
	require.NoError(t, err)

	// Valid organization insert should succeed
	_, err = pool.Exec(ctx,
		`INSERT INTO core_partner (kind, name, legal_form) VALUES ('organization', 'PT Maju', 'PT')`)
	require.NoError(t, err)
}

func TestUserPartnerMustBePersonTrigger(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Create organization partner
	var orgID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name, legal_form) VALUES ('organization', 'PT Maju', 'PT') RETURNING id`,
	).Scan(&orgID))

	// Attempt to create user with organization partner should fail
	_, err := pool.Exec(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash) VALUES ($1, 'u', 'h')`, orgID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kind=person")

	// Create person partner
	var personID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Budi') RETURNING id`,
	).Scan(&personID))

	// Create user with person partner should succeed
	_, err = pool.Exec(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash) VALUES ($1, 'budi', 'h')`, personID)
	require.NoError(t, err)
}

func TestAuditColumnsAutoFillViaSessionVar(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Create a person and user (as the "current user" for audit)
	var pid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Anon') RETURNING id`,
	).Scan(&pid))

	var uid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_user (partner_id, username, password_hash) VALUES ($1, 'actor', 'h') RETURNING id`, pid,
	).Scan(&uid))

	// Acquire a connection and start a transaction
	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx)

	// Set the session variable
	_, err = tx.Exec(ctx, `SET LOCAL app.current_user_id = '`+strconv.FormatInt(uid, 10)+`'`)
	require.NoError(t, err)

	// Insert a new partner and capture its ID
	var newID int64
	require.NoError(t, tx.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'New') RETURNING id`,
	).Scan(&newID))

	// Verify that created_by and updated_by are filled with the user ID
	var cb, ub *int64
	require.NoError(t, tx.QueryRow(ctx,
		`SELECT created_by, updated_by FROM core_partner WHERE id=$1`, newID,
	).Scan(&cb, &ub))

	require.NotNil(t, cb)
	assert.Equal(t, uid, *cb)
	require.NotNil(t, ub)
	assert.Equal(t, uid, *ub)
}

func TestBankAccountUniqueDefault(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// Create a person partner
	var pid int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO core_partner (kind, name) VALUES ('person', 'Budi') RETURNING id`,
	).Scan(&pid))

	// Insert first bank account with is_default=true should succeed
	_, err := pool.Exec(ctx,
		`INSERT INTO core_partner_bank_account (partner_id, bank_name, account_no, holder_name, is_default)
		 VALUES ($1, 'BCA', '111', 'Budi', true)`, pid)
	require.NoError(t, err)

	// Attempt to insert second bank account with is_default=true should fail
	_, err = pool.Exec(ctx,
		`INSERT INTO core_partner_bank_account (partner_id, bank_name, account_no, holder_name, is_default)
		 VALUES ($1, 'Mandiri', '222', 'Budi', true)`, pid)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "uq_core_partner_bank_account_default")
}
