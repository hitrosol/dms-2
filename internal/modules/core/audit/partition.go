package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EnsurePartitions creates the current month's partition plus the next two,
// idempotently. Run at boot and weekly via maintenance routine.
func EnsurePartitions(ctx context.Context, db *pgxpool.Pool) error {
	now := time.Now().UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		start := first.AddDate(0, i, 0)
		end := start.AddDate(0, 1, 0)
		name := fmt.Sprintf("core_audit_log_%04d_%02d", start.Year(), int(start.Month()))
		sql := fmt.Sprintf(`
			CREATE TABLE IF NOT EXISTS %s PARTITION OF core_audit_log
			FOR VALUES FROM ('%s') TO ('%s');
		`, name, start.Format("2006-01-02"), end.Format("2006-01-02"))
		if _, err := db.Exec(ctx, sql); err != nil {
			return fmt.Errorf("ensure partition %s: %w", name, err)
		}
	}
	return nil
}
