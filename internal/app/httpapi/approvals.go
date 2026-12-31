// Handler persetujuan G1 (gerbang keputusan seller):
//
//	POST /api/cases/{id}/approvals        – siapkan persetujuan (hash + TTL)
//	POST /api/approvals/{id}/approve      – setujui dan kirim ke marketplace
//	POST /api/approvals/{id}/cancel       – batalkan
//	GET  /api/audit                       – riwayat keputusan
//
// Prinsip keamanan:
//
//	– payload_hash disimpan di DB; isi yang dikirim ke marketplace HARUS cocok.
//	– Dua klik approve bersamaan: hanya satu berhasil (UPDATE atomic status → 'sending').
//	– Marketplace dipanggil dengan idempotency key (approval_id); retry aman.
//	– Kalau marketplace gagal: status kembali ke 'failed' (seller bisa mencoba lagi).
//	– 'sent' adalah terminal: tidak bisa disetujui ulang.
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/events"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/plans"
	"saksiretur/internal/app/rules"
	"saksiretur/internal/app/store"
)

// --- helper ---

// randID menghasilkan ID pendek (apr_xxxx atau aud_xxxx): prefix + 8 hex char.
func randID(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func ptrStr(s string) *string { return &s }

// pgtext membungkus string menjadi pgtype.Text Valid.
func pgtext(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// pgint8 membungkus int64 menjadi pgtype.Int8 Valid.
func pgint8(n int64) pgtype.Int8 { return pgtype.Int8{Int64: n, Valid: true} }

// nowUTC mengembalikan waktu sekarang di UTC, menggunakan s.Now jika tersedia.
func (s *server) nowUTC() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// --- createApproval: POST /api/cases/{id}/approvals ---

type createApprovalReq struct {
	Option   string `json:"option"`
	Amount   *int64 `json:"amount"`
	Revision int32  `json:"revision"`
}

// approvalResp adalah ApprovalRequest di docs/API.md.
type approvalResp struct {
	ID           string          `json:"id"`
	Gate         string          `json:"gate"`
	Title        string          `json:"title"`
	Calls        []approval.Call `json:"calls"`
	Effect       string          `json:"effect"`
	Irreversible bool            `json:"irreversible"`
	Amount       *int64          `json:"amount"`
	PayloadHash  string          `json:"payload_hash"`
	ExpiresAt    string          `json:"expires_at"`
	ProofURL     string          `json:"proof_url,omitempty"` // G2: tautan paket bukti PDF
}

func (s *server) createApproval(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	ctx := r.Context()
	caseID := r.PathValue("id")

	var req createApprovalReq
	var disputeReq disputeApprovalReq
	if err := json.NewDecoder(r.Body).Decode(&disputeReq); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", "Body tidak valid.", false)
		return
	}
	req = createApprovalReq{Option: disputeReq.Option, Amount: disputeReq.Amount, Revision: disputeReq.Revision}

	if req.Option != "accept" && req.Option != "partial" && req.Option != "dispute" && req.Option != "accept_offer" {
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", "option tidak valid.", false)
		return
	}

	q := store.New(s.Pool)
	c, err := q.GetCase(ctx, store.GetCaseParams{ShopID: sess.Shop.ID, ID: caseID})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Kasus tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}

	if c.DeadlineAt != nil && !s.nowUTC().Before(*c.DeadlineAt) {
		writeError(w, http.StatusConflict, "deadline_passed", "Batas waktu respons sudah lewat, jadi retur ini disetujui otomatis oleh marketplace.", false)
		return
	}
	if stale, staleErr := s.caseAnalysisStale(ctx, sess.Shop.ID, caseID); staleErr != nil {
		s.serverError(w, "baca versi analisis", staleErr)
		return
	} else if stale {
		writeError(w, http.StatusConflict, "analysis_stale", "Hasil ini dibuat versi pemeriksa lama. Periksa ulang untuk hasil terbaru.", false)
		return
	}
	if c.Status == "not_checked" || c.Status == "checking" || c.Status == "check_failed" || !validAnalysis(c) {
		writeError(w, http.StatusConflict, "check_pending", "Tunggu hasil cek bukti.", false)
		return
	}
	if c.Status != "needs_decision" {
		writeError(w, http.StatusConflict, "case_changed", "Kasus tidak lagi membutuhkan keputusan.", false)
		return
	}
	if run, runErr := q.GetRun(ctx, store.GetRunParams{ShopID: sess.Shop.ID, CaseID: caseID}); runErr == nil &&
		run.Kind == "reeval_after_reply" && (run.Status == "queued" || run.Status == "running") {
		writeError(w, http.StatusConflict, "check_pending", "Tunggu balasan pembeli selesai diperiksa.", true)
		return
	} else if runErr != nil && !errors.Is(runErr, pgx.ErrNoRows) {
		s.serverError(w, "baca status penilaian balasan", runErr)
		return
	}
	// G3 belum diimplementasikan di slice ini, tetapi tetap melewati gerbang analisis di atas.
	if req.Option == "accept_offer" {
		writeError(w, http.StatusNotImplemented, "not_implemented", "Fitur ini belum tersedia.", false)
		return
	}
	if c.Revision != req.Revision {
		writeError(w, http.StatusConflict, "case_changed", "Kasus berubah sejak saran ini dibuat. Muat ulang untuk melihat data terbaru.", false)
		return
	}

	// G2: banding dengan paket bukti; frame yang dikonfirmasi diperiksa server.
	if req.Option == "dispute" {
		s.createDisputeApproval(w, r, sess, c, disputeReq)
		return
	}

	// Validasi amount untuk partial.
	var amount *int64
	if req.Option == "partial" {
		if req.Amount == nil || *req.Amount < 1 || *req.Amount >= c.ItemPrice {
			msg := fmt.Sprintf("Nominal harus antara Rp1 dan %s.", rules.FormatRupiah(c.ItemPrice-1))
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": map[string]any{"code": "invalid_input", "message": msg, "retryable": false, "field": "amount"},
			})
			return
		}
		amount = req.Amount
	}

	// Bangun calls dan hash.
	var calls []approval.Call
	var title, effect string
	var irreversible bool

	switch req.Option {
	case "accept":
		calls = []approval.Call{{
			Endpoint: "returns.confirm",
			Args:     map[string]any{"return_sn": c.ReturnSn},
		}}
		title = fmt.Sprintf("Terima retur untuk %s?", c.ItemName)
		effect = "Dana dikembalikan ke pembeli. Barang retur dikirim ke kamu."
		irreversible = true
	case "partial":
		calls = []approval.Call{{
			Endpoint: "returns.offer",
			Args:     map[string]any{"return_sn": c.ReturnSn, "amount": *amount},
		}}
		title = fmt.Sprintf("Tawarkan refund %s untuk retur %s?", rules.FormatRupiah(*amount), c.ItemName)
		effect = "Pembeli akan menerima atau menolak tawaran ini."
		irreversible = false
	}

	hash := approval.Hash(sess.Shop.ID, caseID, req.Option, c.ReturnSn, amount, calls)
	callsJSON, _ := json.Marshal(calls)
	now := s.nowUTC()
	ttl := s.ApprovalTTL
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	expiresAt := now.Add(ttl)
	aprID := randID("apr_")

	// Batalkan approval lama yang masih pending/failed untuk kasus ini.
	if err := q.CancelPendingApprovalsForCase(ctx, sess.Shop.ID, caseID, aprID); err != nil {
		s.serverError(w, "batalkan approval lama", err)
		return
	}

	gate := "G1"
	amountPG := pgtype.Int8{}
	if amount != nil {
		amountPG = pgint8(*amount)
	}
	if err := q.CreateApproval(ctx, store.CreateApprovalParams{
		ID: aprID, ShopID: sess.Shop.ID, CaseID: caseID, Option: req.Option, Gate: gate,
		Title: title, Effect: effect, Irreversible: irreversible, Amount: amountPG,
		Calls: callsJSON, CaseRevision: c.Revision, PayloadHash: hash, ExpiresAt: expiresAt,
	}); err != nil {
		s.serverError(w, "buat approval", err)
		return
	}

	// Tulis langkah trace stage 4 (Keputusanmu) dengan status 'waiting'.
	s.writeTraceStep(ctx, sess.Shop.ID, caseID, traceStepInput{
		stage: 4, kind: "decision", status: "waiting",
		label: labelForOption(req.Option),
		gate:  &gate,
	})

	resp := approvalResp{
		ID: aprID, Gate: gate, Title: title, Calls: calls, Effect: effect,
		Irreversible: irreversible, Amount: amount, PayloadHash: hash,
		ExpiresAt: expiresAt.Format(time.RFC3339),
	}
	writeJSON(w, http.StatusOK, resp)
}

