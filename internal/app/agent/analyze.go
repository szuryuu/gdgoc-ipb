package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"saksiretur/internal/app/events"
	"saksiretur/internal/app/plans"
	"saksiretur/internal/app/rules"
	"saksiretur/internal/app/store"
)

// marketplaceShop membawa shop_id marketplace untuk membuat klien returns/orders per toko.
type marketplaceShop struct {
	marketplaceShopID string
}

// RunCase menjalankan pemeriksaan satu kasus yang sudah diklaim pekerja (status agent_runs = running).
// Idempoten: kasus yang sudah bukan checking langsung selesai tanpa kerja. Semua langkah tersimpan di
// case_trace, hasil di cases.analysis; hub mengumumkan tiap langkah untuk SSE.
func (a *Analyzer) RunCase(ctx context.Context, shopID, caseID string) {
	runKind := "check"
	defer func() {
		if ctx.Err() == nil {
			return
		}
		persist, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if runKind == "reeval_after_reply" {
			a.failReevaluation(persist, shopID, caseID, "Penilaian balasan pembeli terputus. Pilihan sebelumnya tetap tersedia.")
		} else {
			a.failCase(persist, store.New(a.Pool), shopID, caseID, "Pengecekan terputus karena server dimulai ulang. Coba cek ulang.")
		}
	}()
	q := store.New(a.Pool)
	run, err := q.GetRun(ctx, store.GetRunParams{ShopID: shopID, CaseID: caseID})
	if err != nil {
		a.log().Warn("baca antrean kasus", "case", caseID, "err", err)
		return
	}
	if run.Status != "running" {
		return
	}
	runKind = run.Kind
	shop, err := q.GetShop(ctx, shopID)
	if err != nil {
		a.failCase(ctx, q, shopID, caseID, "toko tidak ditemukan")
		return
	}
	c, err := q.GetCase(ctx, store.GetCaseParams{ShopID: shopID, ID: caseID})
	if err != nil {
		a.failCase(ctx, q, shopID, caseID, "kasus tidak ditemukan")
		return
	}
	if run.Kind == "reeval_after_reply" {
		if c.Status != "needs_decision" || c.BuyerReplyStatus != "answered" {
			a.warnIf("tutup balasan yang sudah dinilai", caseID, q.FinishRun(ctx, store.FinishRunParams{ShopID: shopID, CaseID: caseID, Status: "done"}))
			return
		}
		a.reevaluateAfterReply(ctx, shopID, c, run)
		return
	}
	if c.Status != "checking" {
		// Sudah dianalisis (mis. lewat pemicu lain): tidak ada yang dikerjakan.
		a.warnIf("tutup pekerjaan yang sudah selesai", caseID, q.FinishRun(ctx, store.FinishRunParams{ShopID: shopID, CaseID: caseID, Status: "done"}))
		return
	}

	r := a.newRunner(ctx, shopID, caseID, int(run.Attempt)+1)
	r.recheck = run.CheckStep == "recheck"
	mp := marketplaceShop{marketplaceShopID: shop.MarketplaceShopID.String}
	a.setRunState(ctx, q, shopID, caseID, "running", "received", nil, "")

	d, err := a.fetchData(r, mp)
	if err != nil {
		a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved)
		if errors.Is(err, ErrRetryExhausted) {
			a.delayCase(ctx, r, q, err, "Layanan pemeriksaan sementara tidak tersedia. Dicoba lagi otomatis.")
			return
		}
		a.log().Warn("ambil data kasus gagal", "case", caseID, "err", err)
		a.failCase(ctx, q, shopID, caseID, "Data kasus tidak bisa diambil dari marketplace. Coba lagi nanti.")
		return
	}
	if c.DemoUploadGeminiStarted {
		d.geminiFileSent = true
	}
	// Gemini Files and preprocessing derivatives are evidence copies, never retained after this single case run.
	defer a.cleanupVideoWork(d, caseID)
	defer func() {
		for _, name := range d.videoFiles {
			if a.Video != nil {
				if err := a.Video.DeleteVideo(context.Background(), name); err != nil {
					a.log().Warn("hapus file Gemini", "case", caseID, "err", err)
				}
			}
		}
	}()

	// Frame bersifat turunan lokal dari video; kegagalannya tidak boleh menghentikan keputusan.
	a.setRunState(ctx, q, shopID, caseID, "running", "uploading", nil, "")
	if err := a.extractEvidenceFrames(ctx, d, caseID); err != nil {
		// One unreadable preview is not fatal; stop only when no video could be opened at all.
		if len(d.frames) == 0 && c.DemoUploadReserved && !d.geminiFileSent {
			a.log().Warn("video kasus uji tidak bisa dibuka", "case", caseID, "err", err)
			a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, true)
			a.failCase(ctx, q, shopID, caseID, "Video bukti tidak bisa diproses. Coba unggah lagi nanti.")
			return
		}
		a.log().Warn("ekstrak frame video", "case", caseID, "err", err)
	}

	hash := contentHash(d, fmt.Sprintf("%s|%s|votes=%d|thinking=%s", a.ModelName, a.VideoModel, a.VideoVotes, a.VideoThinking))

	// Cache berdasarkan isi kasus (bukan toko): kasus identik memakai hasil yang sama tanpa panggilan model.
	// Juga untuk Periksa ulang: bukti yang sama harus memberi saran yang sama. Bukti, aturan, prompt atau model
	// yang berubah mengubah hash, jadi pemeriksaan baru tetap jalan.
	if !d.evidenceUnread() {
		if cached, err := q.GetAnalysisCache(ctx, hash); err == nil {
			a.log().Info("cache dipakai", "case", caseID, "model", a.ModelName)
			cachedAnalysis, dec, verdictText, cerr := a.applyCache(ctx, r, cached.Analysis, c, d)
			if cerr != nil {
				a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved && !d.geminiFileSent)
				a.failCase(ctx, q, shopID, caseID, "Hasil tersimpan tidak bisa dipakai.")
				return
			}
			if err := a.commitCaseResult(ctx, c, cachedAnalysis, dec, verdictText, hash, true, shopID, caseID); err != nil {
				a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved && !d.geminiFileSent)
				a.failCase(ctx, q, shopID, caseID, "Hasil tersimpan tidak bisa disimpan.")
				return
			}
			a.setRunState(ctx, q, shopID, caseID, "done", "done", nil, "")
			r.publish(events.Event{Type: "done", Data: map[string]string{"status": "needs_decision"}})
			return
		}
	}

	// Kasus identik yang sudah ada di cache tidak memakai kuota. Reservasi ini dilakukan
	// tepat sebelum panggilan model dan dikunci per toko oleh database.
	plan := plans.Get(shop.PlanID)
	allowed, err := q.ClaimMonthlyCheck(ctx, store.ClaimMonthlyCheckParams{
		ShopID: shopID, CaseID: caseID, MaxChecks: plans.ChecksLimit(plan, shop.Demo, a.DemoChecksPerMonth),
	})
	if err != nil {
		a.failCase(ctx, q, shopID, caseID, "Kuota pemeriksaan tidak bisa dicek. Coba lagi nanti.")
		return
	}
	if !allowed.Valid || !allowed.Bool {
		const msg = "Pemeriksaan bulan ini sudah habis."
		a.warnIf("tandai kasus menunggu kuota", caseID, q.SetCaseQuotaBlocked(ctx, store.SetCaseQuotaBlockedParams{ShopID: shopID, ID: caseID}))
		if err := q.BlockRunForQuota(ctx, store.BlockRunForQuotaParams{ShopID: shopID, CaseID: caseID, Error: pgtext(msg)}); err != nil {
			a.log().Warn("tunda kasus karena kuota paket", "case", caseID, "err", err)
		}
		return
	}

	// Model mengamati; aturan memutuskan; model menjelaskan. Urutan tahap tidak di-hardcode di luar ini.
	a.setRunState(ctx, q, shopID, caseID, "running", "matching", nil, "")
	obs, err := a.observe(r, d, mp)
	if err != nil {
		if errors.Is(err, ErrRetryLimit) {
			if !d.geminiFileSent {
				a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved)
			}
			a.failCase(ctx, q, shopID, caseID, busyFailureMessage())
			return
		}
		if errors.Is(err, ErrQuotaExhausted) {
			if !d.geminiFileSent {
				a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved)
			}
			a.delayCase(ctx, r, q, err, "Pemeriksaan sementara tertunda.")
			return
		}
		a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved && !d.geminiFileSent)
		a.log().Warn("pemeriksaan model gagal", "case", caseID, "err", err)
		if errors.Is(err, errRequiredEvidence) {
			a.failCase(ctx, q, shopID, caseID, "Bukti pembeli tidak bisa dibaca. Coba periksa ulang nanti.")
		} else {
			a.failCase(ctx, q, shopID, caseID, "Bukti tidak bisa diperiksa. Coba periksa ulang nanti.")
		}
		return
	}

	facts := rules.Case{ReasonCode: c.ReasonCode, ItemPrice: c.ItemPrice, Qty: qtyOf(d), VideoAvailable: d.packingObserved(), BuyerVideoAvailable: d.buyerVideoReady}
	a.setRunState(ctx, q, shopID, caseID, "running", "calculating", nil, "")
	dec := rules.Evaluate(obs, facts)
	if dec.Failed {
		a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved && !d.geminiFileSent)
		a.failCase(ctx, q, shopID, caseID, "Bukti tidak bisa dibaca dengan cukup yakin. Coba periksa ulang nanti.")
		return
	}

	verdictText, err := a.explain(r, d, obs, dec)
	if err != nil {
		if errors.Is(err, ErrRetryLimit) {
			a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved && !d.geminiFileSent)
			a.failCase(ctx, q, shopID, caseID, busyFailureMessage())
			return
		}
		if errors.Is(err, ErrRetryExhausted) {
			a.delayCase(ctx, r, q, err, "Pemeriksaan sementara tertunda.")
			return
		}
		a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved && !d.geminiFileSent)
		a.failCase(ctx, q, shopID, caseID, "Penjelasan pemeriksaan tidak bisa disiapkan. Coba periksa ulang nanti.")
		return
	}

	a.addCitedFrames(ctx, d, caseID, presentedFindings(c, obs))
	analysis := a.composeAnalysis(c, d, obs, dec, verdictText, facts)
	if err := a.commitCaseResult(ctx, c, analysis, dec, verdictText, hash, !r.noCache && !d.evidenceUnread(), shopID, caseID); err != nil {
		a.refundDemoUploadBeforeGemini(ctx, shopID, caseID, c.DemoUploadReserved && !d.geminiFileSent)
		a.failCase(ctx, q, shopID, caseID, "Hasil pemeriksaan tidak bisa disimpan.")
		return
	}
	a.setRunState(ctx, q, shopID, caseID, "done", "done", nil, "")
	r.publish(events.Event{Type: "done", Data: map[string]string{"status": "needs_decision"}})
	a.log().Info("pemeriksaan selesai", "case", caseID, "saran", dec.Option, "confidence", dec.Confidence)
}

