// Package scheduler menjadwalkan pengingat tenggat, polling cadangan,
// dan pemulihan approval yang macet (status 'sending' > 2 menit).
package scheduler

import (
	"context"
	"log/slog"
	"time"
)

// AnalysisRecoverer adalah interface untuk memulihkan analisis yang macet.
type AnalysisRecoverer interface {
	RecoverStuck(ctx context.Context, maxAge time.Duration) (int, error)
}

// RunAnalysisRecovery menjalankan pemulihan pekerjaan 'running' yang macet setiap interval.
// Dipanggil dalam goroutine terpisah; berhenti saat ctx dibatalkan.
func RunAnalysisRecovery(ctx context.Context, q AnalysisRecoverer, log *slog.Logger, interval time.Duration) {
	// Two 180s observe_video calls plus one 120s upload can run actively;
	// 10 minutes leaves room for the short in-run retry without treating work as stuck.
	const stuckAge = 10 * time.Minute
	recover := func() {
		n, err := q.RecoverStuck(ctx, stuckAge)
		if err != nil {
			log.Warn("pemulihan analisis macet gagal", "err", err)
			return
		}
		if n > 0 {
			log.Info("analisis macet dipulihkan", "count", n)
		}
	}
	recover() // jalankan sekali saat startup
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			recover()
		}
	}
}

// ApprovalRecoverer adalah interface untuk memulihkan approval yang macet.
type ApprovalRecoverer interface {
	RecoverStuckSends(ctx context.Context, maxAge time.Duration) (int, error)
}

// RunRecovery menjalankan pemulihan approval 'sending' yang macet setiap interval.
// Dipanggil dalam goroutine terpisah; berhenti saat ctx dibatalkan.
func RunRecovery(ctx context.Context, r ApprovalRecoverer, log *slog.Logger, interval time.Duration) {
	const stuckAge = 2 * time.Minute
	recover := func() {
		n, err := r.RecoverStuckSends(ctx, stuckAge)
		if err != nil {
			log.Warn("pemulihan approval macet gagal", "err", err)
			return
		}
		if n > 0 {
			log.Info("approval macet dipulihkan", "count", n)
		}
	}
	recover() // jalankan sekali saat startup
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			recover()
		}
	}
}
