package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"dms-2/internal/platform/crypto"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL required")
		os.Exit(1)
	}
	pw := os.Getenv("NEW_PASSWORD")
	if pw == "" {
		pw = "changeme123"
	}
	hash, err := crypto.HashPassword(pw)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hash:", err)
		os.Exit(1)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pool:", err)
		os.Exit(1)
	}
	defer pool.Close()
	tag, err := pool.Exec(ctx, `UPDATE core_user SET password_hash=$1, failed_attempts=0, locked_until=NULL WHERE username='admin'`, hash)
	if err != nil {
		fmt.Fprintln(os.Stderr, "exec:", err)
		os.Exit(1)
	}
	fmt.Printf("admin password reset to %q (rows=%d)\n", pw, tag.RowsAffected())
}