func (a *Analyzer) refundDemoUploadBeforeGemini(ctx context.Context, shopID, caseID string, shouldRefund bool) {
	if !shouldRefund {
		return
	}
	if _, err := store.ReleaseDemoUploadForCase(ctx, a.Pool, shopID, caseID); err != nil {
		a.log().Warn("kembalikan slot unggah demo", "case", caseID, "err", err)
	}
}

func qtyOf(d *caseData) int {
	if len(d.detail.Item) == 0 || d.detail.Item[0].Amount < 1 {
		return 1
	}
	return d.detail.Item[0].Amount
}

// failCase menandai pemeriksaan gagal: langkah failed, kasus check_failed, SSE failed.
func (a *Analyzer) failCase(ctx context.Context, q *store.Queries, shopID, caseID, msg string) {
	if ctx.Err() != nil {
		persist, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		ctx = persist
		q = store.New(a.Pool)
	}
	// Release before terminal writes so a database error in trace/case persistence
	// cannot leave a monthly reservation stuck after any terminal failure path.
	if _, err := q.ReleaseMonthlyCheck(ctx, store.ReleaseMonthlyCheckParams{ShopID: shopID, CaseID: caseID}); err != nil {
		a.log().Warn("lepaskan kuota pemeriksaan gagal", "case", caseID, "err", err)
	}
	r := a.newRunner(ctx, shopID, caseID, 1)
	step := TraceStep{Round: 1, Stage: 1, Step: 1, Kind: "analyze", Status: "failed",
		Label: "Pemeriksaan berhenti", Result: sp(msg)}
	now := a.now()
	step.StartedAt = &now
	step.FinishedAt = &now
	_ = r.step(step)
	a.warnIf("tandai kasus gagal diperiksa", caseID, q.SetCaseAnalysis(ctx, store.SetCaseAnalysisParams{
		ShopID: shopID, ID: caseID, Status: "check_failed",
		Analysis: json.RawMessage("null"), CheckError: pgtext(msg),
	}))
	a.warnIf("tutup pekerjaan gagal", caseID, q.FailRun(ctx, store.FailRunParams{ShopID: shopID, CaseID: caseID, Error: pgtext(msg)}))
	r.publish(events.Event{Type: "failed", Data: map[string]any{"index": 1, "message": msg}})
	a.log().Warn("pemeriksaan gagal", "case", caseID, "pesan", msg)
}

