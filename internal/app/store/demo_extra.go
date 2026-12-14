// Extra queries untuk fitur toko demo per sesi (tidak digenerate sqlc).
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// IncrDemoRateLimit atomically increments the per-IP hourly counter and returns the new count.
// window_start is truncated to the hour.
func (q *Queries) IncrDemoRateLimit(ctx context.Context, ip string, now time.Time) (int, error) {
	window := now.UTC().Truncate(time.Hour)
	var count int
	err := q.db.QueryRow(ctx, `
		INSERT INTO demo_rate_limits (ip, window_start, count)
		VALUES ($1, $2, 1)
		ON CONFLICT (ip, window_start) DO UPDATE
			SET count = demo_rate_limits.count + 1
		RETURNING count
	`, ip, window).Scan(&count)
	return count, err
}

// DeleteOldRateLimits removes rate limit windows older than 2 hours.
func (q *Queries) DeleteOldRateLimits(ctx context.Context, now time.Time) error {
	cutoff := now.UTC().Truncate(time.Hour).Add(-2 * time.Hour)
	_, err := q.db.Exec(ctx, `DELETE FROM demo_rate_limits WHERE window_start < $1`, cutoff)
	return err
}

// CountDemoShops returns the total number of demo shops.
func (q *Queries) CountDemoShops(ctx context.Context) (int, error) {
	var count int
	err := q.db.QueryRow(ctx, `SELECT COUNT(*) FROM shops WHERE demo = true`).Scan(&count)
	return count, err
}

// DeleteOldestIdleDemoShop deletes the oldest demo shop that has:
//   - no currently active session (expires_at > now), AND
//   - no session created within the last 2 hours (recently active).
//
// Returns the deleted shop ID, or "" if no evictable shop is found.
func (q *Queries) DeleteOldestIdleDemoShop(ctx context.Context, now time.Time) (string, error) {
	recentCutoff := now.Add(-2 * time.Hour)
	var id string
	err := q.db.QueryRow(ctx, `
		DELETE FROM shops
		WHERE id = (
			SELECT s.id FROM shops s
			WHERE s.demo = true
			  AND NOT EXISTS (
			      SELECT 1 FROM sessions ss
			      WHERE ss.shop_id = s.id AND ss.expires_at > $1
			  )
			  AND NOT EXISTS (
			      SELECT 1 FROM sessions ss
			      WHERE ss.shop_id = s.id AND ss.created_at > $2
			  )
			ORDER BY s.created_at ASC
			LIMIT 1
		)
		RETURNING id
	`, now, recentCutoff).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// DeleteIdleDemoShops deletes demo shops with no active session created more than 24h ago.
// Returns the number of deleted shops.
func (q *Queries) DeleteIdleDemoShops(ctx context.Context, now time.Time) (int, error) {
	cutoff := now.Add(-24 * time.Hour)
	ct, err := q.db.Exec(ctx, `
		DELETE FROM shops
		WHERE demo = true
		  AND created_at < $1
		  AND NOT EXISTS (
		      SELECT 1 FROM sessions WHERE shop_id = shops.id AND expires_at > $2
		  )
	`, cutoff, now)
	if err != nil {
		return 0, err
	}
	return int(ct.RowsAffected()), nil
}
