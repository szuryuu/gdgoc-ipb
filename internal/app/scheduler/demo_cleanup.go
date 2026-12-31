package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/store"
)

// RunDemoCleanup menghapus toko demo yang idle lebih dari 24 jam, setiap interval.
// Juga menegakkan batas DEMO_MAX_SHOPS: kalau masih di atas batas, hapus toko idle terlama.
// Dipanggil dalam goroutine terpisah; berhenti saat ctx dibatalkan.
func RunDemoCleanup(ctx context.Context, pool *pgxpool.Pool, maxShops int, log *slog.Logger, interval time.Duration) {
	cleanup := func() {
		now := time.Now()
		q := store.New(pool)

		// Hapus toko demo yang idle lebih dari 24 jam.
		n, err := q.DeleteIdleDemoShops(ctx, now)
		if err != nil {
			log.Warn("hapus toko demo idle gagal", "err", err)
		} else if n > 0 {
			log.Info("toko demo idle dihapus", "count", n)
		}

		// Penegakan batas maksimal (kalau maxShops > 0).
		if maxShops <= 0 {
			return
		}
		count, err := q.CountDemoShops(ctx)
		if err != nil {
			log.Warn("hitung toko demo gagal", "err", err)
			return
		}
		for count > maxShops {
			deleted, err := q.DeleteOldestIdleDemoShop(ctx, now)
			if err != nil {
				log.Warn("hapus toko demo tertua gagal", "err", err)
				break
			}
			if deleted == "" {
				break // tidak ada toko idle
			}
			log.Info("toko demo tertua dihapus (batas)", "id", deleted)
			count--
		}

		// Bersihkan rate limit lama.
		_ = q.DeleteOldRateLimits(ctx, now)
	}

	cleanup() // jalankan sekali saat startup
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cleanup()
		}
	}
}