// delayCase menjadwalkan ulang gangguan sementara tanpa menahan worker atau watchdog.
func (a *Analyzer) delayCase(ctx context.Context, r *runner, q *store.Queries, cause error, _ string) {
	now := a.now()
	state, next := retryState(now, cause)
	used, daily, hasRetryInfo := retryErrorInfo(cause)
	if !hasRetryInfo {
		daily = isDailyQuotaError(cause)
		used = retryCount(r)
	}
	if !daily {
		backoffStep := (used - 1) / 2
		if backoffStep < 0 {
			backoffStep = 0
		}
		delay := quotaDelay(backoffStep, a.backoffBase())
		if retry := retryAfter(cause); retry > delay {
			delay = retry
		}
		next = now.Add(delay)
	}
	delayedStep := "matching"
	if r.recheck {
		delayedStep = "recheck"
	}
	message := "Menunggu kuota pemeriksa"
	if !daily {
		message = busyRetryMessage(next)
	}
	step := TraceStep{Round: 1, Stage: 2, Step: r.nextStep(2), Kind: "wait", Status: "queued",
		Label: "Pemeriksaan tertunda, dicoba lagi otomatis", Result: sp(message)}
	_ = r.step(step)
	retries := used
	if err := q.DelayRunAtAttempt(ctx, store.DelayRunAtAttemptParams{
		ShopID: r.shopID, CaseID: r.caseID, Attempt: int32(retries), NextAt: timePtr(next), Error: pgtext(message),
	}); err != nil {
		a.log().Error("jadwal ulang gagal", "case", r.caseID, "err", err)
	}
	a.warnIf("simpan pesan tunda pemeriksaan", r.caseID, q.SetCaseCheckError(ctx, store.SetCaseCheckErrorParams{ShopID: r.shopID, ID: r.caseID, CheckError: pgtext(message)}))
	a.warnIf("simpan status tunda pemeriksaan", r.caseID, q.SetRunCheckState(ctx, store.SetRunCheckStateParams{ShopID: r.shopID, CaseID: r.caseID,
		CheckState: state, CheckStep: delayedStep, NextAt: timePtr(next), Error: pgtext(message)}))
	a.log().Warn("pemeriksaan tertunda", "case", r.caseID, "pesan", message, "jadwal_ulang", next)
}

