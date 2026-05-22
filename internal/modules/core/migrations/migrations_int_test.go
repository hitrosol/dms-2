//go:build integration

package migrations_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	coremod "dms-2/internal/modules/core"
	"dms-2/internal/platform/db"
	"dms-2/internal/platform/modulekit"
	"dms-2/internal/platform/testdb"
)

func TestMigrationUpDownUp(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)

	// At this point, migrations are already run by testdb.New
	// Verify expected tables exist after up migration
	expectedTables := []string{
		"core_partner", "core_partner_bank_account",
		"core_user", "core_session",
		"core_group", "core_user_group", "core_group_implication",
		"core_permission", "core_group_permission",
		"core_menu", "core_menu_group", "core_menu_permission",
		"core_setting", "core_audit_log",
	}
	for _, table := range expectedTables {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT FROM pg_tables WHERE tablename=$1)`, table,
		).Scan(&exists))
		require.True(t, exists, "table %s missing after up migration", table)
	}

	// Run down migrations
	require.NoError(t, modulekit.RunMigrationsDown(ctx, pool, modulekit.Default))

	// Verify SQL-managed tables are gone (exclude Go-managed migration tables)
	var count int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM pg_tables WHERE tablename LIKE 'core\_%' ESCAPE '\'
		   AND tablename NOT IN ('core_module_migrations', 'core_modules')`,
	).Scan(&count))
	require.Equal(t, 0, count, "expected no core schema tables after down migration")

	// Clear migration history to test idempotency
	require.NoError(t, db.InTx(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `TRUNCATE TABLE core_module_migrations`)
		return err
	}))

	// Verify up migration is idempotent
	require.NoError(t, modulekit.RunMigrations(ctx, pool, coremod.New()))
	for _, table := range expectedTables {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT FROM pg_tables WHERE tablename=$1)`, table,
		).Scan(&exists))
		require.True(t, exists, "table %s missing after re-up migration", table)
	}
}
