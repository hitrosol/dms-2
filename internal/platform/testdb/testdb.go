// Package testdb spins up a fresh Postgres via testcontainers-go for each
// integration test package, runs all registered modules' migrations, and
// returns a connection pool.
package testdb

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	pgtc "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"dms-2/internal/platform/log"
	"dms-2/internal/platform/modulekit"

	_ "dms-2/internal/modules/core" // register core module
)

// New starts a Postgres container, runs all registered module migrations, and
// returns the pool. The container is automatically terminated at test end.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	pg, err := pgtc.Run(ctx, "postgres:16-alpine",
		pgtc.WithDatabase("test"),
		pgtc.WithUsername("test"),
		pgtc.WithPassword("test"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").
			WithOccurrence(2).WithStartupTimeout(60*time.Second)),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pg.Terminate(ctx) })

	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	// Migration 0004 needs app.collab_password set (used by CREATE ROLE format()).
	// Inject a placeholder via AfterConnect so every connection in the pool carries
	// the GUC — tests don't connect as that role unless they explicitly build a
	// separate pool for it (see sp3/document/migrations_role_int_test.go).
	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, `SET app.collab_password TO 'test_collab_pw'`)
		return err
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	logger := log.New("test")
	require.NoError(t, modulekit.EnsureMigrationsTable(ctx, pool))
	for _, m := range modulekit.Default.All() {
		require.NoError(t, modulekit.RunMigrations(ctx, pool, m), "migrate "+m.Name())
	}
	_ = logger
	return pool
}
