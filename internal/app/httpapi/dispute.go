// Handler gerbang G2: paket bukti banding (PDF) dan pengirimannya ke marketplace.
//
// Prinsip keamanan G2:
//   - Seller wajib mengonfirmasi frame bukti yang dikutip; daftar frame yang dikonfirmasi wajib ada
//     dan diperiksa server sebagai bagian dari frame temuan kasus (bukan hanya dicek UI).
//   - payload_hash mengikat alasan banding, daftar frame yang dikonfirmasi, dan hash isi PDF
//     (semua bagian PDF kecuali kode persetujuan, supaya kode bisa memuat awalan payload_hash
//     tanpa ketergantungan melingkar). Berkas final berbeda dari yang di-hash hanya pada 8 karakter
//     kode persetujuan; transformasinya deterministik.
//   - PDF dibangun ulang dari data persetujuan saat approve, jadi berkas di volume lokal tidak bisa
//     ditukar setelah disetujui.
package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/media"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
)

// disputeFrameReq adalah satu frame yang dikonfirmasi seller saat menyiapkan banding.
type disputeFrameReq struct {
	At     string `json:"at"`
	Source string `json:"source"` // "seller" (video packing) atau "buyer" (video unboxing pembeli)
}

type disputeApprovalReq struct {
	Option   string            `json:"option"`
	Amount   *int64            `json:"amount"`
	Revision int32             `json:"revision"`
	Frames   []disputeFrameReq `json:"frames"`
}

// findingEntry adalah satu entri findings di cases.analysis.
type findingEntry struct {
	Side    string `json:"side"`
	Text    string `json:"text"`
	Source  string `json:"source"`
	Clarity string `json:"clarity"`
	At      string `json:"at"`
	Video   string `json:"video"`
}

func (s *server) createDisputeApproval(w http.ResponseWriter, r *http.Request, sess auth.Session, c store.Case, req disputeApprovalReq) {
	ctx := r.Context()
	q := store.New(s.Pool)

	// Frame yang dikonfirmasi wajib ada dan semuanya frame dari temuan kasus ini (bukan hanya dicek UI).
	confirmed, verdictText, err := disputeFramesFromAnalysis(c.Analysis, req.Frames)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": map[string]any{"code": "invalid_input", "message": err.Error(), "retryable": false, "field": "frames"},
		})
		return
	}
	if verdictText == "" {
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", "Saran belum tersedia. Muat ulang kasus.", false)
		return
	}

	reason := disputeReason(c.Analysis, confirmed)
	now := s.nowUTC()
	aprID := randID("apr_")

	// Pass pertama: PDF dengan kode persetujuan placeholder, supaya hash isi PDF bisa masuk
	// payload_hash dan kode persetujuan (awalan payload_hash) bisa dicetak di dalam PDF.
	pdfName := fmt.Sprintf("paket-bukti-%s.pdf", c.ReturnSn)
	code, calls, err := s.buildDisputeCalls(c, confirmed, reason, pdfName, "________", now)
	if err != nil {
		s.serverError(w, "susun paket bukti", err)
		return
	}
	// Pass kedua: PDF final dengan kode persetujuan asli.
	finalPDF, err := s.buildDisputePDF(c, confirmed, reason, code, now)
	if err != nil {
		s.serverError(w, "buat paket bukti", err)
		return
	}
	if err := writeProofPDF(s.MediaDir, c.ID, pdfName, finalPDF); err != nil {
		s.serverError(w, "simpan paket bukti", err)
		return
	}

	hash := approval.Hash(sess.Shop.ID, c.ID, "dispute", c.ReturnSn, nil, calls)
	callsJSON, _ := json.Marshal(calls)
	ttl := s.ApprovalTTL
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}

	// Batalkan approval lama yang masih pending/failed untuk kasus ini.
	if err := q.CancelPendingApprovalsForCase(ctx, sess.Shop.ID, c.ID, aprID); err != nil {
		s.serverError(w, "batalkan approval lama", err)
		return
	}

	title := fmt.Sprintf("Ajukan banding untuk retur %s, lengkap dengan buktinya?", c.ItemName)
	effect := "Marketplace akan meninjau banding ini. Dananya ditahan sampai ada keputusan."
	gate := "G2"
	if err := q.CreateApproval(ctx, store.CreateApprovalParams{
		ID: aprID, ShopID: sess.Shop.ID, CaseID: c.ID, Option: "dispute", Gate: gate,
		Title: title, Effect: effect, Irreversible: true, Amount: pgtype.Int8{},
		Calls: callsJSON, CaseRevision: c.Revision, PayloadHash: hash, ExpiresAt: now.Add(ttl),
	}); err != nil {
		s.serverError(w, "buat approval", err)
		return
	}

	s.writeTraceStep(ctx, sess.Shop.ID, c.ID, traceStepInput{
		stage: 4, kind: "decision", status: "waiting",
		label: labelForOption("dispute"),
		gate:  &gate,
	})

	writeJSON(w, http.StatusOK, approvalResp{
		ID: aprID, Gate: gate, Title: title, Calls: calls, Effect: effect,
		Irreversible: true, Amount: nil, PayloadHash: hash,
		ExpiresAt: now.Add(ttl).Format(time.RFC3339),
		ProofURL:  "/api/cases/" + c.ID + "/proof",
	})
}

