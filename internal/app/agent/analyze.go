package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"returjaga/internal/app/events"
	"returjaga/internal/app/rules"
	"returjaga/internal/app/store"
)

// marketplaceShop membawa shop_id marketplace untuk membuat klien returns/orders per toko.
type marketplaceShop struct {
	marketplaceShopID string
}

// RunCase menjalankan pemeriksaan satu kasus yang sudah diklaim pekerja (status agent_runs = running).
// Idempoten: kasus yang sudah bukan checking langsung selesai tanpa kerja. Semua langkah tersimpan di
// case_trace, hasil di cases.analysis; hub mengumumkan tiap langkah untuk SSE.
func (a *Analyzer) RunCase(ctx context.Context, shopID, caseID string) {
	q := store.New(a.Pool)
	run, err := q.GetRun(ctx, store.GetRunParams{ShopID: shopID, CaseID: caseID})
	if err != nil {
		a.log().Warn("baca antrean kasus", "case", caseID, "err", err)
		return
	}
	if run.Status != "running" {
		return
	}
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
	if c.Status != "checking" {
		// Sudah dianalisis (mis. lewat pemicu lain): tidak ada yang dikerjakan.
		_ = q.FinishRun(ctx, store.FinishRunParams{ShopID: shopID, CaseID: caseID, Status: "done"})
		return
	}

	r := a.newRunner(ctx, shopID, caseID, int(run.Attempt)+1)
	mp := marketplaceShop{marketplaceShopID: shop.MarketplaceShopID.String}

	d, err := a.fetchData(r, mp)
	if err != nil {
		a.log().Warn("ambil data kasus gagal", "case", caseID, "err", err)
		a.failCase(ctx, q, shopID, caseID, "Data kasus tidak bisa diambil dari marketplace. Coba lagi nanti.")
		return
	}

	hash := contentHash(d, a.ModelName)

	// Cache berdasarkan isi kasus (bukan toko): kasus identik memakai hasil yang sama tanpa panggilan model.
	if cached, err := q.GetAnalysisCache(ctx, hash); err == nil {
		a.log().Info("cache dipakai", "case", caseID, "model", a.ModelName)
		if err := a.applyCache(ctx, r, q, cached.Analysis, c); err != nil {
			a.failCase(ctx, q, shopID, caseID, "Hasil tersimpan tidak bisa dipakai.")
			return
		}
		_ = q.FinishRun(ctx, store.FinishRunParams{ShopID: shopID, CaseID: caseID, Status: "done", InputHash: pgtext(hash), Model: pgtext(a.ModelName)})
		r.publish(events.Event{Type: "done", Data: map[string]string{"status": "needs_decision"}})
		return
	}

	// Model mengamati; aturan memutuskan; model menjelaskan. Urutan tahap tidak di-hardcode di luar ini.
	obs, err := a.observe(r, d, mp)
	if err != nil {
		if errors.Is(err, ErrQuotaExhausted) {
			a.delayCase(ctx, r, q, "Kuota model penuh. Dicoba lagi otomatis.")
			return
		}
		a.log().Warn("pemeriksaan model gagal", "case", caseID, "err", err)
		a.failCase(ctx, q, shopID, caseID, "Bukti tidak bisa diperiksa. Coba periksa ulang nanti.")
		return
	}

	facts := rules.Case{ReasonCode: c.ReasonCode, ItemPrice: c.ItemPrice, Qty: qtyOf(d)}
	dec := rules.Evaluate(obs, facts)
	if dec.Failed {
		a.failCase(ctx, q, shopID, caseID, "Bukti tidak bisa dibaca dengan cukup yakin. Coba periksa ulang nanti.")
		return
	}

	verdictText := a.explain(r, d, obs, dec)

	analysis := a.composeAnalysis(c, d, obs, dec, verdictText)
	if err := a.writeResult(ctx, q, c, analysis, dec, verdictText, hash); err != nil {
		a.failCase(ctx, q, shopID, caseID, "Hasil pemeriksaan tidak bisa disimpan.")
		return
	}
	_ = q.FinishRun(ctx, store.FinishRunParams{ShopID: shopID, CaseID: caseID, Status: "done", InputHash: pgtext(hash), Model: pgtext(a.ModelName)})
	r.publish(events.Event{Type: "done", Data: map[string]string{"status": "needs_decision"}})
	a.log().Info("pemeriksaan selesai", "case", caseID, "saran", dec.Option, "confidence", dec.Confidence)
}

func qtyOf(d *caseData) int {
	if len(d.detail.Item) == 0 || d.detail.Item[0].Amount < 1 {
		return 1
	}
	return d.detail.Item[0].Amount
}

