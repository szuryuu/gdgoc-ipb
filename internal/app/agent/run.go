package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/genai"

	"saksiretur/internal/app/events"
	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/rules"
	"saksiretur/internal/app/store"
	"saksiretur/internal/app/tools"
)

// Analyzer menjalankan pemeriksaan satu kasus: ambil data -> periksa bukti -> hitung pilihan -> keputusanmu.
// State dan tiap langkah disimpan di Postgres (agent_runs + case_trace), jadi restart aman: kasus yang
// masih checking dijadwalkan ulang dan cache isi kasus mencegah panggilan model berulang.
type Analyzer struct {
	Pool           *pgxpool.Pool
	Model          ModelClient
	ModelName      string
	VideoModel     string // GEMINI_VIDEO_MODEL; video inference is intentionally separate from text/image model.
	VideoThinking  string // GEMINI_VIDEO_THINKING; default LOW for observe_video.
	VideoVotes     int    // GEMINI_VIDEO_VOTES; answers per checklist question, majority wins. Below 2 = one answer.
	Video          VideoClient
	MediaDir       string // local demo evidence and generated frames
	FrameExtractor FrameExtractor
	ReturnsFor     func(marketplaceShopID string) returns.Client
	OrdersFor      func(marketplaceShopID string) orders.Client
	Hub            *events.Hub
	Log            *slog.Logger
	Concurrency    int             // GEMINI_MAX_CONCURRENCY; default 1
	AnalyzeOnly    map[string]bool // ANALYZE_ONLY: kosong = semua kasus
	// DemoChecksPerMonth: kuota pemeriksaan per bulan untuk toko demo (DEMO_CHECKS_PER_MONTH); 0 = ikut paket.
	DemoChecksPerMonth int
	Now                func() time.Time
	// Hanya untuk test: mengecilkan timeout dan backoff; produksi memakai bawaan.
	CallTimeout time.Duration
	BackoffBase time.Duration
	Sleep       func(time.Duration)
}

func (a *Analyzer) log() *slog.Logger {
	if a.Log == nil {
		return slog.Default()
	}
	return a.Log
}

// warnIf mencatat galat dari penulisan best-effort (alur tidak berubah). Pembatalan konteks
// saat shutdown tidak dicatat.
func (a *Analyzer) warnIf(what, caseID string, err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		a.log().Warn(what, "case", caseID, "err", err)
	}
}

func (a *Analyzer) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *Analyzer) sleep(d time.Duration) {
	if a.Sleep != nil {
		a.Sleep(d)
		return
	}
	time.Sleep(d)
}

// TraceStep adalah satu catatan trace (docs/API.md "trace kasus"). Bentuk JSON-nya dipakai SSE dan GET /trace.
type TraceStep struct {
	Round   int    `json:"round"`
	Stage   int    `json:"stage"`
	Step    int    `json:"step"`
	Attempt int    `json:"attempt"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`

	StartedAt  *time.Time `json:"-"`
	FinishedAt *time.Time `json:"-"`

	Label  string  `json:"label"`
	Tool   *string `json:"tool"`
	Params *string `json:"params_ringkas"`
	Result *string `json:"result_ringkas"`

	PayloadHash  *string `json:"payload_hash"`
	Gate         *string `json:"gate,omitempty"`
	Confidence   *string `json:"confidence,omitempty"`
	StatusText   *string `json:"status_text,omitempty"`
	Catatan      *string `json:"catatan,omitempty"`
	InputTokens  *int32  `json:"input_tokens,omitempty"`
	OutputTokens *int32  `json:"output_tokens,omitempty"`
}

// MarshalJSON: waktu sebagai ISO 8601 UTC, sesuai kontrak docs/API.md.
func (s TraceStep) MarshalJSON() ([]byte, error) {
	out := map[string]any{
		"round": s.Round, "stage": s.Stage, "step": s.Step, "attempt": s.Attempt, "kind": s.Kind, "status": s.Status,
		"started_at": iso(s.StartedAt), "finished_at": iso(s.FinishedAt), "label": s.Label, "tool": nullable(s.Tool),
		"params_ringkas": nullable(s.Params), "result_ringkas": nullable(s.Result), "payload_hash": nullable(s.PayloadHash),
	}
	if s.Gate != nil {
		out["gate"] = *s.Gate
	}
	if s.Confidence != nil {
		out["confidence"] = *s.Confidence
	}
	if s.StatusText != nil {
		out["status_text"] = *s.StatusText
	}
	if s.Catatan != nil {
		out["catatan"] = *s.Catatan
	}
	if s.InputTokens != nil {
		out["input_tokens"] = *s.InputTokens
	}
	if s.OutputTokens != nil {
		out["output_tokens"] = *s.OutputTokens
	}
	return json.Marshal(out)
}