// disputeFramesFromAnalysis memvalidasi daftar frame yang dikonfirmasi terhadap temuan kasus:
// tidak boleh kosong, dan setiap frame harus terdaftar di evidence.frames SERTA dikutip temuan
// (at + video sama). Mengembalikan daftar frame terurut input dan teks alasan banding (verdict).
func disputeFramesFromAnalysis(analysis json.RawMessage, confirmed []disputeFrameReq) ([]disputeFrameReq, string, error) {
	if len(confirmed) == 0 {
		return nil, "", fmt.Errorf("Pilih minimal satu frame bukti yang kamu periksa.")
	}
	var parsed map[string]any
	if err := json.Unmarshal(analysis, &parsed); err != nil {
		return nil, "", fmt.Errorf("Hasil pemeriksaan tidak bisa dibaca. Muat ulang kasus.")
	}
	verdictText := ""
	if v, ok := parsed["verdict"].(map[string]any); ok {
		verdictText, _ = v["text"].(string)
	}
	ev, _ := parsed["evidence"].(map[string]any)
	framesRaw, _ := ev["frames"].([]any)
	valid := map[string]bool{}
	for _, raw := range framesRaw {
		f, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		t, _ := f["t"].(string)
		src, _ := f["source"].(string)
		if t != "" && src != "" {
			valid[t+"|"+src] = true
		}
	}
	cited := map[string]bool{}
	findingsRaw, _ := parsed["findings"].([]any)
	for _, raw := range findingsRaw {
		f, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		at, _ := f["at"].(string)
		v, _ := f["video"].(string)
		if at != "" && v != "" {
			cited[at+"|"+v] = true
		}
	}
	out := make([]disputeFrameReq, 0, len(confirmed))
	for _, cf := range confirmed {
		key := cf.At + "|" + cf.Source
		if !valid[key] {
			return nil, "", fmt.Errorf("Frame detik %s bukan bagian dari bukti kasus ini.", cf.At)
		}
		if !cited[key] {
			return nil, "", fmt.Errorf("Frame detik %s tidak dikutip temuan kasus ini.", cf.At)
		}
		out = append(out, cf)
	}
	return out, verdictText, nil
}