func labelForOption(option string) string {
	switch option {
	case "accept":
		return "Keputusanmu: Terima retur"
	case "partial":
		return "Keputusanmu: Tawarkan refund sebagian"
	case "dispute":
		return "Keputusanmu: Ajukan banding"
	case "accept_offer":
		return "Keputusanmu: Setujui tawaran balik"
	}
	return "Keputusanmu"
}

func actionForOption(option string) string {
	switch option {
	case "accept":
		return "Terima retur"
	case "partial":
		return "Tawarkan refund sebagian"
	case "dispute":
		return "Ajukan banding"
	case "accept_offer":
		return "Setujui tawaran balik"
	}
	return option
}

// --- approve: POST /api/approvals/{id}/approve ---

type approveReq struct {
	PayloadHash string `json:"payload_hash"`
}

func (s *server) approveAction(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	ctx := r.Context()
	aprID := r.PathValue("id")

	var req approveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.PayloadHash == "" {
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", "payload_hash wajib ada.", false)
		return
	}

	now := s.nowUTC()
	q := store.New(s.Pool)

	// Ambil approval terlebih dahulu untuk verifikasi payload_hash dan status.
	apr, err := q.GetApproval(ctx, store.GetApprovalParams{ID: aprID, ShopID: sess.Shop.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Persetujuan tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca approval", err)
		return
	}

	// Periksa kedaluwarsa pada tingkat approval.
	if now.After(apr.ExpiresAt) || apr.Status == "expired" {
		writeError(w, http.StatusConflict, "approval_expired", "Persetujuan sudah kedaluwarsa.", false)
		return
	}
	// Approval yang sudah dikirim tidak bisa disetujui lagi.
	if apr.Status == "sent" {
		writeError(w, http.StatusConflict, "approval_used", "Persetujuan sudah dipakai.", false)
		return
	}
	// Approval yang dibatalkan (termasuk yang digantikan karena jumlah diubah) →
	// case_changed agar UI menampilkan "kasusnya berubah", bukan "sudah dipakai".
	if apr.Status == "cancelled" {
		writeError(w, http.StatusConflict, "case_changed", "Persetujuan ini sudah digantikan oleh persetujuan baru. Muat ulang kasus.", false)
		return
	}
	// Periksa payload_hash.
	if req.PayloadHash != apr.PayloadHash {
		writeError(w, http.StatusConflict, "case_changed", "Hash payload tidak cocok. Muat ulang kasus.", false)
		return
	}

	// Periksa revision kasus.
	c, err := q.GetCase(ctx, store.GetCaseParams{ShopID: sess.Shop.ID, ID: apr.CaseID})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Kasus tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	if stale, staleErr := s.caseAnalysisStale(ctx, sess.Shop.ID, apr.CaseID); staleErr != nil {
		s.serverError(w, "baca versi analisis", staleErr)
		return
	} else if stale {
		writeError(w, http.StatusConflict, "analysis_stale", "Hasil ini dibuat versi pemeriksa lama. Periksa ulang untuk hasil terbaru.", false)
		return
	}
	if c.DeadlineAt != nil && !now.Before(*c.DeadlineAt) {
		writeError(w, http.StatusConflict, "deadline_passed", "Batas waktu respons sudah lewat, jadi retur ini disetujui otomatis oleh marketplace.", false)
		return
	}
	if c.Revision != apr.CaseRevision {
		writeError(w, http.StatusConflict, "case_changed", "Kasus berubah sejak persetujuan ini dibuat.", false)
		return
	}

	// StartSendingAndIssue: satu UPDATE atomic yang mengubah status 'pending'/'failed' → 'sending'
	// DAN menerbitkan token sekaligus. Dua goroutine yang masuk bersamaan:
	// hanya satu UPDATE berhasil (PostgreSQL serial), yang lain mendapat pgx.ErrNoRows → 409.
	// Penting: kalau 0 baris, BERHENTI sebelum memanggil marketplace.
	if s.ApprovalVerifier == nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Verifier tidak dikonfigurasi.", false)
		return
	}
	token, row, claimErr := s.ApprovalVerifier.StartSendingAndIssue(ctx, sess.Shop.ID, aprID)
	if errors.Is(claimErr, pgx.ErrNoRows) {
		// 0 baris: approval sedang dikirim oleh request lain, atau sudah dikirim/dibatalkan/kedaluwarsa.
		if apr.Status == "sending" {
			writeError(w, http.StatusConflict, "approval_in_progress", "Persetujuan sedang diproses oleh permintaan lain.", false)
		} else {
			writeError(w, http.StatusConflict, "approval_expired", "Persetujuan sudah kedaluwarsa.", false)
		}
		return
	}
	if claimErr != nil {
		s.serverError(w, "klaim kirim", claimErr)
		return
	}

	// Hitung langkah trace stage 5 (Kirim ke marketplace), attempt baru.
	stage5attempt := s.nextTraceAttempt(ctx, sess.Shop.ID, apr.CaseID, 1, 5, 1)
	gate := "G1"
	s.writeTraceStep(ctx, sess.Shop.ID, apr.CaseID, traceStepInput{
		stage: 5, step: 1, attempt: stage5attempt,
		kind: "write", status: "running",
		label: labelSendingForOption(row.Option),
		gate:  &gate,
	})

	// Panggil marketplace.
	shop, err := q.GetShop(ctx, sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca toko", err)
		return
	}
	client := s.ReturnsFor(shop.MarketplaceShopID.String)
	grant := approval.Grant{Token: token, ApprovalID: aprID, PayloadHash: req.PayloadHash}

	var marketErr error
	consumed := []string{}
	disputeStep := 0 // 1 = dispute gagal, 2 = upload_proof gagal (G2)
	switch row.Option {
	case "accept":
		consumed = append(consumed, "returns.confirm")
		marketErr = client.Confirm(ctx, c.ReturnSn, grant)
	case "partial":
		consumed = append(consumed, "returns.offer")
		marketErr = client.Offer(ctx, c.ReturnSn, row.Amount.Int64, grant)
	case "dispute":
		consumed = append(consumed, "returns.dispute", "returns.upload_proof")
		s.writeTraceStep(ctx, sess.Shop.ID, apr.CaseID, traceStepInput{
			stage: 5, step: 2, attempt: stage5attempt,
			kind: "write", status: "running",
			label: "Mengunggah paket bukti ke marketplace…",
		})
		disputeStep, marketErr = s.sendDispute(ctx, c, apr, row, client, grant)
	}

	if marketErr != nil {
		s.Log.Warn("kirim ke marketplace gagal", "option", row.Option, "step", disputeStep, "err", marketErr)
		// Marketplace gagal: rollback Consume (agar token bisa dipakai lagi saat retry).
		if s.ApprovalVerifier != nil {
			for _, ep := range consumed {
				s.logWriteErr("batalkan konsumsi token", aprID, s.ApprovalVerifier.RollbackConsume(ctx, aprID, ep))
			}
		}
		// Kembalikan status ke 'failed' (seller bisa mencoba lagi).
		s.logWriteErr("tandai approval gagal", aprID, q.MarkApprovalFailed(ctx, aprID))
		failedStep, failedLabel := 1, "Gagal dikirim ke marketplace."
		if row.Option == "dispute" {
			if disputeStep == 2 {
				failedStep, failedLabel = 2, "Paket bukti gagal diunggah ke marketplace."
			} else {
				failedLabel = "Banding gagal dikirim ke marketplace."
			}
		}
		s.writeTraceStep(ctx, sess.Shop.ID, apr.CaseID, traceStepInput{
			stage: 5, step: failedStep, attempt: stage5attempt,
			kind: "write", status: "failed",
			label:  failedLabel,
			result: ptrStr(marketErrMsg(marketErr)),
		})
		s.writeAuditEntry(ctx, sess, apr, row, now, "failed")
		s.publishTrace(sess.Shop.ID, apr.CaseID)

		var me *marketplace.Error
		if errors.As(marketErr, &me) {
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"error": map[string]any{
					"code":      "marketplace_error",
					"message":   me.Message,
					"retryable": true,
				},
			})
		} else {
			writeError(w, http.StatusBadGateway, "marketplace_error", "Marketplace tidak menjawab. Coba lagi.", true)
		}
		return
	}

	// Sukses: perbarui approval, kasus, trace, audit.
	approvedBy := sess.User.Name
	s.logWriteErr("tandai approval terkirim", aprID, q.MarkApprovalSent(ctx, store.MarkApprovalSentParams{ID: aprID, DecidedBy: approvedBy, DecidedAt: now}))

	// Perbarui trace stage 4 (Keputusanmu) → done.
	s.writeTraceStep(ctx, sess.Shop.ID, apr.CaseID, traceStepInput{
		stage: 4, step: 1, attempt: 1,
		kind: "decision", status: "done",
		label: labelForOption(row.Option),
		gate:  &gate,
	})

	// Perbarui trace stage 5 → done (G2 memakai dua langkah: dispute lalu upload_proof).
	phash := req.PayloadHash
	if row.Option == "dispute" {
		steps := []struct{ label, tool, result string }{
			{"Banding terkirim ke marketplace.", "returns.dispute", "Banding diajukan ke marketplace."},
			{"Paket bukti terkirim ke marketplace.", "returns.upload_proof", "Berkas bukti diunggah ke marketplace."},
		}
		for i, st := range steps {
			s.writeTraceStep(ctx, sess.Shop.ID, apr.CaseID, traceStepInput{
				stage: 5, step: i + 1, attempt: stage5attempt,
				kind: "write", status: "done",
				label:       st.label,
				tool:        ptrStr(st.tool),
				payloadHash: &phash,
				result:      ptrStr(st.result),
			})
		}
	} else {
		s.writeTraceStep(ctx, sess.Shop.ID, apr.CaseID, traceStepInput{
			stage: 5, step: 1, attempt: stage5attempt,
			kind: "write", status: "done",
			label:       labelSentForOption(row.Option),
			tool:        ptrStr(endpointForOption(row.Option)),
			payloadHash: &phash,
			result:      ptrStr("Terkirim ke marketplace."),
		})
	}

	// Tulis trace stage 6 (Tunggu hasil).
	stage6Status, stage6Label := stage6ForOption(row.Option)
	s.writeTraceStep(ctx, sess.Shop.ID, apr.CaseID, traceStepInput{
		stage: 6, step: 1, attempt: 1,
		kind: "wait", status: stage6Status,
		label: stage6Label,
	})

	// Perbarui status kasus.
	histEntry := buildHistoryEntry(now, row.Option, row.Amount.Int64)
	updatedCase := s.updateCaseAfterApproval(ctx, q, c, row, now, histEntry)
	// Marketplace baru saja berubah karena aksi ini: ambil statusnya sekarang, untuk retur ini saja.
	if err := s.syncer.SyncReturn(ctx, sess.Shop.ID, c.ReturnSn); err != nil && !errors.Is(err, context.Canceled) {
		s.Log.Warn("sinkron setelah aksi penjual gagal", "case", c.ID, "err", err)
	}

	s.writeAuditEntry(ctx, sess, apr, row, now, "sent")
	s.publishTrace(sess.Shop.ID, apr.CaseID)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "sent",
		"message": sentMessageForOption(row.Option),
		"case":    newCaseDetail(updatedCase, nil, false, nil),
	})
}

