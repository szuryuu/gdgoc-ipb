package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/store"
)

const (
	buyerReplyMaxWait     = 24 * time.Hour
	buyerReplyDeadlineGap = 6 * time.Hour
)

// RunBuyerReplyTimeouts gives the seller the case back at the earlier of 24 hours
// or six hours before the marketplace response deadline; missing deadlines use 24 hours.
func RunBuyerReplyTimeouts(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger, interval time.Duration) {
	sweep := func() {
		n, err := store.TimeoutBuyerReplies(ctx, pool, time.Now().UTC(), buyerReplyMaxWait, buyerReplyDeadlineGap)
		if err != nil {
			log.Warn("kembalikan kasus yang menunggu balasan pembeli gagal", "err", err)
		} else if n > 0 {
			log.Info("kasus dikembalikan ke keputusan seller setelah tenggat balasan", "count", n)
		}
	}

	sweep()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweep()
		}
	}
}