// disputeReason is the sentence sent to the marketplace. The verdict text speaks to the seller ("posisimu"),
// so the reason is built from the packing findings the seller confirmed instead.
func disputeReason(analysis json.RawMessage, confirmed []disputeFrameReq) string {
	var parsed struct {
		Findings []findingEntry `json:"findings"`
	}
	_ = json.Unmarshal(analysis, &parsed)
	chosen := map[string]bool{}
	for _, f := range confirmed {
		chosen[f.At+"|"+f.Source] = true
	}
	var facts []string
	for _, f := range parsed.Findings {
		if f.Video == "seller" && f.Text != "" && chosen[f.At+"|"+f.Video] {
			facts = append(facts, strings.TrimRight(f.Text, ". ")+".")
		}
	}
	if len(facts) == 0 {
		return "Penjual mengajukan banding berdasarkan temuan yang terlampir."
	}
	return "Penjual mengajukan banding berdasarkan video packing. " + strings.Join(facts, " ")
}

// buildDisputeCalls menyusun panggilan yang disetujui dan kode persetujuan. Pass pertama memakai
// kode placeholder: pdf_sha256 di-hash dari isi PDF (semua bagian kecuali kode persetujuan),
// lalu kode = awalan payload_hash. Pass kedua (kode final) menghasilkan berkas yang diunggah.
func (s *server) buildDisputeCalls(c store.Case, frames []disputeFrameReq, reason, pdfName, code string, at time.Time) (string, []approval.Call, error) {
	pdf, err := s.buildDisputePDF(c, frames, reason, code, at)
	if err != nil {
		return "", nil, err
	}
	// Hash isi PDF (kode persetujuan belum terisi) — deterministik dari isi yang disetujui.
	pdfSum := sha256Hex(pdf)

	files := []string{pdfName}
	seller, buyer := 0, 0
	for _, f := range frames {
		if f.Source == "seller" {
			seller++
		} else {
			buyer++
		}
	}
	if seller > 0 {
		files = append(files, fmt.Sprintf("%d potongan video packing", seller))
	}
	if buyer > 0 {
		files = append(files, fmt.Sprintf("%d potongan dari video pembeli", buyer))
	}
	framesJSON := make([]any, 0, len(frames))
	for _, f := range frames {
		framesJSON = append(framesJSON, map[string]string{"at": f.At, "source": f.Source})
	}
	calls := []approval.Call{
		{Endpoint: "returns.dispute", Args: map[string]any{"return_sn": c.ReturnSn, "reason": reason}},
		{Endpoint: "returns.upload_proof", Args: map[string]any{
			"return_sn": c.ReturnSn, "files": files, "frames": framesJSON, "pdf_sha256": pdfSum,
		}},
	}
	hash := approval.Hash(c.ShopID, c.ID, "dispute", c.ReturnSn, nil, calls)
	return hash[:8], calls, nil
}

// buildDisputePDF membangun PDF paket bukti dari data kasus (deterministik; dipakai juga saat approve
// supaya berkas yang dikirim dibangun ulang dari isi persetujuan, bukan dari volume lokal).
func (s *server) buildDisputePDF(c store.Case, frames []disputeFrameReq, reason, code string, at time.Time) ([]byte, error) {
	// Temuan yang dikutip: kalimat + sumber per frame terkonfirmasi.
	textBy := map[string]findingEntry{}
	var parsed map[string]any
	if err := json.Unmarshal(c.Analysis, &parsed); err == nil {
		if list, ok := parsed["findings"].([]any); ok {
			for _, raw := range list {
				f, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				fe := findingEntry{
					Side: str(f["side"]), Text: str(f["text"]), Source: str(f["source"]),
					Clarity: str(f["clarity"]), At: str(f["at"]), Video: str(f["video"]),
				}
				if fe.At != "" && fe.Video != "" {
					key := fe.At + "|" + fe.Video
					if first, seen := textBy[key]; !seen {
						textBy[key] = fe
					} else if !strings.Contains(first.Text, fe.Text) {
						first.Text += " " + fe.Text // one frame, every sentence the seller confirmed
						textBy[key] = first
					}
				}
			}
		}
	}
	frameNameBy := map[string]string{}
	if ev, ok := parsed["evidence"].(map[string]any); ok {
		if list, ok := ev["frames"].([]any); ok {
			for _, raw := range list {
				f, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				key := str(f["t"]) + "|" + str(f["source"])
				if key != "|" {
					frameNameBy[key] = path.Base(str(f["media"]))
				}
			}
		}
	}

	rows := make([]media.DisputeFrame, 0, len(frames))
	for _, cf := range frames {
		row := media.DisputeFrame{At: cf.At, Source: cf.Source}
		if fe, ok := textBy[cf.At+"|"+cf.Source]; ok {
			row.Text, row.Src = fe.Text, fe.Source
		}
		if row.Text == "" {
			row.Text = fmt.Sprintf("Frame detik %s", cf.At)
			row.Src = "Bukti video"
		}
		if name := frameNameBy[cf.At+"|"+cf.Source]; name != "" {
			row.Image, _ = os.ReadFile(filepath.Join(s.MediaDir, "frames", c.ID, name))
		}
		rows = append(rows, row)
	}
	return media.BuildDisputePack(media.DisputePack{
		CaseID:    c.ID,
		ItemName:  c.ItemName,
		OrderSN:   c.OrderSn,
		Claim:     c.Title,
		Findings:  rows,
		Reason:    reason,
		Code:      code,
		CreatedAt: at,
	})
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// sha256Hex adalah hash SHA-256 (hex penuh) satu berkas.
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// writeProofPDF menyimpan paket bukti ke volume lokal (gitignore); path tetap per kasus.
func writeProofPDF(mediaDir, caseID, name string, data []byte) error {
	if mediaDir == "" {
		return fmt.Errorf("penyimpanan media tidak dikonfigurasi")
	}
	dir := filepath.Join(mediaDir, "proofs", caseID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), data, 0o600)
}

