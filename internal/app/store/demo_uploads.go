package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const DemoUploadSessionDailyCap = 2

var jakarta = time.FixedZone("Asia/Jakarta", 7*60*60)

// TryClaimDemoUpload atomically reserves one accepted test-case upload for both
// the demo shop/session and the global daily pool. It does not read file bytes or
// call a marketplace; callers invoke it immediately before creating the case.
func TryClaimDemoUpload(ctx context.Context, pool *pgxpool.Pool, shopID string, now time.Time, globalCap int) (bool, error) {
	if globalCap < 1 {
		return false, nil
	}
	day := now.In(jakarta).Format("2006-01-02")
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var globalCount, sessionCount int
	if _, err := tx.Exec(ctx, `
		INSERT INTO demo_upload_global_usage (day, count) VALUES ($1::date, 0)
		ON CONFLICT (day) DO NOTHING`, day); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count FROM demo_upload_global_usage WHERE day = $1::date FOR UPDATE`, day).Scan(&globalCount); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO demo_upload_usage (shop_id, day, count) VALUES ($1, $2::date, 0)
		ON CONFLICT (shop_id, day) DO NOTHING`, shopID, day); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count FROM demo_upload_usage WHERE shop_id = $1 AND day = $2::date FOR UPDATE`, shopID, day).Scan(&sessionCount); err != nil {
		return false, err
	}
	if globalCount >= globalCap || sessionCount >= DemoUploadSessionDailyCap {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE demo_upload_global_usage SET count = count + 1 WHERE day = $1::date`, day); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE demo_upload_usage SET count = count + 1 WHERE shop_id = $1 AND day = $2::date`, shopID, day); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}