func marketErrMsg(err error) string {
	var me *marketplace.Error
	if errors.As(err, &me) && me.Message != "" {
		return me.Message
	}
	return "Marketplace tidak menjawab."
}

func labelSendingForOption(option string) string {
	switch option {
	case "accept":
		return "Mengirim konfirmasi retur ke marketplace…"
	case "partial":
		return "Mengirim tawaran refund ke marketplace…"
	case "dispute":
		return "Mengirim banding ke marketplace…"
	}
	return "Mengirim ke marketplace…"
}

func labelSentForOption(option string) string {
	switch option {
	case "accept":
		return "Konfirmasi retur terkirim ke marketplace."
	case "partial":
		return "Tawaran refund terkirim ke marketplace."
	}
	return "Terkirim ke marketplace."
}

func endpointForOption(option string) string {
	switch option {
	case "accept":
		return "returns.confirm"
	case "partial":
		return "returns.offer"
	}
	return ""
}

func stage6ForOption(option string) (status, label string) {
	switch option {
	case "accept":
		return "done", "Retur selesai. Dana dikembalikan ke pembeli."
	case "partial":
		return "waiting", "Menunggu balasan pembeli atas tawaran refund."
	case "dispute":
		return "waiting", "Menunggu keputusan marketplace atas banding."
	}
	return "done", "Selesai."
}