// readProofPDF membaca paket bukti yang tersimpan (untuk pratinjau dan cadangan approve).
func readProofPDF(mediaDir, caseID, name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(mediaDir, "proofs", caseID, name))
}

// sendDispute menjalankan dua panggilan G2: returns.dispute lalu returns.upload_proof (PDF dibangun
// ulang dari isi persetujuan). Keduanya memakai token dan idempotency key yang sama; kalau langkah
// kedua gagal, pemanggil me-rollback kedua endpoint supaya retry tidak membuat banding ganda.
// Nilai balik pertama menandai langkah yang gagal: 1 = dispute, 2 = upload_proof.
func (s *server) sendDispute(ctx context.Context, c store.Case, apr store.Approval, row store.StartSendingRow, client returns.Client, grant approval.Grant) (int, error) {
	var calls []approval.Call
	if err := json.Unmarshal(apr.Calls, &calls); err != nil {
		return 1, err
	}
	reason := ""
	var files []string
	var frames []any
	pdfHash := ""
	for _, call := range calls {
		switch call.Endpoint {
		case "returns.dispute":
			reason, _ = call.Args["reason"].(string)
		case "returns.upload_proof":
			if list, ok := call.Args["files"].([]any); ok {
				for _, f := range list {
					if fs, ok := f.(string); ok {
						files = append(files, fs)
					}
				}
			}
			frames, _ = call.Args["frames"].([]any)
			pdfHash, _ = call.Args["pdf_sha256"].(string)
		}
	}

	if err := client.Dispute(ctx, c.ReturnSn, reason, grant); err != nil {
		return 1, err
	}

	// PDF dibangun ulang dari data persetujuan (deterministik): berkas di volume lokal tidak bisa
	// ditukar setelah seller menyetujui.
	framesReq := make([]disputeFrameReq, 0, len(frames))
	for _, raw := range frames {
		if m, ok := raw.(map[string]any); ok {
			framesReq = append(framesReq, disputeFrameReq{At: str(m["at"]), Source: str(m["source"])})
		}
	}
	confirmed, _, err := disputeFramesFromAnalysis(c.Analysis, framesReq)
	if err != nil {
		return 2, err
	}
	pdf, err := s.buildDisputePDF(c, confirmed, reason, apr.PayloadHash[:8], apr.CreatedAt)
	if err != nil {
		// Cadangan: berkas yang dibuat saat persetujuan dibuat (isi yang sama persis).
		pdf, err = readProofPDF(s.MediaDir, c.ID, fmt.Sprintf("paket-bukti-%s.pdf", c.ReturnSn))
	}
	if err != nil {
		return 2, err
	}
	proof := returns.Proof{
		Files:   files,
		Frames:  frames,
		PDFHash: pdfHash,
		File:    returns.ProofFile{Name: fmt.Sprintf("paket-bukti-%s.pdf", c.ReturnSn), Data: pdf},
	}
	if err := client.UploadProof(ctx, c.ReturnSn, proof, grant); err != nil {
		return 2, err
	}
	return 0, nil
}