func (a *Analyzer) setRunState(ctx context.Context, q *store.Queries, shopID, caseID, state, step string, next *time.Time, errText string) {
	a.warnIf("simpan status pemeriksaan", caseID, q.SetRunCheckState(ctx, store.SetRunCheckStateParams{ShopID: shopID, CaseID: caseID,
		CheckState: state, CheckStep: step, NextAt: next, Error: pgtext(errText)}))
}

// composeAnalysis membangun kolom cases.analysis persis bentuk CaseDetail di docs/API.md.
// Media bukti memakai URL per kasus (bukan nama berkas), jadi dibangun di sini, bukan di cache.
func (a *Analyzer) composeAnalysis(c store.Case, d *caseData, obs rules.Observation, dec rules.Decision, verdictText string, ruleFacts rules.Case) json.RawMessage {
	presented := presentedFindings(c, obs)
	findings := make([]map[string]any, 0, len(presented))
	for _, f := range presented {
		at := timestampFromText(f.Source)
		row := map[string]any{"side": f.Side, "text": displayFindingText(f.Text), "source": displayFindingSource(f.Source), "clarity": f.Clarity}
		if at != "" {
			row["at"] = at
			row["video"] = videoSourceFromText(f.Source)
		}
		findings = append(findings, row)
	}
	options := make([]map[string]any, 0, len(dec.Options))
	for _, o := range dec.Options {
		m := map[string]any{"key": o.Key, "title": o.Title, "loss": o.Loss, "evidence": o.Evidence, "note": o.Note, "recommended": o.Recommended}
		if o.DefaultAmount > 0 {
			m["default_amount"] = o.DefaultAmount
		}
		options = append(options, m)
	}
	facts := make([]map[string]any, 0, len(dec.Facts))
	for _, f := range dec.Facts {
		facts = append(facts, map[string]any{"value": f.Value, "label": f.Label})
	}

	evidence := map[string]any{"seller": packingEvidence(c, d), "frames": frameEvidence(c, d, presented), "note": dec.EvidenceNote}
	evidence["buyer"] = buyerEvidence(c, d, presented)

	verdict := map[string]any{
		"option": dec.Option, "title": dec.Title, "text": verdictText, "confidence": dec.Confidence, "facts": facts,
	}
	out := map[string]any{
		"comparison":        dec.Comparison,
		"evidence":          evidence,
		"verdict":           verdict,
		"options":           options,
		"findings":          findings,
		"model_observation": obs,
		"rule_context": map[string]any{
			"reason_code": ruleFacts.ReasonCode, "item_price": ruleFacts.ItemPrice, "qty": ruleFacts.Qty,
			"video_available": ruleFacts.VideoAvailable, "buyer_video_available": ruleFacts.BuyerVideoAvailable,
		},
	}
	if ask := buyerQuestion(c, obs); ask != nil {
		out["ask"] = ask
	}
	b, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}

