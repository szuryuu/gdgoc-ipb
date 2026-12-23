package agent

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"returjaga/internal/app/store"
)

// Queue menjalankan pekerja analisis: antrean agent_runs diklaim satu per satu (idempoten per kasus),
// dibatasi semaphore GEMINI_MAX_CONCURRENCY supaya RPM model dihormati.
type Queue struct {
	*Analyzer
	sem  chan struct{}
	wake chan struct{}
}

func NewQueue(a *Analyzer) *Queue {
	conc := 1
	if a.Concurrency > 0 {
		conc = a.Concurrency
	}
	return &Queue{Analyzer: a, sem: make(chan struct{}, conc), wake: make(chan struct{}, 1)}
}

// Run mengklaim dan menjalankan kasus yang mengantre sampai ctx selesai. Sekali-sekali memindai toko
// yang belum dibuka antarmukanya (webhook menyusul): kasus checking selalu masuk antrean, idempoten.
func (q *Queue) Run(ctx context.Context) {
	// Penyembuhan saat startup: kasus checking tanpa run aktif (mis. setelah demo-reset + restart)
	// langsung diantrekan tanpa menunggu ticker 30 detik.
	q.enqueueAll(ctx)
	rescan := time.NewTicker(30 * time.Second)
	defer rescan.Stop()
	for {
		if !q.claimAndRun(ctx) {
			select {
			case <-ctx.Done():
				return
			case <-q.wake:
			case <-rescan.C:
				q.enqueueAll(ctx)
			case <-time.After(2 * time.Second):
			}
		}
	}
}

// enqueueAll memindai semua toko untuk kasus checking yang belum diantrekan.
func (q *Queue) enqueueAll(ctx context.Context) {
	ids, err := store.New(q.Pool).ListShopIDs(ctx)
	if err != nil {
		q.log().Warn("daftar toko", "err", err)
		return
	}
	for _, id := range ids {
		q.Enqueue(ctx, id)
	}
}

// Wake membangunkan pekerja (dipanggil setelah kasus baru masuk antrean).
func (q *Queue) Wake() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// RunOne menjalankan satu kasus dari antrean (dipakai test SSE: menjalankan pekerja tanpa goroutine Run).
func (q *Queue) RunOne(ctx context.Context) bool {
	return q.claimAndRun(ctx)
}

// claimAndRun mengklaim satu kasus mengantre; false bila antrean kosong.
func (q *Queue) claimAndRun(ctx context.Context) bool {
	row, err := store.New(q.Pool).ClaimRun(ctx)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			q.log().Warn("klaim antrean", "err", err)
		}
		return false // antrean kosong
	}
	if row.ShopID == "" {
		return false
	}
	select {
	case q.sem <- struct{}{}:
	default:
		// Konkurensi penuh: kembalikan ke antrean, jalankan nanti. RunCase hanya boleh berjalan
		// dalam batas GEMINI_MAX_CONCURRENCY supaya RPM model tidak terlampaui.
		_ = store.New(q.Pool).DelayRun(ctx, store.DelayRunParams{ShopID: row.ShopID, CaseID: row.CaseID, NextAt: timePtr(q.now().Add(3 * time.Second))})
		return true
	}
	q.RunCase(ctx, row.ShopID, row.CaseID)
	<-q.sem
	return true
}

// Enqueue memasukkan semua kasus checking toko ke antrean (idempoten). Dengan ANALYZE_ONLY, kasus di
// luar daftar tetap checking dan mendapat langkah netral "Belum dijadwalkan".
func (q *Queue) Enqueue(ctx context.Context, shopID string) {
	s := store.New(q.Pool)
	_, _ = s.ReleaseQuotaBlockedCases(ctx, shopID)
	rows, err := s.ListCheckingCases(ctx, shopID)
	if err != nil {
		q.log().Warn("daftar kasus checking", "err", err)
		return
	}
	for _, c := range rows {
		if c.QuotaBlocked {
			continue
		}
		if !q.allowed(c.ID) {
			has, err := s.HasTrace(ctx, store.HasTraceParams{ShopID: shopID, CaseID: c.ID})
			if err == nil && !has {
				r := q.newRunner(ctx, shopID, c.ID, 1)
				now := q.now()
				_ = r.step(TraceStep{Round: 1, Stage: 1, Step: 1, Kind: "wait", Status: "skipped",
					StartedAt: &now, FinishedAt: &now, Label: "Belum dijadwalkan",
					Result: sp("Analisis tidak dijadwalkan untuk kasus ini.")})
			}
			continue
		}
		// ANALYZE_ONLY dicabut atau kasus masuk daftar: hapus penanda lama, lalu antrekan.
		_ = s.DeleteUnscheduledTrace(ctx, store.DeleteUnscheduledTraceParams{ShopID: shopID, CaseID: c.ID})
		if _, err := s.EnqueueRunForCase(ctx, store.EnqueueRunForCaseParams{ShopID: shopID, ID: c.ID}); err != nil {
			q.log().Warn("antrekan kasus", "case", c.ID, "err", err)
		}
	}
	q.Wake()
}

// RecoverStuck mengembalikan pekerjaan 'running' yang lebih tua dari maxAge ke antrean; dipanggil
// saat startup dan berkala oleh scheduler supaya crash tidak membuat kasus macet selamanya.
func (q *Queue) RecoverStuck(ctx context.Context, maxAge time.Duration) (int, error) {
	cutoff := q.now().Add(-maxAge)
	n, err := store.New(q.Pool).RecoverStuckRuns(ctx, &cutoff)
	if err != nil {
		return 0, err
	}
	if n > 0 {
		q.Wake() // bangunkan pekerja untuk mengklaim ulang
	}
	return int(n), nil
}

// allowed: ANALYZE_ONLY kosong = semua; terisi = hanya ID yang disebut.
func (q *Queue) allowed(caseID string) bool {
	return len(q.AnalyzeOnly) == 0 || q.AnalyzeOnly[caseID]
}

// RequeueCase menyiapkan ulang satu kasus (POST /api/cases/{id}/recheck): kembali ke checking,
// langkah analisis lama dihapus (putaran keputusan tidak), lalu masuk antrean.
func (q *Queue) RequeueCase(ctx context.Context, shopID, caseID string) error {
	s := store.New(q.Pool)
	if err := s.ResetCaseToChecking(ctx, store.ResetCaseToCheckingParams{ShopID: shopID, ID: caseID}); err != nil {
		return err
	}
	if err := s.ResetRunForCase(ctx, store.ResetRunForCaseParams{ShopID: shopID, CaseID: caseID}); err != nil {
		return err
	}
	if err := s.DeleteTraceAnalysis(ctx, store.DeleteTraceAnalysisParams{ShopID: shopID, CaseID: caseID}); err != nil {
		return err
	}
	if err := s.DeleteCaseSteps(ctx, store.DeleteCaseStepsParams{ShopID: shopID, CaseID: caseID}); err != nil {
		return err
	}
	q.Wake()
	return nil
}