// nullable: penunjuk ke string kosong menjadi null (kontrak: kolom opsional null, bukan "").
func nullable(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func iso(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func sp(s string) *string { return &s }

// runner menulis langkah trace ke Postgres lalu mengumumkannya lewat hub.
type runner struct {
	a       *Analyzer
	ctx     context.Context
	shopID  string
	caseID  string
	attempt int
	recheck bool        // asked by the seller; a stored result for identical evidence is still reused
	noCache bool        // the result is degraded (lost votes, neutral fallback): never store it for reuse
	steps   map[int]int // stage -> pencacah step lokal (ulang tiap run)
}

func (a *Analyzer) newRunner(ctx context.Context, shopID, caseID string, attempt int) *runner {
	return &runner{a: a, ctx: ctx, shopID: shopID, caseID: caseID, attempt: attempt, steps: map[int]int{}}
}

// step menulis (upsert) satu langkah trace dan menerbitkan event "trace".
func (r *runner) step(s TraceStep) error {
	q := store.New(r.a.Pool)
	params := &store.UpsertTraceParams{
		ShopID: r.shopID, CaseID: r.caseID, Round: int32(s.Round), Stage: int32(s.Stage), Step: int32(s.Step),
		Attempt: int32(s.Attempt), Kind: s.Kind, Status: s.Status, StartedAt: s.StartedAt, FinishedAt: s.FinishedAt,
		Label: s.Label, Tool: pgtext(pstr(s.Tool)), ParamsRingkas: pgtext(pstr(s.Params)), ResultRingkas: pgtext(pstr(s.Result)),
	}
	if s.PayloadHash != nil {
		params.PayloadHash = pgtext(*s.PayloadHash)
	}
	if s.Gate != nil {
		params.Gate = pgtext(*s.Gate)
	}
	if s.Confidence != nil {
		params.Confidence = pgtext(*s.Confidence)
	}
	if s.StatusText != nil {
		params.StatusText = pgtext(*s.StatusText)
	}
	if s.Catatan != nil {
		params.Catatan = pgtext(*s.Catatan)
	}
	if s.InputTokens != nil {
		params.InputTokens = pgint4(*s.InputTokens)
	}
	if s.OutputTokens != nil {
		params.OutputTokens = pgint4(*s.OutputTokens)
	}
	if err := q.UpsertTrace(r.ctx, *params); err != nil {
		return err
	}
	if r.a.Hub != nil {
		r.a.Hub.Publish(r.key(), events.Event{Type: "trace", Data: s})
	}
	return nil
}

func (r *runner) key() string { return r.shopID + "/" + r.caseID }

func (r *runner) publish(e events.Event) {
	if r.a.Hub != nil {
		r.a.Hub.Publish(r.key(), e)
	}
}

// doStep menjalankan satu langkah: tulis "running", kerjakan fn, tulis status akhir, kembalikan error fn.
func (r *runner) doStep(s TraceStep, fn func() error) error {
	started := r.a.now()
	s.StartedAt = &started
	s.Status = "running"
	s.Attempt = r.attempt
	if err := r.step(s); err != nil {
		return err
	}
	err := fn()
	s.FinishedAt = timePtr(r.a.now())
	if err != nil {
		s.Status = "failed"
		if s.Result == nil {
			s.Result = sp("Tidak bisa diselesaikan.")
		}
	} else {
		s.Status = "done"
	}
	if serr := r.step(s); serr != nil {
		return serr
	}
	return err
}

func timePtr(t time.Time) *time.Time { return &t }

func pstr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// pgtext/pgint4: nilai nullable yang disimpan trace (kolom opsional di docs/API.md).
func pgtext(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

func pgint4(n int32) pgtype.Int4 {
	return pgtype.Int4{Int32: n, Valid: true}
}

// --- ambil data (tahap 1) ---

type videoFrame struct {
	Name   string
	At     string
	Source string // buyer | seller
}

var errRequiredEvidence = errors.New("bukti wajib tidak berhasil diamati")

type caseData struct {
	detail                   returns.ReturnDetail
	order                    orders.Order
	evidence                 map[string][]byte
	hashes                   map[string]string // nama berkas -> sha256 hex isi
	buyerEvidence            []returns.EvidenceFile
	observedEvidence         map[string]bool // nama asli -> media berhasil dikirim ke model
	buyerVideoReady          bool
	packingVideo             string
	videoNames               map[string]string // nama bukti video -> MIME type
	evidenceLabels           map[string]string // nama asli -> label netral untuk model
	labelEvidence            map[string]string // label netral -> nama asli
	videoFiles               []string          // Files API names; always deleted after the run
	geminiFileSent           bool              // at least one evidence file was accepted by Gemini
	frames                   []videoFrame
	videoDurations           map[string]float64 // seconds, measured only after a video is opened
	packingObservationFailed bool
	failedEvidence           map[string]bool // nama asli -> media dicoba tetapi tidak berhasil dibuka
	preprocessDir            string
	preprocessed             map[string][]byte
	preprocessFailed         map[string]bool
}

func (d *caseData) videoReady() bool { return d.packingVideo != "" }
func (d *caseData) packingObserved() bool {
	return d.videoReady() && d.observedEvidence[d.packingVideo] && !d.packingObservationFailed
}
func (d *caseData) hasVideo() bool { return d.buyerVideoReady || d.videoReady() }

// evidenceUnread reports an evidence file that could not be fetched. Its hash is empty, so a result built
// without it must not be stored or reused: Periksa ulang has to try the file again.
func (d *caseData) evidenceUnread() bool {
	for _, h := range d.hashes {
		if h == "" {
			return true
		}
	}
	return false
}

// fetchData mengambil detail retur, pesanan, dan isi berkas bukti dari marketplace sambil menulis
// langkah trace tahap 1. Gagal = langkah failed dan pemeriksaan berhenti.
func (a *Analyzer) fetchData(r *runner, shop marketplaceShop) (*caseData, error) {
	rc := a.ReturnsFor(shop.marketplaceShopID)
	oc := a.OrdersFor(shop.marketplaceShopID)
	c, err := store.New(a.Pool).GetCase(r.ctx, store.GetCaseParams{ShopID: r.shopID, ID: r.caseID})
	if err != nil {
		return nil, fmt.Errorf("baca kasus: %w", err)
	}
	d := &caseData{evidence: map[string][]byte{}, hashes: map[string]string{}, observedEvidence: map[string]bool{}, failedEvidence: map[string]bool{}, videoNames: map[string]string{}, evidenceLabels: map[string]string{}, labelEvidence: map[string]string{}, videoDurations: map[string]float64{}}
	appPacking, appPackingErr := store.New(a.Pool).GetPackingVideo(r.ctx, r.shopID, c.OrderSn)
	if appPackingErr != nil && !errors.Is(appPackingErr, pgx.ErrNoRows) {
		return nil, fmt.Errorf("baca video packing aplikasi: %w", appPackingErr)
	}
	appPackingFound := appPackingErr == nil
	// Legacy direct uploads use DEMO-; marketplace-created demo returns are intentionally read
	// through the mock API like ordinary cases.
	if strings.HasPrefix(c.ReturnSn, "DEMO-") && !strings.HasPrefix(c.ReturnSn, "DEMO-MOCK-") {
		return a.fetchLocalDemoData(r, c, d)
	}

	_, err = r.readStep(1, "Sinkronkan detail retur", "returns.get_return_detail",
		"return_sn "+c.ReturnSn, func() error {
			d.detail, err = rc.GetReturnDetail(r.ctx, c.ReturnSn)
			return err
		})
	if err != nil {
		return nil, err
	}

	_, err = r.readStep(1, "Sinkronkan data pesanan", "orders.get_order_detail",
		"order_sn "+c.OrderSn, func() error {
			d.order, err = oc.GetOrderDetail(r.ctx, c.OrderSn)
			return err
		})
	if err != nil {
		return nil, err
	}

	_, err = r.readStep(1, "Sinkronkan daftar bukti pembeli", "returns.get_return_detail",
		"return_sn "+c.ReturnSn+", bagian bukti", func() error { return nil })
	if err != nil {
		return nil, err
	}

	if appPackingFound {
		filtered := d.detail.Evidence[:0]
		for _, f := range d.detail.Evidence {
			if f.Type == "video" && isPackingEvidenceName(f.Name) {
				continue
			}
			filtered = append(filtered, f)
		}
		d.detail.Evidence = filtered
	}
	// Isi tiap berkas bukti: dipakai untuk hash cache dan dikirim ke model saat tool membukanya.
	// Berkas yang gagal diambil tetap masuk hash dengan isi kosong supaya hash tidak berubah-ubah.
	for _, f := range d.detail.Evidence {
		body, err := rc.GetEvidenceFile(r.ctx, d.detail.ReturnSN, f.Name)
		if err != nil {
			d.hashes[f.Name] = ""
			continue
		}
		buf := make([]byte, 0)
		limit := 100 << 20 // batas sama dengan unggahan; hash harus memakai seluruh isi video
		tmp := make([]byte, 32<<10)
		for len(buf) < limit {
			n, err := body.Body.Read(tmp)
			buf = append(buf, tmp[:n]...)
			if err != nil {
				break
			}
		}
		_ = body.Body.Close()
		sum := sha256.Sum256(buf)
		d.hashes[f.Name] = hex.EncodeToString(sum[:])
		d.evidence[f.Name] = buf
		if f.Type == "video" {
			d.videoNames[f.Name] = videoMIME(f.Name)
			if isPackingEvidenceName(f.Name) {
				d.packingVideo = f.Name
			} else {
				d.buyerVideoReady = true
				d.buyerEvidence = append(d.buyerEvidence, f)
			}
		} else {
			d.buyerEvidence = append(d.buyerEvidence, f)
		}
	}
	if appPackingFound {
		body, err := os.ReadFile(path.Join(a.MediaDir, appPacking.StoragePath))
		if err != nil {
			return nil, fmt.Errorf("baca video packing aplikasi: %w", err)
		}
		if len(body) == 0 {
			return nil, errors.New("video packing aplikasi kosong")
		}
		packing := returns.EvidenceFile{Name: appPacking.Filename, Type: "video"}
		d.detail.Evidence = append(d.detail.Evidence, packing)
		sum := sha256.Sum256(body)
		d.hashes[packing.Name] = hex.EncodeToString(sum[:])
		d.evidence[packing.Name] = body
		d.videoNames[packing.Name] = videoMIME(appPacking.StoragePath)
		d.packingVideo = packing.Name
	}
	assignEvidenceLabels(d)
	return d, nil
}

// assignEvidenceLabels gives the model stable, neutral names while keeping original names server-side.
func assignEvidenceLabels(d *caseData) {
	if d.evidenceLabels == nil {
		d.evidenceLabels = map[string]string{}
	}
	if d.labelEvidence == nil {
		d.labelEvidence = map[string]string{}
	}
	imageNo, videoNo, otherNo := 0, 0, 0
	for _, evidence := range d.detail.Evidence {
		label := ""
		switch {
		case evidence.Type == "video" && evidence.Name == d.packingVideo:
			label = "video packing"
			if _, exists := d.labelEvidence[label]; exists {
				label = fmt.Sprintf("video packing %d", videoNo+1)
			}
		case evidence.Type == "image":
			imageNo++
			label = fmt.Sprintf("foto pembeli %d", imageNo)
		case evidence.Type == "video":
			videoNo++
			label = "video unboxing pembeli"
			if videoNo > 1 {
				label = fmt.Sprintf("video unboxing pembeli %d", videoNo)
			}
		default:
			otherNo++
			label = fmt.Sprintf("bukti pembeli %d", otherNo)
		}
		if _, exists := d.labelEvidence[label]; exists {
			label = fmt.Sprintf("%s %d", label, otherNo+1)
		}
		d.evidenceLabels[evidence.Name] = label
		d.labelEvidence[label] = evidence.Name
	}
}

// fetchLocalDemoData keeps browser-created cases on the exact same analyzer path without
// sending private uploads back through the marketplace HTTP boundary.
func (a *Analyzer) fetchLocalDemoData(r *runner, c store.Case, d *caseData) (*caseData, error) {
	_, err := r.readStep(1, "Sinkronkan detail retur", "returns.get_return_detail", "kasus uji", func() error {
		d.detail = returns.ReturnDetail{Return: returns.Return{ReturnSN: c.ReturnSn, OrderSN: c.OrderSn, Reason: c.ReasonCode, TextReason: strings.TrimPrefix(c.Title, "Pembeli bilang "), RefundAmount: c.ItemPrice, Status: "REQUESTED", Item: []returns.Item{{Name: c.ItemName, ItemPrice: c.ItemPrice, Amount: 1}}}}
		return json.Unmarshal(c.Evidence, &d.detail.Evidence)
	})
	if err != nil {
		return nil, err
	}
	_, err = r.readStep(1, "Sinkronkan data pesanan", "orders.get_order_detail", "pesanan kasus uji", func() error {
		d.order = orders.Order{OrderSN: c.OrderSn, TotalAmount: c.ItemPrice}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, f := range d.detail.Evidence {
		body, err := os.ReadFile(path.Join(a.MediaDir, "uploads", c.ID, f.Name))
		if err != nil {
			return nil, fmt.Errorf("baca unggahan %s: %w", f.Name, err)
		}
		sum := sha256.Sum256(body)
		d.evidence[f.Name], d.hashes[f.Name] = body, hex.EncodeToString(sum[:])
		if f.Type == "video" {
			d.videoNames[f.Name] = videoMIME(f.Name)
			if isPackingEvidenceName(f.Name) {
				d.packingVideo = f.Name
			} else {
				d.buyerVideoReady = true
				d.buyerEvidence = append(d.buyerEvidence, f)
			}
		} else {
			d.buyerEvidence = append(d.buyerEvidence, f)
		}
	}
	assignEvidenceLabels(d)
	return d, nil
}

func isPackingEvidenceName(name string) bool {
	return name == "packing.mp4" || name == "packing.mov" || strings.HasPrefix(name, "packing-")
}

func videoMIME(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".mov":
		return "video/quicktime"
	default:
		return "video/mp4"
	}
}

func (r *runner) readStep(stage int, label, toolName, params string, fn func() error) (TraceStep, error) {
	s := TraceStep{Round: 1, Stage: stage, Step: r.nextStep(stage), Kind: "read",
		Label: label, Tool: sp(toolName), Params: sp(params)}
	err := r.doStep(s, fn)
	return s, err
}

func (r *runner) nextStep(stage int) int {
	r.steps[stage]++
	return r.steps[stage]
}

// --- hash isi kasus (cache) ---

// contentHash menghitung hash isi kasus: detail retur, daftar bukti + hash berkas, versi aturan, versi
// prompt, dan nama model. TIDAK memuat shop_id: dua toko dengan kasus identik berbagi hasil yang sama.
func contentHash(d *caseData, model string) string {
	// Order dipakai tanpa CreateTime dan ShipTime: keduanya dihitung relatif dari startup mock
	// (time.Now() di mock/state.go), jadi berubah setiap mock restart dan membatalkan cache.
	// DueDate juga dibuang: tenggat marketplace tidak mempengaruhi analisis bukti.
	o := d.order
	o.ShipTime = 0
	o.CreateTime = 0
	type evidenceHash struct {
		Type string `json:"type"`
		Hash string `json:"hash"`
	}
	evidence := make([]evidenceHash, 0, len(d.detail.Evidence))
	for _, file := range d.detail.Evidence {
		evidence = append(evidence, evidenceHash{Type: file.Type, Hash: d.hashes[file.Name]})
	}
	sort.Slice(evidence, func(i, j int) bool {
		if evidence[i].Type == evidence[j].Type {
			return evidence[i].Hash < evidence[j].Hash
		}
		return evidence[i].Type < evidence[j].Type
	})
	canonical, _ := json.Marshal(struct {
		ReturnSN      string         `json:"return_sn"`
		OrderSN       string         `json:"order_sn"`
		Reason        string         `json:"reason"`
		TextReason    string         `json:"text_reason"`
		RefundAmount  int64          `json:"refund_amount"`
		Items         []returns.Item `json:"items"`
		Order         orders.Order   `json:"order"`
		Evidence      []evidenceHash `json:"evidence"`
		RulesVersion  string         `json:"rules_version"`
		PromptVersion string         `json:"prompt_version"`
		Model         string         `json:"model"`
		Preprocess    string         `json:"preprocess"`
	}{
		ReturnSN: d.detail.ReturnSN, OrderSN: d.detail.OrderSN, Reason: d.detail.Reason, TextReason: d.detail.TextReason,
		RefundAmount: d.detail.RefundAmount, Items: d.detail.Item, Order: o,
		Evidence: evidence, RulesVersion: rules.Version, PromptVersion: PromptVersion,
		Model: model, Preprocess: VideoPreprocessVersion,
	})
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// originalEvidenceNames returns names that must never appear in model text.
func originalEvidenceNames(d *caseData) []string {
	names := make([]string, 0, len(d.detail.Evidence))
	for _, evidence := range d.detail.Evidence {
		names = append(names, evidence.Name)
	}
	return names
}

func fallbackObservation(d *caseData) rules.Observation {
	findings := make([]rules.Finding, 0, 2)
	if len(d.buyerEvidence) > 0 {
		findings = append(findings, rules.Finding{Side: "neutral", Text: "Bukti pembeli tersedia untuk diperiksa.", Source: d.evidenceLabels[d.buyerEvidence[0].Name], Clarity: "low"})
	}
	if d.packingVideo != "" {
		findings = append(findings, rules.Finding{Side: "neutral", Text: "Video packing tersedia untuk diperiksa.", Source: "video packing", Clarity: "low"})
	}
	if len(findings) == 0 {
		findings = append(findings, rules.Finding{Side: "neutral", Text: "Data retur tersedia untuk diperiksa.", Source: "data retur", Clarity: "low"})
	}
	return rules.Observation{Findings: findings, Confidence: 0}
}

// --- pemeriksaan (tahap 2: loop tool model) ---

func (a *Analyzer) observe(r *runner, d *caseData, shop marketplaceShop) (rules.Observation, error) {
	if d.observedEvidence == nil {
		d.observedEvidence = map[string]bool{}
	}
	if d.videoDurations == nil {
		d.videoDurations = map[string]float64{}
	}
	toolEvidence := make(map[string][]byte, len(d.evidenceLabels))
	toolMIME := make(map[string]string, len(d.evidenceLabels))
	toolBuyerEvidence := make([]returns.EvidenceFile, 0, len(d.buyerEvidence))
	for _, evidence := range d.buyerEvidence {
		label := d.evidenceLabels[evidence.Name]
		if label == "" {
			continue
		}
		copyEvidence := evidence
		copyEvidence.Name = label
		toolBuyerEvidence = append(toolBuyerEvidence, copyEvidence)
		toolEvidence[label] = d.evidence[evidence.Name]
		toolMIME[label] = d.videoNames[evidence.Name]
		if toolMIME[label] == "" {
			toolMIME[label] = mime.TypeByExtension(path.Ext(evidence.Name))
		}
	}
	packingLabel := d.evidenceLabels[d.packingVideo]
	if packingLabel != "" {
		toolEvidence[packingLabel] = d.evidence[d.packingVideo]
		toolMIME[packingLabel] = d.videoNames[d.packingVideo]
	}
	ts := tools.ForCase(tools.CaseData{Detail: d.detail, Order: d.order, Evidence: toolEvidence,
		EvidenceMIME: toolMIME, BuyerEvidence: toolBuyerEvidence, PackingVideo: packingLabel,
		OpenVideo: func(ctx context.Context, label string) (tools.Result, error) {
			if a.Video == nil {
				return tools.Result{}, fmt.Errorf("analisis video belum tersedia")
			}
			name, ok := d.labelEvidence[label]
			if !ok {
				return tools.Result{}, fmt.Errorf("label bukti %q tidak dikenal", label)
			}
			data, ok := d.evidence[name]
			if !ok || len(data) == 0 {
				return tools.Result{}, fmt.Errorf("isi bukti %s tidak bisa diambil", label)
			}
			if duration, probeErr := probeVideoDuration(ctx, data); probeErr == nil {
				d.videoDurations[name] = duration
			}
			sum := sha256.Sum256(data)
			transcodeStarted := time.Now()
			modelData, preprocessed := a.prepareVideo(ctx, d, r.caseID, name, data)
			transcodeDuration := time.Since(transcodeStarted)
			modelMIME, extension := d.videoNames[name], path.Ext(name)
			if preprocessed {
				modelMIME, extension = "video/mp4", ".mp4"
			}
			neutral := fmt.Sprintf("evidence-%x%s", sum[:8], extension)
			fileNames, upload, err := a.uploadVideo(ctx, r, modelData, modelMIME, neutral)
			d.videoFiles = append(d.videoFiles, fileNames...)
			a.log().Info("video observe timing", "case", r.caseID, "kind", "observe_video",
				"original_bytes", len(data), "preprocessed_bytes", len(modelData), "preprocessed", preprocessed,
				"transcode_ms", transcodeDuration.Milliseconds(), "upload_ms", upload.UploadDuration.Milliseconds(),
				"active_wait_ms", upload.ActiveWaitDuration.Milliseconds())
			if len(fileNames) > 0 {
				d.geminiFileSent = true
				if markErr := store.MarkDemoUploadGeminiStarted(ctx, a.Pool, r.shopID, r.caseID); markErr != nil {
					a.log().Warn("tandai unggahan demo ke Gemini", "case", r.caseID, "err", markErr)
				}
			}
			if err != nil {
				return tools.Result{}, err
			}
			return tools.Result{Text: "Video dibuka untuk diamati.", Parts: []*genai.FunctionResponsePart{genai.NewFunctionResponsePartFromURI(upload.URI, modelMIME)}}, nil
		},
	})
	decls := make([]*genai.FunctionDeclaration, 0, len(ts))
	byName := map[string]tools.Tool{}
	for _, t := range ts {
		decls = append(decls, &genai.FunctionDeclaration{Name: t.Name, Description: t.Description, Parameters: t.Parameters})
		byName[t.Name] = t
	}
	cfg := &genai.GenerateContentConfig{
		SystemInstruction: &genai.Content{Parts: []*genai.Part{{Text: systemObserve}}},
		Tools:             []*genai.Tool{{FunctionDeclarations: decls}},
		ResponseMIMEType:  "application/json",
		ResponseSchema:    observationSchemaFor(d),
	}
	if d.hasVideo() {
		cfg.MediaResolution = genai.MediaResolutionMedium
		cfg.Seed = voteSeed(0)
		cfg.ThinkingConfig = &genai.ThinkingConfig{ThinkingLevel: videoThinkingLevel(a.VideoThinking)}
	}
	contents := []*genai.Content{{Role: "user", Parts: []*genai.Part{{Text: observeUserPrompt(d)}}}}

	// Langkah analisis tahap 2: satu per panggilan model (tokens dicatat di sini).
	analyzeStep := TraceStep{Round: 1, Stage: 2, Step: r.nextStep(2), Kind: "analyze",
		Label: "Bandingkan bukti pembeli dan packing", Tool: sp("vision.compare_evidence")}

	rounds := 0
	validationRetry := false
	seenCalls := map[string]tools.Result{} // panggilan identik tidak diulang dalam satu pemeriksaan
	requiredPromptSent := false
	findingPromptSent := false
	var votes []rules.Observation
	votesLost := 0
	voted := false
	// buyerFiles melacak berkas yang dibuka via open_buyer_evidence; pemiliknya ditentukan tool, bukan model.
	buyerFiles := map[string]bool{}
	// knownFiles: semua nama berkas yang bisa dikembalikan tool untuk kasus ini.
	// Temuan yang mengutip berkas di luar daftar ini adalah halusinasi → dibuang.
	knownFiles := map[string]bool{}
	for _, ev := range d.detail.Evidence {
		knownFiles[ev.Name] = true
	}
	openRequired := func(req requiredEvidence) (tools.Result, error) {
		t, ok := byName[req.tool]
		if !ok {
			return tools.Result{}, fmt.Errorf("tool wajib %s tidak tersedia", req.tool)
		}
		args := req.args()
		step := TraceStep{Round: 1, Stage: 2, Step: r.nextStep(2), Kind: "read", Label: t.Label, Tool: sp(t.Name), Params: sp(briefParams(args))}
		started := a.now()
		step.StartedAt = &started
		step.Status = "running"
		step.Attempt = r.attempt
		if err := r.step(step); err != nil {
			return tools.Result{}, err
		}
		result, err := t.Call(r.ctx, args)
		finished := a.now()
		step.FinishedAt = &finished
		if err != nil {
			d.markEvidenceFailed(d.labelEvidence[req.label])
			step.Status = "failed"
			step.Result = sp("Tidak bisa dibuka: " + err.Error())
			_ = r.step(step)
			return tools.Result{}, err
		}
		if !result.Observed {
			d.markEvidenceFailed(d.labelEvidence[req.label])
			step.Status = "failed"
			step.Result = sp("Bukti tidak berhasil diperiksa.")
			_ = r.step(step)
			return tools.Result{}, fmt.Errorf("bukti %s tidak berhasil diperiksa", req.label)
		}
		step.Status = "done"
		step.Result = sp(result.Text)
		_ = r.step(step)
		seenCalls[t.Name+"|"+briefParams(args)] = result
		if result.EvidenceLabel != "" {
			if name := d.labelEvidence[result.EvidenceLabel]; name != "" {
				d.observedEvidence[name] = true
				if t.Name == "evidence.open_buyer_evidence" {
					buyerFiles[name] = true
				}
			}
		}
		return result, nil
	}
	for {
		// Langkah analisis menandai putaran model yang sedang berjalan (SSE: Berjalan -> Selesai/Gagal).
		started := a.now()
		analyzeStep.StartedAt = &started
		analyzeStep.FinishedAt = nil
		analyzeStep.Status = "running"
		analyzeStep.Attempt = r.attempt
		if err := r.step(analyzeStep); err != nil {
			return rules.Observation{}, err
		}
		kind := "observe"
		if d.hasVideo() {
			kind = "observe_video"
		}
		resp, err := a.callModel(r, cfg, contents, kind, &analyzeStep)
		finished := a.now()
		analyzeStep.FinishedAt = &finished
		if err != nil {
			if errors.Is(err, ErrRetryExhausted) {
				// Tetap netral: kasus tidak gagal, pekerja menjadwalkan ulang nanti.
				analyzeStep.Status = "queued"
				analyzeStep.Result = sp("Layanan pemeriksaan sementara tidak tersedia.")
				r.step(analyzeStep)
				return rules.Observation{}, err
			}
			analyzeStep.Status = "failed"
			analyzeStep.Result = sp("Model tidak menjawab.")
			r.step(analyzeStep)
			return rules.Observation{}, fmt.Errorf("panggilan model: %w", err)
		}
		calls := functionCalls(resp)
		if len(calls) == 0 {
			text := responseText(resp)
			filenameLeak := containsEvidenceFilename(text, originalEvidenceNames(d))
			var obs rules.Observation
			var perr error
			if filenameLeak {
				perr = evidenceFilenameError(text, originalEvidenceNames(d))
			} else {
				obs, perr = parseObservation(text, d.packingObserved())
			}
			if perr == nil {
				sanitizeObservationTimestamps(&obs, d)
				if !voted && len(missingRequiredEvidence(d)) == 0 {
					voted = true
					votes, votesLost = a.extraVotes(r, d, cfg, contents, &analyzeStep)
				}
				applyVotes(&obs, votes)
				if votesLost > 0 {
					// One answer left standing is no majority; two that agree still are. Neither is stored for reuse.
					obs.VotesSplit = obs.VotesSplit || len(votes) == 0
					r.noCache = true
				}
			}
			if perr == nil {
				translateObservationEvidence(&obs, d.labelEvidence, d.evidenceLabels, buyerFiles, knownFiles)
				rejectEvidenceAvailabilityFindings(d, &obs)
				mapVideoChecklistFindings(d, &obs)
				if d.packingObservationFailed {
					guardVideo(&obs, false)
					appendPackingFailureFinding(&obs)
				}
				if len(obs.Findings) == 0 {
					perr = fmt.Errorf("temuan kosong setelah validasi bukti")
				}
			}
			if perr == nil {
				missing := missingRequiredEvidence(d)
				if len(missing) > 0 {
					if !requiredPromptSent {
						requiredPromptSent = true
						contents = append(contents, modelContent(resp), &genai.Content{Role: "user", Parts: []*genai.Part{{Text: requiredEvidencePrompt(missing)}}})
						continue
					}
					modelParts := make([]*genai.Part, 0, len(missing))
					responseParts := make([]*genai.Part, 0, len(missing))
					for _, req := range missing {
						result, openErr := openRequired(req)
						call := &genai.FunctionCall{Name: req.tool, Args: req.args()}
						modelParts = append(modelParts, &genai.Part{FunctionCall: call})
						if openErr != nil {
							if errors.Is(openErr, ErrRetryLimit) {
								analyzeStep.Status = "failed"
								analyzeStep.Result = sp("Pemeriksa tetap sibuk setelah beberapa percobaan.")
								_ = r.step(analyzeStep)
								return rules.Observation{}, openErr
							}
							if req.packing {
								d.markEvidenceFailed(d.packingVideo)
								responseParts = append(responseParts, genai.NewPartFromFunctionResponse(req.tool, map[string]any{"error": openErr.Error()}))
								continue
							}
							analyzeStep.Status = "failed"
							analyzeStep.Result = sp("Bukti pembeli tidak berhasil diamati; pemeriksaan dihentikan.")
							r.step(analyzeStep)
							return rules.Observation{}, errRequiredEvidence
						}
						responseParts = append(responseParts, genai.NewPartFromFunctionResponseWithParts(req.tool, map[string]any{"output": result.Text}, result.Parts))
					}
					contents = append(contents, &genai.Content{Role: "model", Parts: modelParts}, &genai.Content{Role: "user", Parts: responseParts})
					continue
				}
				missingFindings := missingObservedFindings(d, obs.Findings)
				if len(missingFindings) > 0 {
					if !findingPromptSent {
						findingPromptSent = true
						contents = append(contents, modelContent(resp), &genai.Content{Role: "user", Parts: []*genai.Part{{Text: requiredFindingPrompt(missingFindings)}}})
						continue
					}
					appendMissingObservedFindings(&obs, missingFindings)
				}
				if validationRetry {
					analyzeStep.Result = sp("Jawaban pertama tidak sesuai; jawaban kedua dipakai.")
				}
				if (len(votes) > 0 || votesLost > 0) && !validationRetry {
					analyzeStep.Result = sp(voteSummary(votes, votesLost, obs.VotesSplit))
				}
				analyzeStep.Status = "done"
				r.step(analyzeStep)
				return obs, nil
			}
			if validationRetry {
				analyzeStep.Status = "done"
				analyzeStep.Result = sp("Checklist atau temuan bebas tetap tidak valid; dipakai temuan netral.")
				r.step(analyzeStep)
				r.noCache = true
				return neutralObservationAfterChecklistFailure(d, obs), nil
			}
			validationRetry = true
			privacyRejected := filenameLeak || strings.Contains(perr.Error(), "nama berkas")
			instruction := "Jawabanmu tidak sesuai format. Jawab ulang hanya dengan JSON yang sah sesuai skema. Jangan menyalin nama berkas, nomor pesanan, atau teks label pengiriman."
			if d.hasVideo() && strings.Contains(perr.Error(), "temuan kosong") {
				instruction = videoChecklistFollowUpPrompt(d)
			}
			if !privacyRejected {
				contents = append(contents, modelContent(resp))
			}
			contents = append(contents, &genai.Content{Role: "user", Parts: []*genai.Part{{Text: instruction}}})
			continue
		}

		rounds++
		if rounds > maxRounds {
			analyzeStep.Status = "failed"
			analyzeStep.Result = sp("Terlalu banyak langkah pembacaan (maksimal 8 putaran).")
			r.step(analyzeStep)
			return rules.Observation{}, fmt.Errorf("melewati batas %d putaran tool", maxRounds)
		}
		// Jalankan tool yang diminta model, catat tiap panggilan sebagai langkah trace.
		frParts := make([]*genai.Part, 0, len(calls))
		for _, call := range calls {
			// Pemilik bukti ditentukan setelah tool berhasil membuka media; permintaan
			// yang gagal tidak boleh membuat temuan berikutnya tampak punya sumber sah.
			t, ok := byName[call.Name]
			if !ok {
				frParts = append(frParts, genai.NewPartFromFunctionResponse(call.Name, map[string]any{"error": "tool tidak dikenal"}))
				continue
			}
			stage := toolStage(t.Name)
			step := TraceStep{Round: 1, Stage: stage, Step: r.nextStep(stage), Kind: "read",
				Label: t.Label, Tool: sp(t.Name), Params: sp(briefParams(call.Args))}
			// Panggilan identik dalam satu pemeriksaan tidak diulang: hasilnya sama, jadi cukup
			// dikembalikan dari memori (model tetap bebas memilih tool, hanya pengulangan yang dipangkas).
			key := t.Name + "|" + briefParams(call.Args)
			if prev, seen := seenCalls[key]; seen {
				now := a.now()
				step.StartedAt, step.FinishedAt = &now, &now
				step.Status = "skipped"
				step.Result = sp("Sudah diambil sebelumnya; hasilnya sama.")
				if prev.Observed && prev.EvidenceLabel != "" {
					if name := d.labelEvidence[prev.EvidenceLabel]; name != "" {
						d.observedEvidence[name] = true
						if call.Name == "evidence.open_buyer_evidence" {
							buyerFiles[name] = true
						}
					}
				}
				if err := r.step(step); err != nil {
					return rules.Observation{}, err
				}
				frParts = append(frParts, genai.NewPartFromFunctionResponse(call.Name, map[string]any{"output": prev.Text}))
				continue
			}
			started := a.now()
			step.StartedAt = &started
			step.Status = "running"
			step.Attempt = r.attempt
			if err := r.step(step); err != nil {
				return rules.Observation{}, err
			}
			result, terr := t.Call(r.ctx, call.Args)
			finished := a.now()
			step.FinishedAt = &finished
			if terr != nil {
				d.markEvidenceFailed(evidenceNameFromToolCall(d, call.Name, call.Args))
				if errors.Is(terr, ErrRetryExhausted) {
					step.Status = "queued"
					step.Result = sp("Pemeriksaan video tertunda.")
					if err := r.step(step); err != nil {
						return rules.Observation{}, err
					}
					return rules.Observation{}, terr
				}
				if errors.Is(terr, ErrRetryLimit) {
					step.Status = "failed"
					step.Result = sp("Pemeriksa tetap sibuk setelah beberapa percobaan.")
					if err := r.step(step); err != nil {
						return rules.Observation{}, err
					}
					return rules.Observation{}, terr
				}
				step.Status = "failed"
				step.Result = sp("Tidak bisa dibuka: " + terr.Error())
				frParts = append(frParts, genai.NewPartFromFunctionResponse(call.Name, map[string]any{"error": terr.Error()}))
			} else {
				step.Status = "done"
				step.Result = sp(result.Text)
				seenCalls[key] = result
				if !result.Observed {
					d.markEvidenceFailed(evidenceNameFromToolCall(d, call.Name, call.Args))
				}
				if result.Observed && result.EvidenceLabel != "" {
					if name := d.labelEvidence[result.EvidenceLabel]; name != "" {
						d.observedEvidence[name] = true
						if call.Name == "evidence.open_buyer_evidence" {
							buyerFiles[name] = true
						}
					}
				}
				frParts = append(frParts, genai.NewPartFromFunctionResponseWithParts(call.Name,
					map[string]any{"output": result.Text}, result.Parts))
			}
			if err := r.step(step); err != nil {
				return rules.Observation{}, err
			}
		}
		// Putaran ke-4 dan seterusnya: ingatkan model untuk berhenti memanggil tool yang hasilnya
		// tidak akan berubah — jawab JSON temuan. Bukan urutan hardcode, hanya rem pengulangan.
		if rounds >= 4 {
			frParts = append(frParts, &genai.Part{Text: "Hasil tool tidak akan berubah bila dipanggil lagi dengan parameter yang sama. Jangan ulangi panggilan; sekarang jawab dengan JSON temuan sesuai skema."})
		}
		contents = append(contents, modelContent(resp), &genai.Content{Role: "user", Parts: frParts})
	}
}

func sanitizeObservationTimestamps(obs *rules.Observation, d *caseData) {
	kept := obs.Findings[:0]
	for _, finding := range obs.Findings {
		rawAt := timestampRE.FindString(finding.Source)
		at := timestampFromText(finding.Source)
		rawTextAt := timestampRE.FindString(finding.Text)
		textAt := timestampFromText(finding.Text)
		if (rawAt != "" && at == "") || (rawTextAt != "" && textAt == "") {
			continue
		}
		if textAt != "" && (at == "" || textAt != at) {
			continue
		}
		if at != "" && !validObservedVideoTimestamp(d, finding.Source, at) {
			continue
		}
		kept = append(kept, finding)
	}
	obs.Findings = kept
	sanitizeVideoChecklistTimestamps(obs, d)
	if obs.Video == nil {
		return
	}
	if obs.Video.Packing != nil || obs.Video.Unboxing != nil || len(obs.Video.Checklist) > 0 {
		return
	}
	if observedVideoName(d, "video unboxing pembeli") == "" {
		obs.Video = nil
		return
	}
	for i := range obs.Video.Barang {
		if at := timestampFromText(obs.Video.Barang[i].Detik); at == "" || !validObservedVideoTimestamp(d, "video unboxing pembeli", at) {
			obs.Video.Barang[i].Detik = ""
		} else {
			obs.Video.Barang[i].Detik = at
		}
	}
	if at := obs.Video.SegelAwal.Detik; at != nil {
		if normalized := timestampFromText(*at); normalized == "" || !validObservedVideoTimestamp(d, "video unboxing pembeli", normalized) {
			obs.Video.SegelAwal.Detik = nil
		} else {
			*at = normalized
		}
	}
	if at := obs.Video.NomorLabel.Detik; at != nil {
		if normalized := timestampFromText(*at); normalized == "" || !validObservedVideoTimestamp(d, "video unboxing pembeli", normalized) {
			obs.Video.NomorLabel.Detik = nil
		} else {
			*at = normalized
		}
	}
}

func observedVideoName(d *caseData, source string) string {
	lower := strings.ToLower(source)
	if strings.Contains(lower, "packing") {
		if d.packingVideo != "" && d.observedEvidence[d.packingVideo] {
			return d.packingVideo
		}
		return ""
	}
	var only string
	for _, evidence := range d.buyerEvidence {
		if evidence.Type != "video" || !d.observedEvidence[evidence.Name] {
			continue
		}
		label := strings.ToLower(d.evidenceLabels[evidence.Name])
		if label != "" && strings.Contains(lower, label) {
			return evidence.Name
		}
		if only != "" {
			return ""
		}
		only = evidence.Name
	}
	return only
}

func validObservedVideoTimestamp(d *caseData, source, at string) bool {
	lower := strings.ToLower(source)
	if !strings.Contains(lower, "video") && !strings.Contains(lower, "packing") && !strings.Contains(lower, "unboxing") {
		return false
	}
	name := observedVideoName(d, source)
	duration, known := d.videoDurations[name]
	seconds, valid := timestampSeconds(at)
	return name != "" && d.observedEvidence[name] && known && valid && seconds < duration
}

type requiredEvidence struct {
	label   string
	tool    string
	packing bool
}

func (r requiredEvidence) args() map[string]any {
	if r.tool == "evidence.open_buyer_evidence" {
		return map[string]any{"name": r.label}
	}
	return nil
}

func (d *caseData) markEvidenceFailed(name string) {
	if name == "" {
		return
	}
	if d.failedEvidence == nil {
		d.failedEvidence = map[string]bool{}
	}
	d.failedEvidence[name] = true
	if name == d.packingVideo {
		d.packingObservationFailed = true
	}
}

func evidenceNameFromToolCall(d *caseData, toolName string, args map[string]any) string {
	if toolName == "evidence.open_packing_video" {
		return d.packingVideo
	}
	if toolName != "evidence.open_buyer_evidence" {
		return ""
	}
	label, _ := args["name"].(string)
	for knownLabel, name := range d.labelEvidence {
		if strings.EqualFold(strings.TrimSpace(label), knownLabel) {
			return name
		}
	}
	return ""
}

func findingEvidence(d *caseData, source string) (name, label string, ok bool) {
	type candidate struct{ name, label string }
	candidates := make([]candidate, 0, len(d.labelEvidence))
	for label, name := range d.labelEvidence {
		if label != "" && name != "" {
			candidates = append(candidates, candidate{name: name, label: label})
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return len(candidates[i].label) > len(candidates[j].label) })
	low := strings.ToLower(source)
	for _, candidate := range candidates {
		if strings.Contains(low, strings.ToLower(candidate.label)) {
			return candidate.name, candidate.label, true
		}
	}
	return "", "", false
}

func failedEvidenceFindingAllowed(f rules.Finding) bool {
	if f.Side != "neutral" {
		return false
	}
	normalized := strings.Trim(strings.ToLower(strings.Join(strings.Fields(f.Text), " ")), ".!?")
	return normalized == "tidak berhasil diperiksa" || strings.HasSuffix(normalized, " tidak berhasil diperiksa")
}

// rejectEvidenceAvailabilityFindings membuang klaim yang bertentangan dengan hasil buka media.
// Bukti gagal dibuka hanya boleh meninggalkan temuan netral standar; bukti yang berhasil dibuka
// tidak boleh disebut tidak tersedia karena klaim itu akan menyesatkan aturan dan penjual.
func rejectEvidenceAvailabilityFindings(d *caseData, obs *rules.Observation) {
	kept := obs.Findings[:0]
	for _, finding := range obs.Findings {
		name, label, ok := findingEvidence(d, finding.Source)
		if !ok {
			kept = append(kept, finding)
			continue
		}
		failed := d.failedEvidence[name] || (name == d.packingVideo && d.packingObservationFailed)
		if failed {
			if failedEvidenceFindingAllowed(finding) {
				kept = append(kept, finding)
			}
			continue
		}
		if d.observedEvidence[name] && findingClaimsEvidenceUnavailable(finding.Text, label) {
			continue
		}
		kept = append(kept, finding)
	}
	obs.Findings = kept
}

func missingRequiredEvidence(d *caseData) []requiredEvidence {
	missing := make([]requiredEvidence, 0, len(d.buyerEvidence)+1)
	for _, evidence := range d.buyerEvidence {
		if evidence.Type == "video" && !d.observedEvidence[evidence.Name] {
			missing = append(missing, requiredEvidence{label: d.evidenceLabels[evidence.Name], tool: "evidence.open_buyer_evidence"})
		}
	}
	if d.packingVideo != "" && !d.packingObserved() && !d.packingObservationFailed {
		missing = append(missing, requiredEvidence{label: d.evidenceLabels[d.packingVideo], tool: "evidence.open_packing_video", packing: true})
	}
	return missing
}

func requiredEvidencePrompt(missing []requiredEvidence) string {
	labels := make([]string, 0, len(missing))
	for _, evidence := range missing {
		if evidence.label != "" {
			labels = append(labels, evidence.label)
		}
	}
	return "Sebelum menjawab JSON, buka semua bukti wajib yang belum diperiksa dengan tool yang sesuai. Label yang belum dibuka: " + strings.Join(labels, ", ") + ". Jangan melewati bukti ini; panggil tool untuk masing-masing label lalu baru laporkan temuan."
}

// missingObservedFindings mencari bukti yang sudah berhasil dibuka tetapi belum disebut
// dengan label sumbernya. Setiap media yang benar-benar diamati harus punya temuan sendiri.
func missingObservedFindings(d *caseData, findings []rules.Finding) []requiredEvidence {
	missing := make([]requiredEvidence, 0, len(d.buyerEvidence)+1)
	seen := func(label string) bool {
		if label == "" {
			return true
		}
		for _, finding := range findings {
			if strings.Contains(strings.ToLower(finding.Source), strings.ToLower(label)) {
				return true
			}
		}
		return false
	}
	for _, evidence := range d.buyerEvidence {
		if !d.observedEvidence[evidence.Name] {
			continue
		}
		label := d.evidenceLabels[evidence.Name]
		if !seen(label) {
			missing = append(missing, requiredEvidence{label: label, tool: "evidence.open_buyer_evidence"})
		}
	}
	if d.packingObserved() {
		label := d.evidenceLabels[d.packingVideo]
		if !seen(label) {
			missing = append(missing, requiredEvidence{label: label, tool: "evidence.open_packing_video", packing: true})
		}
	}
	return missing
}

func requiredFindingPrompt(missing []requiredEvidence) string {
	labels := make([]string, 0, len(missing))
	for _, evidence := range missing {
		if evidence.label != "" {
			labels = append(labels, evidence.label)
		}
	}
	return "Setiap bukti yang sudah berhasil dibuka harus memiliki minimal satu temuan berlabel. Tambahkan temuan untuk setiap label berikut, dan cantumkan label sumber persis di field source: " + strings.Join(labels, ", ") + ". Temuannya boleh netral bila isi bukti tidak mendukung sisi mana pun."
}

func appendMissingObservedFindings(obs *rules.Observation, missing []requiredEvidence) {
	for _, evidence := range missing {
		text := evidence.label + " belum cukup terlihat untuk menarik kesimpulan."
		if evidence.packing {
			text = "Video packing belum cukup terlihat untuk menarik kesimpulan."
		} else if strings.Contains(strings.ToLower(evidence.label), "video unboxing") {
			text = "Video unboxing belum cukup terlihat untuk menarik kesimpulan."
		}
		obs.Findings = append(obs.Findings, rules.Finding{Side: "neutral", Text: text, Source: evidence.label, Clarity: "low"})
	}
}

func appendPackingFailureFinding(obs *rules.Observation) {
	for _, finding := range obs.Findings {
		if finding.Source == "video packing" && failedEvidenceFindingAllowed(finding) {
			return
		}
	}
	obs.Findings = append(obs.Findings, rules.Finding{
		Side: "neutral", Text: "Video packing tidak berhasil diperiksa.", Source: "video packing", Clarity: "low",
	})
}

// modelContent mengembalikan isi kandidat pertama persis seperti dikirim model. Penting untuk model
// thinking (gemini-3.5-flash-lite): bagian function call membawa thought_signature yang WAJIB dikirim
// balik apa adanya; menyusun ulang part dari FunctionCall saja membuat API menolak dengan 400.
func modelContent(resp *genai.GenerateContentResponse) *genai.Content {
	for _, cand := range resp.Candidates {
		if cand.Content != nil {
			return cand.Content
		}
	}
	return &genai.Content{Role: "model", Parts: []*genai.Part{}}
}

func functionCalls(resp *genai.GenerateContentResponse) []*genai.FunctionCall {
	var out []*genai.FunctionCall
	for _, cand := range resp.Candidates {
		if cand.Content == nil {
			continue
		}
		for _, p := range cand.Content.Parts {
			if p.FunctionCall != nil {
				out = append(out, p.FunctionCall)
			}
		}
	}
	return out
}

func responseText(resp *genai.GenerateContentResponse) string {
	var sb strings.Builder
	for _, cand := range resp.Candidates {
		if cand.Content == nil {
			continue
		}
		for _, p := range cand.Content.Parts {
			sb.WriteString(p.Text)
		}
	}
	return sb.String()
}

// briefParams: satu baris "kunci nilai, kunci nilai".
func briefParams(args map[string]any) string {
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(fmt.Sprintf("%s %v", k, args[k]))
	}
	return sb.String()
}

func toolStage(toolName string) int {
	switch toolName {
	case "returns.get_return_detail", "orders.get_order_detail", "evidence.list_buyer_evidence":
		return 1
	case "evidence.open_packing_video":
		return 2
	default:
		return 2
	}
}

// callModel records usage and performs at most one short retry while the job is active.
// Queue backoff happens after the job is returned to queued/delayed state.
func (a *Analyzer) callModel(r *runner, cfg *genai.GenerateContentConfig, contents []*genai.Content, kind string, usageStep *TraceStep) (*genai.GenerateContentResponse, error) {
	used := retryCount(r)
	fastRetried := false
	for {
		ctx, cancel := context.WithTimeout(r.ctx, a.callTimeout(kind))
		started := a.now()
		model := a.ModelName
		if kind == "observe_video" && a.VideoModel != "" {
			model = a.VideoModel
		}
		resp, err := a.Model.Generate(ctx, model, contents, cfg)
		cancel()
		recordUsage(r, kind, model, resp, err, time.Since(started))
		if err == nil {
			applyUsage(usageStep, resp)
			return resp, nil
		}
		if !IsRetryableModelError(err) {
			return nil, err
		}
		if isDailyQuotaError(err) {
			return nil, &retryError{cause: err, retries: used, daily: true}
		}
		used++
		if used >= MaxQuotaRetries {
			return nil, &retryError{cause: err, retries: used, terminal: true}
		}
		if fastRetried {
			return nil, &retryError{cause: err, retries: used}
		}
		fastRetried = true
		a.log().Warn("gemini sementara tidak tersedia, coba lagi cepat", "case", r.caseID, "attempt", used, "delay", fastRetryDelay)
		a.sleep(fastRetryDelay)
	}
}

func (a *Analyzer) backoffBase() time.Duration {
	if a.BackoffBase > 0 {
		return a.BackoffBase
	}
	return time.Minute
}

func (a *Analyzer) callTimeout(kind string) time.Duration {
	if a.CallTimeout > 0 {
		return a.CallTimeout
	}
	if kind == "observe_video" {
		return videoCallTimeout
	}
	return modelCallTimeout
}

func videoThinkingLevel(value string) genai.ThinkingLevel {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case string(genai.ThinkingLevelMinimal):
		return genai.ThinkingLevelMinimal
	case string(genai.ThinkingLevelLow):
		return genai.ThinkingLevelLow
	case string(genai.ThinkingLevelMedium):
		return genai.ThinkingLevelMedium
	case string(genai.ThinkingLevelHigh):
		return genai.ThinkingLevelHigh
	case string(genai.ThinkingLevelXhigh):
		return genai.ThinkingLevelXhigh
	default:
		return genai.ThinkingLevelLow
	}
}

// recordUsage mencatat token tiap panggilan model ke log dan tabel model_calls (make gemini-usage).
func recordUsage(r *runner, kind, model string, resp *genai.GenerateContentResponse, err error, dur time.Duration) {
	in, out := int32(0), int32(0)
	if resp != nil && resp.UsageMetadata != nil {
		in, out = resp.UsageMetadata.PromptTokenCount, resp.UsageMetadata.CandidatesTokenCount
	}
	status := "ok"
	if err != nil {
		status = "error"
	}
	r.a.log().Info("gemini", "model", model, "case", r.caseID, "kind", kind, "status", status,
		"in_tokens", in, "out_tokens", out, "ms", dur.Milliseconds())
	q := store.New(r.a.Pool)
	r.a.warnIf("catat panggilan model", r.caseID, q.InsertModelCall(r.ctx, store.InsertModelCallParams{
		ShopID: r.shopID, CaseID: r.caseID, Model: model, Kind: kind,
		InputTokens: in, OutputTokens: out, Status: status, DurationMs: pgint4(int32(dur.Milliseconds())),
	}))
}

func applyUsage(step *TraceStep, resp *genai.GenerateContentResponse) {
	if step == nil || resp == nil || resp.UsageMetadata == nil {
		return
	}
	in, out := resp.UsageMetadata.PromptTokenCount, resp.UsageMetadata.CandidatesTokenCount
	// Token dijumlahkan: satu langkah bisa memuat beberapa panggilan model (validasi ulang, putaran tool).
	if step.InputTokens != nil {
		in += *step.InputTokens
	}
	if step.OutputTokens != nil {
		out += *step.OutputTokens
	}
	step.InputTokens, step.OutputTokens = &in, &out
}

// --- penjelasan (tahap 3) ---

func (a *Analyzer) explain(r *runner, d *caseData, obs rules.Observation, dec rules.Decision) (string, error) {
	cfg := &genai.GenerateContentConfig{
		SystemInstruction: &genai.Content{Parts: []*genai.Part{{Text: systemExplain}}},
		ResponseMIMEType:  "application/json",
		Temperature:       genai.Ptr(float32(0.4)),
	}
	req := explainRequest{
		Option: dec.Option, Title: dec.Title, Amount: partialAmountOf(dec),
		Case:          observeUserPrompt(d),
		Findings:      obs.Findings,
		Price:         casePrice(d),
		EvidenceNames: originalEvidenceNames(d),
		EvidenceTypes: availableEvidenceTypes(d),
	}
	contents := []*genai.Content{{Role: "user", Parts: []*genai.Part{{Text: explainUserPrompt(req)}}}}
	step := TraceStep{Round: 1, Stage: 3, Step: r.nextStep(3), Kind: "analyze", Attempt: r.attempt,
		Label: "Tulis ringkasan saran", Tool: sp("model.explain")}
	resp, err := a.callModel(r, cfg, contents, "explain", &step)
	if err != nil {
		if errors.Is(err, ErrRetryExhausted) {
			step.Status = "queued"
			step.Result = sp("Penjelasan sementara tidak tersedia.")
			r.step(step)
			return "", err
		}
		if errors.Is(err, ErrRetryLimit) {
			step.Status = "failed"
			step.Result = sp("Pemeriksa tetap sibuk setelah beberapa percobaan.")
			r.step(step)
			return "", err
		}
		step.Status = "failed"
		step.Result = sp("Penjelasan model tidak tersedia; dipakai teks baku.")
		r.step(step)
		a.log().Warn("penjelasan model gagal, pakai template", "case", r.caseID, "err", err)
		return templateExplanation(dec.Option, casePrice(d)), nil
	}

	out, verr := decodeExplanation(resp, dec.Option, req)
	if verr != nil {
		contents = append(contents, modelContent(resp), &genai.Content{Role: "user", Parts: []*genai.Part{{Text: "Jawabanmu tidak sah (" + verr.Error() + "). Tulis ulang JSON hanya dengan klaim yang didukung temuan dan jenis bukti yang tersedia. Jangan menulis nama berkas, nomor pesanan, atau teks label pengiriman."}}})
		step.Attempt = r.attempt + 1
		retry, retryErr := a.callModel(r, cfg, contents, "explain", &step)
		if retryErr == nil {
			out, verr = decodeExplanation(retry, dec.Option, req)
			if verr == nil {
				step.Status = "done"
				step.Result = sp("Jawaban pertama tidak sah; penjelasan kedua dipakai.")
				step.Confidence = sp(dec.Confidence)
				r.step(step)
				return sanitizeText(out.Text), nil
			}
		} else if errors.Is(retryErr, ErrRetryExhausted) {
			step.Status = "queued"
			step.Result = sp("Penjelasan sementara tidak tersedia.")
			r.step(step)
			return "", retryErr
		} else if errors.Is(retryErr, ErrRetryLimit) {
			step.Status = "failed"
			step.Result = sp("Pemeriksa tetap sibuk setelah beberapa percobaan.")
			r.step(step)
			return "", retryErr
		}
		a.log().Warn("penjelasan model dibuang", "case", r.caseID, "err", verr)
		step.Status = "done"
		step.Result = sp("Penjelasan model tidak sesuai setelah satu ulang; dipakai teks baku.")
		step.Confidence = sp(dec.Confidence)
		r.step(step)
		return templateExplanation(dec.Option, casePrice(d)), nil
	}
	step.Status = "done"
	step.Result = sp("Ringkasan saran ditulis.")
	step.Confidence = sp(dec.Confidence)
	r.step(step)
	return sanitizeText(out.Text), nil
}

func decodeExplanation(resp *genai.GenerateContentResponse, decided string, req explainRequest) (explainResponse, error) {
	var out explainResponse
	text := responseText(resp)
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		out = explainResponse{Text: text}
	}
	if err := validateExplanation(out, decided, req); err != nil {
		return out, err
	}
	return out, nil
}

func availableEvidenceTypes(d *caseData) map[string]bool {
	kinds := map[string]bool{}
	for _, evidence := range d.buyerEvidence {
		switch evidence.Type {
		case "image":
			kinds["foto"] = true
		case "video":
			kinds["video_unboxing"] = true
		}
	}
	if d.packingVideo != "" && !d.packingObservationFailed {
		kinds["video_packing"] = true
	}
	return kinds
}

func casePrice(d *caseData) int64 {
	if len(d.detail.Item) == 0 {
		return d.detail.RefundAmount
	}
	return d.detail.Item[0].ItemPrice
}

// partialAmountOf: nominal refund sebagian yang dihitung aturan (0 bila bukan pilihan partial).
func partialAmountOf(dec rules.Decision) int64 {
	if dec.Option != "partial" {
		return 0
	}
	for _, o := range dec.Options {
		if o.Key == "partial" {
			return o.DefaultAmount
		}
	}
	return 0
}