// buyerQuestion applies the structured claim gate; confidence alone never offers G4.
func buyerQuestion(c store.Case, obs rules.Observation) map[string]any {
	if obs.ClaimStatus != "unverifiable_from_video" || strings.TrimSpace(obs.MissingEvidence) == "" ||
		strings.TrimSpace(obs.SuggestedQuestion) == "" || (c.BuyerReplyStatus != "" && c.BuyerReplyStatus != "none") ||
		(len(c.BuyerThread) > 0 && string(c.BuyerThread) != "[]") {
		return nil
	}
	claim := truncateFindingText(sanitizeText(strings.TrimSpace(strings.TrimPrefix(c.Title, "Pembeli bilang "))))
	if claim == "" {
		claim = "klaim pembeli"
	}
	missing := truncateFindingText(sanitizeText(strings.TrimSpace(obs.MissingEvidence)))
	question := []rune(sanitizeText(strings.TrimSpace(obs.SuggestedQuestion)))
	if len(question) > 500 {
		question = question[:500]
	}
	if missing == "" || len(question) == 0 {
		return nil
	}
	reason := fmt.Sprintf("Video tidak cukup memastikan klaim '%s'. Yang kurang: %s.", claim, missing)
	return map[string]any{"reason": sanitizeText(reason), "draft_question": string(question), "max_chars": 500}
}

// buyerEvidence memilih foto pembeli pertama, atau video unboxing bila tak ada foto. Video packing
// sengaja tidak ikut: pemilik bukti ditentukan server, bukan jawaban model.
func buyerEvidence(c store.Case, d *caseData, _ []rules.Finding) map[string]any {
	first, typ := "", ""
	for _, f := range d.buyerEvidence {
		if f.Type == "image" {
			first, typ = f.Name, f.Type
			break
		}
		if first == "" && f.Type == "video" {
			first, typ = f.Name, f.Type
		}
	}
	if first == "" {
		return nil
	}
	referenced := d.observedEvidence != nil && d.observedEvidence[first]
	caption := ""
	if rest, ok := strings.CutPrefix(c.Title, "Pembeli bilang "); ok {
		caption = "Kata pembeli: " + rest
	}
	kind, label := "buyer", "Foto dari pembeli"
	if typ == "video" {
		kind, label = "buyer", "Video unboxing pembeli"
	}
	sub := "Belum dicocokkan"
	if referenced {
		sub = "Dipakai sebagai bukti"
	}
	return map[string]any{
		"label": label, "meta": fmt.Sprintf("bukti 1 dari %d", len(d.buyerEvidence)),
		"media": fmt.Sprintf("/api/cases/%s/media/%s", c.ID, first), "caption": caption,
		"sub": sub, "referenced": referenced, "kind": kind,
	}
}

func packingEvidence(c store.Case, d *caseData) map[string]any {
	if d.packingVideo == "" {
		return nil
	}
	referenced := d.packingObserved()
	sub := "Belum dicocokkan"
	if d.packingObservationFailed {
		sub = "Tidak berhasil diperiksa"
	} else if referenced {
		sub = "Dipakai sebagai bukti"
	}
	return map[string]any{
		"label": "Video packing kamu", "meta": "video packing", "kind": "seller",
		"media":   fmt.Sprintf("/api/cases/%s/media/%s", c.ID, d.packingVideo),
		"caption": "Kondisi paket sebelum dikirim", "sub": sub, "referenced": referenced,
	}
}

