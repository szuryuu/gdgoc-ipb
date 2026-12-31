package agent

import (
	"context"
	"errors"
	"runtime/debug"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"saksiretur/internal/app/store"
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
	// Pekerjaan yang sedang berjalan sebelum proses mati tidak boleh dihidupkan diam-diam:
	// seller perlu melihat kegagalan dan memilih Cek ulang.
	s := store.New(q.Pool)
	if rows, err := s.FailInterruptedRuns(ctx); err != nil {
		q.log().Warn("tandai pemeriksaan terputus", "err", err)
	} else {
		for _, row := range rows {
			persist, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			q.failCase(persist, s, row.ShopID, row.CaseID, "Pengecekan terputus karena server dimulai ulang. Coba cek ulang.")
			cancel()
		}
	}
	if _, err := s.ResumeInterruptedReevaluations(ctx); err != nil {
		q.log().Warn("lanjutkan penilaian ulang balasan", "err", err)
	}
	// Kasus checking tanpa pekerjaan aktif adalah kasus yang tidak pernah masuk antrean.
	// Jangan biarkan statusnya berbohong sebagai "Sedang dicek".
	if rows, err := s.MarkOrphanedCheckingCases(ctx); err != nil {
		q.log().Warn("tandai kasus belum dicek", "err", err)
	} else if len(rows) > 0 {
		q.log().Info("kasus belum dicek ditemukan saat startup", "count", len(rows))
	}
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
func (q *Queue) claimAndRun(ctx context.Context) (ran bool) {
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
	ran = true
	select {
	case q.sem <- struct{}{}:
	default:
		// Konkurensi penuh: kembalikan ke antrean, jalankan nanti. RunCase hanya boleh berjalan
		// dalam batas GEMINI_MAX_CONCURRENCY supaya RPM model tidak terlampaui.
		q.warnIf("kembalikan kasus ke antrean", row.CaseID, store.New(q.Pool).DelayRun(ctx, store.DelayRunParams{ShopID: row.ShopID, CaseID: row.CaseID, NextAt: timePtr(q.now().Add(3 * time.Second))}))
		return true
	}
	defer func() { <-q.sem }()
	defer func() {
		if recovered := recover(); recovered != nil {
			q.log().Error("pemeriksaan panic", "case", row.CaseID, "stack", string(debug.Stack()))
			persist, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if row.Kind == "reeval_after_reply" {
				q.failReevaluation(persist, row.ShopID, row.CaseID, "Penilaian balasan pembeli gagal. Pilihan sebelumnya tetap tersedia.")
			} else {
				q.failCase(persist, store.New(q.Pool), row.ShopID, row.CaseID, "Pengecekan gagal. Bukti kamu aman; coba cek ulang.")
			}
		}
	}()
	q.RunCase(ctx, row.ShopID, row.CaseID)
	return true
}

// Enqueue memasukkan semua kasus yang boleh diperiksa toko ke antrean (idempoten). Dengan ANALYZE_ONLY,
// kasus biasa di luar daftar tetap not_checked; kasus Uji Kasus selalu boleh diperiksa.
func (q *Queue) Enqueue(ctx context.Context, shopID string) {
	s := store.New(q.Pool)
	if _, err := s.ReleaseQuotaBlockedCases(ctx, shopID); err != nil && !errors.Is(err, context.Canceled) {
		q.log().Warn("lepas kasus yang menunggu kuota", "shop", shopID, "err", err)
	}
	rows, err := s.ListCheckingCases(ctx, shopID)
	if err != nil {
		q.log().Warn("daftar kasus checking", "err", err)
		return
	}
	for _, c := range rows {
		if c.QuotaBlocked {
			continue
		}
		if !q.allowed(c.ID) && !isTestCase(c.ReturnSn) {
			if _, err := s.SetCaseNotChecked(ctx, store.SetCaseNotCheckedParams{ShopID: shopID, ID: c.ID}); err != nil {
				q.log().Warn("tandai kasus tidak dipilih", "case", c.ID, "err", err)
				continue
			}
			has, err := s.HasTrace(ctx, store.HasTraceParams{ShopID: shopID, CaseID: c.ID})
			if err == nil && !has {
				r := q.newRunner(ctx, shopID, c.ID, 1)
				now := q.now()
				reason := "Pengecekan otomatis dimatikan untuk kasus ini."
				_ = r.step(TraceStep{Round: 1, Stage: 1, Step: 1, Kind: "wait", Status: "skipped",
					StartedAt: &now, FinishedAt: &now, Label: "Belum dijadwalkan",
					Result: sp("Analisis tidak dijadwalkan untuk kasus ini."), Catatan: &reason})
			}
			continue
		}
		// ANALYZE_ONLY dicabut atau kasus masuk daftar: ubah not_checked ke checking, lalu antrekan.
		if err := s.StartCaseCheck(ctx, store.StartCaseCheckParams{ShopID: shopID, ID: c.ID}); err != nil {
			q.log().Warn("mulai kasus yang diizinkan", "case", c.ID, "err", err)
			continue
		}
		_ = s.DeleteUnscheduledTrace(ctx, store.DeleteUnscheduledTraceParams{ShopID: shopID, CaseID: c.ID})
		if _, err := s.EnqueueRunForCase(ctx, store.EnqueueRunForCaseParams{ShopID: shopID, ID: c.ID}); err != nil {
			q.log().Warn("antrekan kasus", "case", c.ID, "err", err)
		}
	}
	q.Wake()
}

// RecoverStuck menggagalkan pekerjaan 'running' yang melewati batas watchdog.
func (q *Queue) RecoverStuck(ctx context.Context, maxAge time.Duration) (int, error) {
	cutoff := q.now().Add(-maxAge)
	s := store.New(q.Pool)
	rows, err := s.RecoverStuckRuns(ctx, &cutoff)
	if err != nil {
		return 0, err
	}
	requeued, err := s.RequeueStuckReevaluations(ctx, &cutoff)
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		if row.Status != "failed" {
			continue
		}
		persist, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		q.failCase(persist, store.New(q.Pool), row.ShopID, row.CaseID, "Pengecekan berhenti karena proses terlalu lama. Coba cek ulang.")
		cancel()
	}
	if len(rows) > 0 || requeued > 0 {
		q.Wake() // bangunkan pekerja untuk mengklaim ulang
	}
	return len(rows) + int(requeued), nil
}

// EnqueueCase adalah persetujuan eksplisit seller untuk memulai kasus yang belum dicek.
// Jalur ini sengaja melewati ANALYZE_ONLY: hanya sinkronisasi marketplace yang dibatasi env itu.
// Perubahan kasus dan pembuatan run harus atomik agar worker tidak melihat checking tanpa run.
func (q *Queue) EnqueueCase(ctx context.Context, shopID, caseID string) error {
	tx, err := q.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	s := store.New(tx)
	if err := s.StartCaseCheck(ctx, store.StartCaseCheckParams{ShopID: shopID, ID: caseID}); err != nil {
		return err
	}
	if err := s.ResetRunForCase(ctx, store.ResetRunForCaseParams{ShopID: shopID, CaseID: caseID}); err != nil {
		return err
	}
	if err := s.DeleteUnscheduledTrace(ctx, store.DeleteUnscheduledTraceParams{ShopID: shopID, CaseID: caseID}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	q.Wake()
	return nil
}

func isTestCase(returnSN string) bool { return strings.HasPrefix(returnSN, "DEMO-MOCK-") }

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
