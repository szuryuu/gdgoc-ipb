package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var jakarta = time.FixedZone("Asia/Jakarta", 7*60*60)

// DemoUploadDenied says which daily limit refused a claim; DemoUploadOK means it was accepted.
type DemoUploadDenied int

const (
	DemoUploadOK         DemoUploadDenied = iota
	DemoUploadGlobalFull                  // DEMO_UPLOAD_DAILY_CAP, all demo shops together
	DemoUploadShopFull                    // DEMO_UPLOAD_SESSION_DAILY_CAP, this demo shop
)

// DemoUploadResetAt is when the daily counters roll over: the next midnight in Asia/Jakarta.
func DemoUploadResetAt(now time.Time) time.Time {
	y, m, d := now.In(jakarta).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, jakarta)
}

// TryClaimDemoUpload atomically reserves one accepted test-case upload for both
// the demo shop/session and the global daily pool. The caller must validate the
// request before calling this method. A cap below 1 refuses everything.
func TryClaimDemoUpload(ctx context.Context, pool *pgxpool.Pool, shopID string, now time.Time, globalCap, shopCap int) (string, DemoUploadDenied, error) {
	day := now.In(jakarta).Format("2006-01-02")
	if globalCap < 1 {
		return day, DemoUploadGlobalFull, nil
	}
	if shopCap < 1 {
		return day, DemoUploadShopFull, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", DemoUploadOK, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var globalCount, sessionCount int
	if _, err := tx.Exec(ctx, `
		INSERT INTO demo_upload_global_usage (day, count) VALUES ($1::date, 0)
		ON CONFLICT (day) DO NOTHING`, day); err != nil {
		return "", DemoUploadOK, err
	}
	if err := tx.QueryRow(ctx, `SELECT count FROM demo_upload_global_usage WHERE day = $1::date FOR UPDATE`, day).Scan(&globalCount); err != nil {
		return "", DemoUploadOK, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO demo_upload_usage (shop_id, day, count) VALUES ($1, $2::date, 0)
		ON CONFLICT (shop_id, day) DO NOTHING`, shopID, day); err != nil {
		return "", DemoUploadOK, err
	}
	if err := tx.QueryRow(ctx, `SELECT count FROM demo_upload_usage WHERE shop_id = $1 AND day = $2::date FOR UPDATE`, shopID, day).Scan(&sessionCount); err != nil {
		return "", DemoUploadOK, err
	}
	if globalCount >= globalCap {
		return day, DemoUploadGlobalFull, nil
	}
	if sessionCount >= shopCap {
		return day, DemoUploadShopFull, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE demo_upload_global_usage SET count = count + 1 WHERE day = $1::date`, day); err != nil {
		return "", DemoUploadOK, err
	}
	if _, err := tx.Exec(ctx, `UPDATE demo_upload_usage SET count = count + 1 WHERE shop_id = $1 AND day = $2::date`, shopID, day); err != nil {
		return "", DemoUploadOK, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", DemoUploadOK, err
	}
	return day, DemoUploadOK, nil
}

// ReleaseDemoUpload returns an unattached reservation after a failure before a
// case exists. Global and per-session counters are locked in the same order as
// TryClaimDemoUpload, so the decrement is atomic and race-free.
func ReleaseDemoUpload(ctx context.Context, pool *pgxpool.Pool, shopID, day string) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var globalCount, sessionCount int
	if err := tx.QueryRow(ctx, `SELECT count FROM demo_upload_global_usage WHERE day = $1::date FOR UPDATE`, day).Scan(&globalCount); err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count FROM demo_upload_usage WHERE shop_id = $1 AND day = $2::date FOR UPDATE`, shopID, day).Scan(&sessionCount); err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if globalCount < 1 || sessionCount < 1 {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE demo_upload_global_usage SET count = count - 1 WHERE day = $1::date`, day); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE demo_upload_usage SET count = count - 1 WHERE shop_id = $1 AND day = $2::date`, shopID, day); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// AttachDemoUpload marks the accepted reservation as belonging to a case.
func AttachDemoUpload(ctx context.Context, pool *pgxpool.Pool, shopID, caseID, day string) error {
	_, err := pool.Exec(ctx, `UPDATE cases SET demo_upload_day = $3::date, demo_upload_reserved = true, demo_upload_gemini_started = false WHERE shop_id = $1 AND id = $2`, shopID, caseID, day)
	return err
}

// ReleaseDemoUploadForCase returns a reservation only while no Gemini file has
// been sent. The case update and both counter decrements share one transaction.
func ReleaseDemoUploadForCase(ctx context.Context, pool *pgxpool.Pool, shopID, caseID string) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var day *time.Time
	var reserved, geminiStarted bool
	if err := tx.QueryRow(ctx, `SELECT demo_upload_day, demo_upload_reserved, demo_upload_gemini_started FROM cases WHERE shop_id = $1 AND id = $2 FOR UPDATE`, shopID, caseID).Scan(&day, &reserved, &geminiStarted); err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if !reserved || geminiStarted || day == nil {
		return false, nil
	}
	dayText := day.Format("2006-01-02")
	var globalCount, sessionCount int
	if err := tx.QueryRow(ctx, `SELECT count FROM demo_upload_global_usage WHERE day = $1::date FOR UPDATE`, dayText).Scan(&globalCount); err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count FROM demo_upload_usage WHERE shop_id = $1 AND day = $2::date FOR UPDATE`, shopID, dayText).Scan(&sessionCount); err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if globalCount < 1 || sessionCount < 1 {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE demo_upload_global_usage SET count = count - 1 WHERE day = $1::date`, dayText); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE demo_upload_usage SET count = count - 1 WHERE shop_id = $1 AND day = $2::date`, shopID, dayText); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE cases SET demo_upload_reserved = false WHERE shop_id = $1 AND id = $2`, shopID, caseID); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// MarkDemoUploadGeminiStarted makes a case reservation non-refundable.
func MarkDemoUploadGeminiStarted(ctx context.Context, pool *pgxpool.Pool, shopID, caseID string) error {
	_, err := pool.Exec(ctx, `UPDATE cases SET demo_upload_gemini_started = true WHERE shop_id = $1 AND id = $2 AND demo_upload_reserved`, shopID, caseID)
	return err
}