func frameEvidence(c store.Case, d *caseData, findings []rules.Finding) []any {
	out := make([]any, 0, len(d.frames))
	for _, frame := range d.frames {
		at := timestampFromText(frame.At)
		if at == "" {
			at = frame.At
		}
		referenced := false
		for _, f := range findings {
			referenced = timestampFromText(f.Source) == at && videoSourceFromText(f.Source) == frame.Source
			if referenced {
				break
			}
		}
		out = append(out, map[string]any{"media": fmt.Sprintf("/api/cases/%s/frames/%s", c.ID, frame.Name), "t": at, "source": frame.Source, "referenced": referenced})
	}
	return out
}

func presentedFindings(c store.Case, obs rules.Observation) []rules.Finding {
	out := make([]rules.Finding, 0, len(obs.Findings)+3)
	appendFinding := func(f rules.Finding) { out = append(out, f) }
	for _, finding := range obs.Findings {
		appendFinding(finding)
	}
	if obs.Video == nil || obs.Video.Packing != nil || obs.Video.Unboxing != nil {
		return out
	}
	normalizeAt := func(raw string) string {
		if at := timestampFromText(raw); at != "" {
			return at
		}
		return raw
	}
	for _, item := range obs.Video.Barang {
		// The damage answer describes damage only; for a missing or different item it reads as a false claim.
		if item.Terlihat != "ya" || item.Detik == "" || c.ReasonCode != "ITEM_DAMAGED" {
			continue
		}
		at := normalizeAt(item.Detik)
		appendFinding(rules.Finding{Side: "neutral", Clarity: "medium", Source: "Video unboxing pembeli, detik " + at,
			Text: fmt.Sprintf("%s terlihat dalam kondisi %s.", item.Nama, item.Kondisi)})
	}
	if obs.Video.SegelAwal.MulaiTertutup != "ya" && obs.Video.SegelAwal.Detik != nil && *obs.Video.SegelAwal.Detik != "" {
		at := normalizeAt(*obs.Video.SegelAwal.Detik)
		appendFinding(rules.Finding{Side: "neutral", Clarity: "medium", Source: "Video unboxing pembeli, detik " + at,
			Text: "Periksa kondisi paket di detik " + at + "."})
	}
	if text, at := obs.Video.NomorLabel.Teks, obs.Video.NomorLabel.Detik; text != nil && at != nil && *text != "" && *at != "" {
		atText := normalizeAt(*at)
		label, order := normalizeLabel(*text), normalizeLabel(c.OrderSn)
		if len(label) < len(order) {
			appendFinding(rules.Finding{Side: "neutral", Clarity: "medium", Source: "Video unboxing pembeli, detik " + atText,
				Text: "Nomor label hanya terlihat sebagian; periksa frame ini."})
		} else if label != order {
			appendFinding(rules.Finding{Side: "neutral", Clarity: "medium", Source: "Video unboxing pembeli, detik " + atText,
				Text: "Nomor label yang terlihat berbeda dari nomor pesanan; periksa frame ini."})
		}
	}
	return out
}

func displayFindingText(text string) string {
	text = findingTimestampRE.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, "  ", " ")
	text = strings.ReplaceAll(text, " di .", ".")
	text = strings.ReplaceAll(text, " pada .", ".")
	return strings.TrimSpace(text)
}

func displayFindingSource(source string) string {
	source = timestampRE.ReplaceAllString(source, "")
	source = strings.Trim(source, " \t,;:-")
	source = strings.ReplaceAll(source, "video packing seller", "video packing kamu")
	source = strings.ReplaceAll(source, "Video packing seller", "Video packing kamu")
	source = strings.ReplaceAll(source, "VIDEO PACKING SELLER", "VIDEO PACKING KAMU")
	return source
}

func normalizeLabel(s string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
}

// suggestionFromDecision menyusun suggestion CaseSummary dari keputusan dan kalimat pertama penjelasan.
func suggestionFromDecision(dec rules.Decision, verdictText string) json.RawMessage {
	if dec.Confidence == "low" {
		return json.RawMessage("null")
	}
	reason := verdictText
	if i := strings.IndexAny(reason, ".!?"); i > 0 {
		reason = reason[:i]
	}
	b, _ := json.Marshal(map[string]string{"option": dec.Option, "label": dec.Title, "reason": reason})
	return b
}