// failCase menandai pemeriksaan gagal: langkah failed, kasus check_failed, SSE failed.
func (a *Analyzer) failCase(ctx context.Context, q *store.Queries, shopID, caseID, msg string) {
	r := a.newRunner(ctx, shopID, caseID, 1)
	stage := 1
	_ = stage
	step := TraceStep{Round: 1, Stage: 1, Step: 1, Kind: "analyze", Status: "failed",
		Label: "Pemeriksaan berhenti", Result: sp(msg)}
	now := a.now()
	step.StartedAt = &now
	step.FinishedAt = &now
	_ = r.step(step)
	_ = q.SetCaseAnalysis(ctx, store.SetCaseAnalysisParams{
		ShopID: shopID, ID: caseID, Status: "check_failed",
		Analysis: json.RawMessage("null"), CheckError: pgtext(msg),
	})
	_ = q.FailRun(ctx, store.FailRunParams{ShopID: shopID, CaseID: caseID, Error: pgtext(msg)})
	r.publish(events.Event{Type: "failed", Data: map[string]any{"index": 1, "message": msg}})
	a.log().Warn("pemeriksaan gagal", "case", caseID, "pesan", msg)
}

// delayCase menunda pemeriksaan setelah kuota habis: kasus TETAP checking (bukan merah), langkah netral,
// lalu dijadwalkan ulang oleh pekerja.
func (a *Analyzer) delayCase(ctx context.Context, r *runner, q *store.Queries, msg string) {
	step := TraceStep{Round: 1, Stage: 2, Step: r.nextStep(2), Kind: "wait", Status: "queued",
		Label: "Pemeriksaan tertunda, dicoba lagi otomatis", Result: sp(msg)}
	_ = r.step(step)
	delay := quotaDelay(0, a.backoffBase())
	if err := q.DelayRun(ctx, store.DelayRunParams{ShopID: r.shopID, CaseID: r.caseID, NextAt: timePtr(a.now().Add(delay)), Error: pgtext(msg)}); err != nil {
		a.log().Error("jadwal ulang gagal", "case", r.caseID, "err", err)
	}
	a.log().Warn("pemeriksaan tertunda", "case", r.caseID, "pesan", msg, "jadwal_ulang", delay)
}

// composeAnalysis membangun kolom cases.analysis persis bentuk CaseDetail di docs/API.md.
// Media bukti memakai URL per kasus (bukan nama berkas), jadi dibangun di sini, bukan di cache.
func (a *Analyzer) composeAnalysis(c store.Case, d *caseData, obs rules.Observation, dec rules.Decision, verdictText string) json.RawMessage {
	findings := make([]map[string]any, 0, len(obs.Findings))
	for _, f := range obs.Findings {
		findings = append(findings, map[string]any{"side": f.Side, "text": f.Text, "source": f.Source, "clarity": f.Clarity})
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

	evidence := map[string]any{"seller": nil, "frames": []any{}, "note": dec.EvidenceNote}
	if buyer := buyerEvidence(c, d, obs); buyer != nil {
		evidence["buyer"] = buyer
	} else {
		evidence["buyer"] = nil
	}

	verdict := map[string]any{
		"title": dec.Title, "text": verdictText, "confidence": dec.Confidence, "facts": facts,
	}
	out := map[string]any{
		"comparison": dec.Comparison,
		"evidence":   evidence,
		"verdict":    verdict,
		"options":    options,
		"findings":   findings,
	}
	b, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}

// buyerEvidence membangun blok evidence.buyer dari foto pertama pembeli; referenced bila ada temuan
// yang menyebut berkasnya.
func buyerEvidence(c store.Case, d *caseData, obs rules.Observation) map[string]any {
	first := ""
	for _, f := range d.detail.Evidence {
		if f.Type == "image" {
			first = f.Name
			break
		}
	}
	if first == "" {
		return nil
	}
	referenced := false
	for _, f := range obs.Findings {
		if strings.Contains(f.Source, first) {
			referenced = true
			break
		}
	}
	caption := ""
	if rest, ok := strings.CutPrefix(c.Title, "Pembeli bilang "); ok {
		caption = "Kata pembeli: " + rest
	}
	sub := "Belum dicocokkan"
	if referenced {
		sub = "Dipakai sebagai bukti"
	}
	return map[string]any{
		"label":      "Foto dari pembeli",
		"meta":       fmt.Sprintf("foto 1 dari %d", len(d.detail.Evidence)),
		"media":      fmt.Sprintf("/api/cases/%s/media/%s", c.ID, first),
		"caption":    caption,
		"sub":        sub,
		"referenced": referenced,
	}
}

// suggestionFromDecision menyusun suggestion CaseSummary dari keputusan dan kalimat pertama penjelasan.
func suggestionFromDecision(dec rules.Decision, verdictText string) json.RawMessage {
	reason := verdictText
	if i := strings.IndexAny(reason, ".!?"); i > 0 {
		reason = reason[:i]
	}
	b, _ := json.Marshal(map[string]string{"option": dec.Option, "label": dec.Title, "reason": reason})
	return b
}

// writeResult menyimpan hasil pemeriksaan: analysis, suggestion, status needs_decision, dan langkah
// case_steps warisan (tahap 1-3) supaya CaseDetail.steps tetap sesuai kontrak.
func (a *Analyzer) writeResult(ctx context.Context, q *store.Queries, c store.Case, analysis json.RawMessage, dec rules.Decision, verdictText, hash string) error {
	suggestion := suggestionFromDecision(dec, verdictText)
	if err := q.SetCaseAnalysis(ctx, store.SetCaseAnalysisParams{
		ShopID: c.ShopID, ID: c.ID, Status: "needs_decision", Suggestion: suggestion, Analysis: analysis,
	}); err != nil {
		return err
	}
	// Cache kanonis untuk toko lain dengan kasus identik: media diganti nama berkas, bukan URL.
	canonical, err := canonicalAnalysis(analysis, c.ID)
	if err == nil {
		_ = q.PutAnalysisCache(ctx, store.PutAnalysisCacheParams{
			ContentHash: hash, Analysis: canonical, Model: a.ModelName, RulesVersion: rules.Version, PromptVersion: PromptVersion,
		})
	}
	return a.writeLegacySteps(ctx, q, c)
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
		if b, ok := ev["buyer"].(map[string]any); ok {
			if m, ok := b["media"].(string); ok && strings.HasPrefix(m, prefix) {
				b["media"] = strings.TrimPrefix(m, prefix)
			}
		}
	}
	return json.Marshal(out)
}