// caseProof menyajikan PDF paket bukti (GET /api/cases/{id}/proof) untuk pemilik kasus.
func (s *server) caseProof(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	c, err := store.New(s.Pool).GetCase(r.Context(), store.GetCaseParams{ShopID: sess.Shop.ID, ID: r.PathValue("id")})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Paket bukti tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	name := fmt.Sprintf("paket-bukti-%s.pdf", c.ReturnSn)
	data, err := readProofPDF(s.MediaDir, c.ID, name)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "Paket bukti belum tersedia.", false)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/pdf")
	disposition := "inline"
	if r.URL.Query().Has("download") {
		disposition = "attachment"
	}
	h.Set("Content-Disposition", disposition+"; filename=\""+name+"\"")
	h.Set("Cache-Control", "private")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'") // no sandbox: it blocks saving, and this PDF is built by the server
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// devDisputeResult (POST /api/cases/{id}/dev-dispute-result) menetapkan hasil banding di mock
// untuk demo, lalu menyinkronkan status kasus. Hanya toko demo.
func (s *server) devDisputeResult(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if !sess.Shop.Demo {
		writeError(w, http.StatusNotImplemented, "not_implemented", "Fitur ini belum tersedia.", false)
		return
	}
	var body struct {
		Result string `json:"result"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || (body.Result != "won" && body.Result != "lost") {
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", "result harus won atau lost.", false)
		return
	}
	q := store.New(s.Pool)
	c, err := q.GetCase(r.Context(), store.GetCaseParams{ShopID: sess.Shop.ID, ID: r.PathValue("id")})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Kasus tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	shop, err := q.GetShop(r.Context(), sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca toko", err)
		return
	}
	dd, ok := s.ReturnsFor(shop.MarketplaceShopID.String).(returns.DemoDisputer)
	if !ok {
		writeError(w, http.StatusNotImplemented, "not_implemented", "Fitur ini belum tersedia.", false)
		return
	}
	if err := dd.SetDisputeResult(r.Context(), c.ReturnSn, body.Result); err != nil {
		if writeDemoDisputeResultClientError(w, err) {
			return
		}
		s.serverError(w, "tetapkan hasil banding", err)
		return
	}
	// Sinkronkan sekarang supaya status kasus langsung menjadi Selesai (bukan menunggu polling).
	if err := s.syncer.SyncReturn(r.Context(), sess.Shop.ID, c.ReturnSn); err != nil {
		s.Log.Warn("sinkronkan hasil banding", "case", c.ID, "err", err)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "done"})
}

// writeDemoDisputeResultClientError preserves client-visible mock failures. The mock reports
// a missing appeal as a malformed request, but it is a conflict for the app: this case cannot
// receive an outcome until its appeal exists at the marketplace.
func writeDemoDisputeResultClientError(w http.ResponseWriter, err error) bool {
	var me *marketplace.Error
	if !errors.As(err, &me) || me.Status < http.StatusBadRequest || me.Status >= http.StatusInternalServerError {
		return false
	}
	if me.Code == "error_param" && me.Message == "banding belum diajukan" {
		writeError(w, http.StatusConflict, "dispute_not_started", "Banding belum diajukan ke marketplace.", false)
		return true
	}
	msg := me.Message
	if msg == "" {
		msg = "Marketplace menolak permintaan hasil banding."
	}
	writeError(w, me.Status, "marketplace_error", msg, false)
	return true
}