// commitCaseResult menyimpan hasil pemeriksaan dan menandai run selesai dalam satu transaksi.
// Cache kanonis ditulis dulu di luar transaksi (idempoten; aman diulang jika transaksi gagal).
func (a *Analyzer) commitCaseResult(ctx context.Context, c store.Case, analysis json.RawMessage, dec rules.Decision, verdictText, hash string, cacheable bool, shopID, caseID string) error {
	suggestion := suggestionFromDecision(dec, verdictText)
	// Cache kanonis untuk toko lain dengan kasus identik (di luar transaksi, ON CONFLICT DO NOTHING).
	if hash != "" && cacheable {
		q := store.New(a.Pool)
		if canonical, err := canonicalAnalysis(analysis, c.ID); err == nil {
			a.warnIf("simpan cache analisis", caseID, q.PutAnalysisCache(ctx, store.PutAnalysisCacheParams{
				ContentHash: hash, Analysis: canonical, Model: a.ModelName,
				RulesVersion: rules.Version, PromptVersion: PromptVersion,
			}))
		}
	}
	// Status kasus dan status run berubah dalam satu transaksi: invariant "checking ↔ ada run aktif".
	tx, err := a.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	txq := store.New(tx)
	if err := txq.SetCaseAnalysis(ctx, store.SetCaseAnalysisParams{
		ShopID: c.ShopID, ID: c.ID, Status: "needs_decision", Suggestion: suggestion, Analysis: analysis,
	}); err != nil {
		return err
	}
	if err := txq.FinishRun(ctx, store.FinishRunParams{
		ShopID: shopID, CaseID: caseID, Status: "done",
		InputHash: pgtext(hash), Model: pgtext(a.ModelName),
	}); err != nil {
		return err
	}
	if err := a.writeLegacySteps(ctx, txq, c); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// canonicalAnalysis mengganti URL media (/api/cases/ID/media/nama) dengan nama berkas supaya bisa dipakai
// kasus lain yang isinya identik; saat dimuat, nama itu dikembalikan jadi URL per kasus.
func canonicalAnalysis(analysis json.RawMessage, caseID string) (json.RawMessage, error) {
	var out map[string]any
	if err := json.Unmarshal(analysis, &out); err != nil {
		return nil, err
	}
	prefix := fmt.Sprintf("/api/cases/%s/media/", caseID)
	if ev, ok := out["evidence"].(map[string]any); ok {
		for _, side := range []string{"buyer", "seller"} {
			if b, ok := ev[side].(map[string]any); ok {
				if m, ok := b["media"].(string); ok && strings.HasPrefix(m, prefix) {
					b["media"] = strings.TrimPrefix(m, prefix)
				}
			}
		}
		if frames, ok := ev["frames"].([]any); ok {
			for _, raw := range frames {
				if f, ok := raw.(map[string]any); ok {
					if m, ok := f["media"].(string); ok {
						f["media"] = path.Base(m)
					}
				}
			}
		}
	}
	return json.Marshal(out)
}

// citedFindings rebuilds the video moments cited by a stored analysis.
func citedFindings(analysis json.RawMessage) []rules.Finding {
	var parsed struct {
		Findings []struct {
			At    string `json:"at"`
			Video string `json:"video"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(analysis, &parsed); err != nil {
		return nil
	}
	var out []rules.Finding
	for _, f := range parsed.Findings {
		label := map[string]string{"seller": "Video packing", "buyer": "Video unboxing pembeli"}[f.Video]
		if label != "" && f.At != "" {
			out = append(out, rules.Finding{Source: label + ", detik " + f.At})
		}
	}
	return out
}

// materializeAnalysis mengembalikan URL media per kasus dari bentuk kanonis cache.
func materializeAnalysis(analysis json.RawMessage, caseID string, frames []videoFrame) (json.RawMessage, error) {
	var out map[string]any
	if err := json.Unmarshal(analysis, &out); err != nil {
		return nil, err
	}
	if ev, ok := out["evidence"].(map[string]any); ok {
		for _, side := range []string{"buyer", "seller"} {
			if b, ok := ev[side].(map[string]any); ok {
				if m, ok := b["media"].(string); ok && m != "" {
					b["media"] = fmt.Sprintf("/api/cases/%s/media/%s", caseID, m)
				}
			}
		}
		if len(frames) > 0 {
			ev["frames"] = frameEvidence(store.Case{ID: caseID}, &caseData{frames: frames}, citedFindings(analysis))
		}
	}
	return json.Marshal(out)
}

// applyCache mempersiapkan data dari hasil tersimpan dan menulis langkah trace; tanpa menulis ke
// tabel cases atau agent_runs (dilakukan oleh pemanggil via commitCaseResult agar satu transaksi).
func (a *Analyzer) applyCache(ctx context.Context, r *runner, cached json.RawMessage, c store.Case, d *caseData) (analysis json.RawMessage, dec rules.Decision, verdictText string, err error) {
	a.addCitedFrames(ctx, d, c.ID, citedFindings(cached))
	analysis, err = materializeAnalysis(cached, c.ID, d.frames)
	if err != nil {
		return
	}
	var parsed map[string]any
	if err = json.Unmarshal(analysis, &parsed); err != nil {
		return
	}
	dec = decisionFromAnalysis(parsed)
	if dec.Option == "" {
		err = errors.New("cache tidak memuat saran")
		return
	}
	if v, ok := parsed["verdict"].(map[string]any); ok {
		verdictText, _ = v["text"].(string)
	}
	now := a.now()
	step := TraceStep{Round: 1, Stage: 2, Step: r.nextStep(2), Kind: "analyze", Status: "done",
		Label: "Pakai hasil pemeriksaan tersimpan", Tool: sp("analysis.cache"),
		Result: sp("Isi kasusnya sama persis dengan yang sudah diperiksa, jadi hasil tersimpan dipakai tanpa membaca ulang.")}
	step.StartedAt, step.FinishedAt = &now, &now
	_ = r.step(step)
	// Tahap 3 tetap tampil di linimasa: pilihan dihitung dari hasil tersimpan, tanpa panggilan model.
	calc := TraceStep{Round: 1, Stage: 3, Step: r.nextStep(3), Kind: "analyze", Status: "done",
		Label: "Hitung pilihan dari hasil tersimpan", Tool: sp("options.calculate"),
		Result: sp("Saran, rugi tiap pilihan, dan ringkasannya diambil dari hasil tersimpan.")}
	calc.StartedAt, calc.FinishedAt = &now, &now
	_ = r.step(calc)
	return
}

// decisionFromAnalysis membaca saran dari blok verdict analysis (cache), untuk menyusun suggestion.
func decisionFromAnalysis(analysis map[string]any) rules.Decision {
	v, _ := analysis["verdict"].(map[string]any)
	title, _ := v["title"].(string)
	conf, _ := v["confidence"].(string)
	dec := rules.Decision{Title: title, Confidence: conf}
	dec.Option, _ = v["option"].(string)
	if list, ok := analysis["options"].([]any); ok {
		for _, raw := range list {
			o, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			key, _ := o["key"].(string)
			rec, _ := o["recommended"].(bool)
			if rec && dec.Option == "" {
				dec.Option = key
			}
		}
	}
	return dec
}

// writeLegacySteps menyalin langkah analisis (tahap 1-3) ke case_steps warisan CaseDetail.steps.
func (a *Analyzer) writeLegacySteps(ctx context.Context, q *store.Queries, c store.Case) error {
	if err := q.DeleteCaseSteps(ctx, store.DeleteCaseStepsParams{ShopID: c.ShopID, CaseID: c.ID}); err != nil {
		return err
	}
	rows, err := q.ListTrace(ctx, store.ListTraceParams{ShopID: c.ShopID, CaseID: c.ID})
	if err != nil {
		return err
	}
	idx := int32(0)
	for _, s := range rows {
		// case_steps warisan hanya mengenal queued/running/done/failed; skipped (panggilan ulang) tidak disalin.
		if s.Status == "skipped" {
			continue
		}
		if s.Round != 1 || s.Stage > 3 || (s.Kind != "read" && s.Kind != "analyze") || s.Status == "failed" {
			if s.Status == "failed" {
				if err := q.InsertCaseStep(ctx, store.InsertCaseStepParams{ShopID: c.ShopID, CaseID: c.ID, Idx: idx, Label: s.Label, Tool: s.Tool.String, Status: "failed"}); err != nil {
					return err
				}
				idx++
			}
			continue
		}
		// Percobaan terakhir tiap langkah.
		if err := q.InsertCaseStep(ctx, store.InsertCaseStepParams{ShopID: c.ShopID, CaseID: c.ID, Idx: idx, Label: s.Label, Tool: s.Tool.String, Status: s.Status}); err != nil {
			return err
		}
		idx++
	}
	return nil
}