func sentMessageForOption(option string) string {
	switch option {
	case "accept":
		return "Retur diterima. Dana dikembalikan ke pembeli."
	case "partial":
		return "Tawaran refund terkirim. Menunggu balasan pembeli."
	case "dispute":
		return "Banding terkirim bersama buktinya."
	}
	return "Terkirim."
}

func buildHistoryEntry(now time.Time, option string, amount int64) map[string]any {
	var text, tool string
	switch option {
	case "accept":
		text = "Kamu menerima retur."
		tool = "returns.confirm"
	case "partial":
		text = fmt.Sprintf("Kamu menawarkan refund %s.", rules.FormatRupiah(amount))
		tool = "returns.offer"
	case "dispute":
		text = "Kamu mengajukan banding."
		tool = "returns.dispute"
	}
	return map[string]any{
		"at":   now.Format(time.RFC3339),
		"text": text,
		"tool": tool,
	}
}

func (s *server) updateCaseAfterApproval(ctx context.Context, q *store.Queries, c store.Case, row store.StartSendingRow, now time.Time, histEntry map[string]any) store.Case {
	var status string
	var outcome, offer, appeal json.RawMessage

	switch row.Option {
	case "accept":
		status = "done"
		outcome, _ = json.Marshal(map[string]any{
			"type":   "accepted",
			"amount": c.ItemPrice,
			"at":     now.Format(time.RFC3339),
		})
	case "partial":
		status = "waiting_buyer"
		offer, _ = json.Marshal(map[string]any{
			"amount":  row.Amount.Int64,
			"sent_at": now.Format(time.RFC3339),
			"counter": nil,
		})
	case "dispute":
		status = "appeal_in_progress"
		// Jumlah berkas bukti: PDF + tiap frame yang dikonfirmasi (potongan video).
		files := 1
		var calls []approval.Call
		if json.Unmarshal(row.Calls, &calls) == nil {
			for _, call := range calls {
				if call.Endpoint == "returns.upload_proof" {
					if frames, ok := call.Args["frames"].([]any); ok {
						files += len(frames)
					}
				}
			}
		}
		appeal, _ = json.Marshal(map[string]any{
			"submitted_at": now.Format(time.RFC3339),
			"files":        files,
			"expected_at":  now.Add(7 * 24 * time.Hour).Format(time.RFC3339),
		})
	}

	// Tambahkan entri history.
	var hist []any
	_ = json.Unmarshal(c.History, &hist)
	hist = append(hist, histEntry)
	histJSON, _ := json.Marshal(hist)

	s.logWriteErr("perbarui status kasus", c.ID, q.UpdateCaseStatus(ctx, store.UpdateCaseStatusParams{
		ShopID: c.ShopID, ID: c.ID, Status: status,
		Outcome: outcome, Offer: offer, Appeal: appeal, History: histJSON,
	}))

	// Kembalikan kasus yang sudah diperbarui untuk respons.
	c.Status = status
	c.Outcome = outcome
	c.Offer = offer
	c.Appeal = appeal
	c.History = histJSON
	c.Revision++
	return c
}

