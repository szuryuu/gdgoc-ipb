package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/store"
	"saksiretur/internal/platform"
)

// caseEvents adalah SSE GET /api/cases/{id}/events (docs/API.md): mengirim snapshot langkah trace,
// lalu tiap langkah baru (event trace) sampai pemeriksaan selesai (done) atau gagal (failed).
func (s *server) caseEvents(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	id := r.PathValue("id")
	ctx := r.Context()
	q := store.New(s.Pool)
	c, err := q.GetCase(ctx, store.GetCaseParams{ShopID: sess.Shop.ID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Kasus tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		s.serverError(w, "aliran peristiwa", errors.New("http.Flusher tidak tersedia"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	fl.Flush()

	send := func(event string, data any) bool {
		b, err := json.Marshal(data)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil {
			return false
		}
		fl.Flush()
		return true
	}

	// Snapshot terkini dari database: pelanggan yang menyambung belakangan (atau setelah restart app)
	// tidak kehilangan langkah yang sudah terjadi.
	rows, err := q.ListTrace(ctx, store.ListTraceParams{ShopID: sess.Shop.ID, CaseID: id})
	if err != nil {
		s.Log.Warn("baca trace", "err", err)
		return
	}
	for _, row := range rows {
		if !send("trace", traceStepFromRow(row)) {
			return
		}
	}

	// Kasus sudah selesai diperiksa sebelum tersambung: tutup aliran dengan hasil akhirnya.
	if c.Status != "checking" {
		send("done", map[string]string{"status": c.Status})
		return
	}

	ch, cancel := s.Events.Subscribe(sess.Shop.ID + "/" + id)
	defer cancel()
	tick := time.NewTicker(15 * time.Second) // komentar SSE supaya proxy tidak memutus aliran
	defer tick.Stop()
	shutdown := platform.ShutdownSignal(ctx) // server berhenti: akhiri aliran supaya Shutdown tidak menunggu klien
	for {
		select {
		case <-ctx.Done():
			return
		case <-shutdown:
			return
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			fl.Flush()
		case e := <-ch:
			if !send(e.Type, e.Data) {
				return
			}
			if e.Type == "done" || e.Type == "failed" {
				return
			}
		}
	}
}

// traceStepFromRow memetakan baris case_trace ke bentuk JSON DRAF trace kasus.
func traceStepFromRow(r store.CaseTrace) map[string]any {
	out := map[string]any{
		"round": r.Round, "stage": r.Stage, "step": r.Step, "attempt": r.Attempt, "kind": r.Kind, "status": r.Status,
		"label": r.Label,
	}
	if r.StartedAt != nil {
		out["started_at"] = r.StartedAt.UTC().Format(time.RFC3339)
	}
	if r.FinishedAt != nil {
		out["finished_at"] = r.FinishedAt.UTC().Format(time.RFC3339)
	}
	// Kolom opsional: null bila kosong, sesuai kontrak (bukan string kosong).
	if r.Tool.Valid {
		out["tool"] = r.Tool.String
	}
	if r.ParamsRingkas.Valid {
		out["params_ringkas"] = r.ParamsRingkas.String
	}
	if r.ResultRingkas.Valid {
		out["result_ringkas"] = r.ResultRingkas.String
	}
	if r.PayloadHash.Valid {
		out["payload_hash"] = r.PayloadHash.String
	}
	if r.Gate.Valid {
		out["gate"] = r.Gate.String
	}
	if r.Confidence.Valid {
		out["confidence"] = r.Confidence.String
	}
	if r.StatusText.Valid {
		out["status_text"] = r.StatusText.String
	}
	if r.Catatan.Valid {
		out["catatan"] = r.Catatan.String
	}
	if r.InputTokens.Valid {
		out["input_tokens"] = r.InputTokens.Int32
	}
	if r.OutputTokens.Valid {
		out["output_tokens"] = r.OutputTokens.Int32
	}
	return out
}

// caseTrace adalah GET /api/cases/{id}/trace: semua catatan trace kasus, urut round/stage/step/attempt.
func (s *server) caseTrace(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	rows, err := store.New(s.Pool).ListTrace(r.Context(), store.ListTraceParams{ShopID: sess.Shop.ID, CaseID: r.PathValue("id")})
	if err != nil {
		s.serverError(w, "baca trace", err)
		return
	}
	steps := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		steps = append(steps, traceStepFromRow(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"case_id": r.PathValue("id"), "steps": steps})
}

// recheckCase adalah POST /api/cases/{id}/recheck: kasus kembali ke checking dan masuk antrean analisis.
// Endpoint dev: hanya aktif saat DEMO_MODE dan toko marketplace terhubung, dilindungi sesi dan X-Requested-With (sudah global untuk POST).
func (s *server) recheckCase(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if !s.DemoMode || !sess.Shop.Connected {
		writeError(w, http.StatusNotImplemented, "not_implemented", "Fitur ini belum tersedia.", false)
		return
	}
	// Tanpa pemeriksa (env test), jawab 501, bukan crash.
	if s.Analyzer == nil {
		writeError(w, http.StatusNotImplemented, "not_implemented", "Fitur ini belum tersedia.", false)
		return
	}
	id := r.PathValue("id")
	q := store.New(s.Pool)
	c, err := q.GetCase(r.Context(), store.GetCaseParams{ShopID: sess.Shop.ID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Kasus tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	if c.Status == "not_checked" {
		if err := s.Analyzer.EnqueueCase(r.Context(), sess.Shop.ID, id); err != nil {
			s.serverError(w, "mulai pemeriksaan kasus", err)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if c.Status == "checking" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if c.Status != "needs_decision" && c.Status != "check_failed" {
		writeError(w, http.StatusConflict, "case_changed", "Kasus sudah tidak bisa diperiksa ulang.", false)
		return
	}
	if c.Status == "needs_decision" && c.DeadlineAt != nil && !s.nowUTC().Before(*c.DeadlineAt) {
		writeError(w, http.StatusConflict, "deadline_passed", "Batas waktu respons sudah lewat, jadi kasus tidak bisa diperiksa ulang.", false)
		return
	}
	if err := s.Analyzer.RequeueCase(r.Context(), sess.Shop.ID, id); err != nil {
		s.serverError(w, "siapkan ulang kasus", err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