// materializeAnalysis mengembalikan URL media per kasus dari bentuk kanonis cache.
func materializeAnalysis(analysis json.RawMessage, caseID string) (json.RawMessage, error) {
	var out map[string]any
	if err := json.Unmarshal(analysis, &out); err != nil {
		return nil, err
	}
	if ev, ok := out["evidence"].(map[string]any); ok {
		if b, ok := ev["buyer"].(map[string]any); ok {
			if m, ok := b["media"].(string); ok && m != "" {
				b["media"] = fmt.Sprintf("/api/cases/%s/media/%s", caseID, m)
			}
		}
	}
	return json.Marshal(out)
}

// applyCache menulis hasil tersimpan (cache) ke kasus tanpa panggilan model, dengan langkah trace jujur.
func (a *Analyzer) applyCache(ctx context.Context, r *runner, q *store.Queries, cached json.RawMessage, c store.Case) error {
	analysis, err := materializeAnalysis(cached, c.ID)
	if err != nil {
		return err
	}
	var parsed map[string]any
	if err := json.Unmarshal(analysis, &parsed); err != nil {
		return err
	}
	dec := decisionFromAnalysis(parsed)
	if dec.Option == "" {
		return errors.New("cache tidak memuat saran")
	}
	verdictText := ""
	if v, ok := parsed["verdict"].(map[string]any); ok {
		verdictText, _ = v["text"].(string)
	}
	step := TraceStep{Round: 1, Stage: 2, Step: r.nextStep(2), Kind: "analyze", Status: "done",
		Label: "Pakai hasil pemeriksaan tersimpan", Tool: sp("analysis.cache"),
		Result: sp("Isi kasusnya sama persis dengan yang sudah diperiksa, jadi hasil tersimpan dipakai tanpa membaca ulang.")}
	now := a.now()
	step.StartedAt, step.FinishedAt = &now, &now
	if err := r.step(step); err != nil {
		return err
	}
	// Tahap 3 tetap tampil di linimasa: pilihan dihitung dari hasil tersimpan, tanpa panggilan model.
	calc := TraceStep{Round: 1, Stage: 3, Step: r.nextStep(3), Kind: "analyze", Status: "done",
		Label: "Hitung pilihan dari hasil tersimpan", Tool: sp("options.calculate"),
		Result: sp("Saran, rugi tiap pilihan, dan ringkasannya diambil dari hasil tersimpan.")}
	calc.StartedAt, calc.FinishedAt = &now, &now
	if err := r.step(calc); err != nil {
		return err
	}
	return a.writeResult(ctx, q, c, analysis, dec, verdictText, "")
}

// decisionFromAnalysis membaca saran dari blok verdict analysis (cache), untuk menyusun suggestion.
func decisionFromAnalysis(analysis map[string]any) rules.Decision {
	v, _ := analysis["verdict"].(map[string]any)
	title, _ := v["title"].(string)
	conf, _ := v["confidence"].(string)
	var opts []rules.Option
	dec := rules.Decision{Title: title, Confidence: conf}
	if list, ok := analysis["options"].([]any); ok {
		for _, raw := range list {
			o, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			key, _ := o["key"].(string)
			rec, _ := o["recommended"].(bool)
			if rec {
				dec.Option = key
			}
			opts = append(opts, rules.Option{Key: key, Recommended: rec})
		}
	}
	_ = opts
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