// --- cancelApproval: POST /api/approvals/{id}/cancel ---

func (s *server) cancelApproval(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	ctx := r.Context()
	aprID := r.PathValue("id")
	q := store.New(s.Pool)

	apr, err := q.GetApprovalForCancel(ctx, store.GetApprovalParams{ID: aprID, ShopID: sess.Shop.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		// Sudah dibatalkan atau dikirim: 204 tetap (idempotent).
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		s.serverError(w, "baca approval untuk batal", err)
		return
	}

	if err := q.CancelApproval(ctx, aprID, sess.Shop.ID); err != nil {
		s.serverError(w, "batalkan approval", err)
		return
	}

	// Catat pembatalan di audit.
	now := s.nowUTC()
	var calls []approval.Call
	_ = json.Unmarshal(apr.Calls, &calls)
	endpoints := make([]string, 0, len(calls))
	for _, call := range calls {
		endpoints = append(endpoints, call.Endpoint)
	}
	var amount pgtype.Int8
	if apr.Amount.Valid {
		amount = pgint8(apr.Amount.Int64)
	}
	s.logWriteErr("catat audit pembatalan", aprID, q.InsertAuditEntry(ctx, store.InsertAuditEntryParams{
		ID: randID("aud_"), ShopID: sess.Shop.ID, At: now,
		CaseID: apr.CaseID, Item: "", Action: actionForOption(apr.Option),
		Endpoints: endpoints, Amount: amount, ApprovedBy: sess.User.Name,
		Result: "cancelled", PayloadHash: apr.PayloadHash, ApprovalID: pgtext(aprID),
	}))

	// Perbarui trace stage 4 → cancelled.
	s.writeTraceStep(ctx, sess.Shop.ID, apr.CaseID, traceStepInput{
		stage: 4, step: 1, attempt: 1,
		kind: "decision", status: "cancelled",
		label: labelForOption(apr.Option),
	})
	s.publishTrace(sess.Shop.ID, apr.CaseID)

	w.WriteHeader(http.StatusNoContent)
}

// --- listAudit: GET /api/audit ---

type auditEntryResp struct {
	ID          string   `json:"id"`
	At          string   `json:"at"`
	CaseID      string   `json:"case_id"`
	Item        string   `json:"item"`
	Action      string   `json:"action"`
	Endpoints   []string `json:"endpoints"`
	Amount      *int64   `json:"amount"`
	ApprovedBy  string   `json:"approved_by"`
	Result      string   `json:"result"`
	PayloadHash string   `json:"payload_hash"`
}

func (s *server) listAudit(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	q := store.New(s.Pool)
	shop, err := q.GetShop(r.Context(), sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca paket riwayat", err)
		return
	}
	p := plans.Get(shop.PlanID)
	now := s.nowUTC()
	since := now.AddDate(0, 0, -p.HistoryDays)
	if p.HistoryMonths > 0 {
		since = now.AddDate(0, -p.HistoryMonths, 0)
	}
	entries, err := q.ListAuditEntriesSince(r.Context(), sess.Shop.ID, since)
	if err != nil {
		s.serverError(w, "baca audit", err)
		return
	}
	out := make([]auditEntryResp, 0, len(entries))
	for _, e := range entries {
		resp := auditEntryResp{
			ID: e.ID, At: e.At.UTC().Format(time.RFC3339),
			CaseID: e.CaseID, Item: e.Item, Action: e.Action,
			Endpoints: e.Endpoints, ApprovedBy: e.ApprovedBy,
			Result: e.Result, PayloadHash: e.PayloadHash,
		}
		if e.Endpoints == nil {
			resp.Endpoints = []string{}
		}
		if e.Amount.Valid {
			v := e.Amount.Int64
			resp.Amount = &v
		}
		out = append(out, resp)
	}
	writeJSON(w, http.StatusOK, map[string][]auditEntryResp{"entries": out})
}

// --- trace helpers ---

type traceStepInput struct {
	stage, step, attempt int // step default 1, attempt default 1
	kind, status         string
	label                string
	tool                 *string
	gate                 *string
	payloadHash          *string
	result               *string
}

// writeTraceStep menulis satu langkah trace ke DB dan mengumumkan lewat hub.
func (s *server) writeTraceStep(ctx context.Context, shopID, caseID string, in traceStepInput) {
	step := in.step
	if step == 0 {
		step = 1
	}
	attempt := in.attempt
	if attempt == 0 {
		attempt = 1
	}
	now := s.nowUTC()
	var finishedAt *time.Time
	if in.status != "running" && in.status != "waiting" && in.status != "queued" {
		finishedAt = &now
	}
	params := store.UpsertTraceParams{
		ShopID: shopID, CaseID: caseID, Round: 1,
		Stage: int32(in.stage), Step: int32(step), Attempt: int32(attempt),
		Kind: in.kind, Status: in.status,
		StartedAt: &now, FinishedAt: finishedAt,
		Label: in.label,
	}
	if in.tool != nil {
		params.Tool = pgtype.Text{String: *in.tool, Valid: true}
	}
	if in.gate != nil {
		params.Gate = pgtype.Text{String: *in.gate, Valid: true}
	}
	if in.payloadHash != nil {
		params.PayloadHash = pgtype.Text{String: *in.payloadHash, Valid: true}
	}
	if in.result != nil {
		params.ResultRingkas = pgtype.Text{String: *in.result, Valid: true}
	}
	s.logWriteErr("tulis trace", caseID, store.New(s.Pool).UpsertTrace(ctx, params))
}

// logWriteErr mencatat galat dari penulisan best-effort setelah/di sekitar pengiriman ke marketplace.
// Alur tidak berubah: yang dikirim sudah dikirim, jadi galat ini hanya boleh terlihat di log, bukan hilang.
func (s *server) logWriteErr(what, ref string, err error) {
	if err != nil {
		s.Log.Error(what+" gagal", "ref", ref, "err", err)
	}
}

// nextTraceAttempt mengembalikan nomor percobaan berikutnya untuk (round, stage, step).
func (s *server) nextTraceAttempt(ctx context.Context, shopID, caseID string, round, stage, step int) int {
	const sql = `SELECT COALESCE(MAX(attempt), 0) + 1 FROM case_trace
		WHERE shop_id = $1 AND case_id = $2 AND round = $3 AND stage = $4 AND step = $5`
	var n int32
	_ = s.Pool.QueryRow(ctx, sql, shopID, caseID, int32(round), int32(stage), int32(step)).Scan(&n)
	if n < 1 {
		n = 1
	}
	return int(n)
}

// publishTrace mempublikasikan event "trace" ke hub SSE untuk klien yang sedang menonton.
func (s *server) publishTrace(shopID, caseID string) {
	if s.Events == nil {
		return
	}
	s.Events.Publish(shopID+"/"+caseID, events.Event{Type: "trace", Data: map[string]string{
		"shop_id": shopID, "case_id": caseID,
	}})
}

// writeAuditEntry menyimpan satu entri audit untuk persetujuan ini.
func (s *server) writeAuditEntry(ctx context.Context, sess auth.Session, apr store.Approval, row store.StartSendingRow, now time.Time, result string) {
	var calls []approval.Call
	_ = json.Unmarshal(apr.Calls, &calls)
	endpoints := make([]string, 0, len(calls))
	for _, c := range calls {
		endpoints = append(endpoints, c.Endpoint)
	}

	// Item name dari kasus.
	c, err := store.New(s.Pool).GetCase(ctx, store.GetCaseParams{ShopID: sess.Shop.ID, ID: apr.CaseID})
	itemName := ""
	if err == nil {
		itemName = c.ItemName
	}

	var amount pgtype.Int8
	if row.Amount.Valid {
		amount = pgint8(row.Amount.Int64)
	}

	s.logWriteErr("catat audit", apr.ID, store.New(s.Pool).InsertAuditEntry(ctx, store.InsertAuditEntryParams{
		ID: randID("aud_"), ShopID: sess.Shop.ID, At: now,
		CaseID: apr.CaseID, Item: itemName, Action: actionForOption(row.Option),
		Endpoints: endpoints, Amount: amount, ApprovedBy: sess.User.Name,
		Result: result, PayloadHash: apr.PayloadHash,
		ApprovalID: pgtext(apr.ID),
	}))
}
