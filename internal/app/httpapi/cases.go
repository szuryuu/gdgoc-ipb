package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"saksiretur/internal/app/agent"
	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/rules"
	"saksiretur/internal/app/store"
	"saksiretur/internal/platform"
)

// caseSummary adalah CaseSummary di docs/API.md.
type caseSummary struct {
	ID       string `json:"id"`
	ReturnSN string `json:"return_sn"`
	OrderSN  string `json:"order_sn"`
	Title    string `json:"title"`
	Reason   string `json:"reason"`
	Item     struct {
		Name  string `json:"name"`
		Price int64  `json:"price"`
	} `json:"item"`
	Thumb         *string         `json:"thumb"`
	Status        string          `json:"status"`
	DeadlineAt    *string         `json:"deadline_at"`
	Suggestion    json.RawMessage `json:"suggestion"` // null selama belum dianalisis
	Outcome       json.RawMessage `json:"outcome"`
	QuotaBlocked  bool            `json:"quota_blocked"`
	CheckState    string          `json:"check_state,omitempty"`
	CheckRetryAt  *string         `json:"check_retry_at,omitempty"`
	AnalysisStale bool            `json:"analysis_stale,omitempty"`
}

func isStaleAnalysis(rulesVersion, promptVersion string) bool {
	return rulesVersion != "" && (rulesVersion != rules.Version || promptVersion != agent.PromptVersion)
}

func (s *server) caseAnalysisStale(ctx context.Context, shopID, caseID string) (bool, error) {
	versions, err := store.New(s.Pool).GetAnalysisVersions(ctx, store.GetAnalysisVersionsParams{ShopID: shopID, CaseID: caseID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return isStaleAnalysis(versions.RulesVersion, versions.PromptVersion), nil
}

func newCaseSummary(c store.ListCasesRow) caseSummary {
	stale := c.Status == "needs_decision" && isStaleAnalysis(c.RulesVersion, c.PromptVersion)
	out := caseSummary{
		ID: c.ID, ReturnSN: c.ReturnSn, OrderSN: c.OrderSn, Title: c.Title, Reason: c.Reason, Status: c.Status,
		Suggestion: c.Suggestion, Outcome: c.Outcome, QuotaBlocked: c.QuotaBlocked, CheckState: c.CheckState,
		AnalysisStale: stale,
	}
	if stale {
		out.Suggestion = json.RawMessage("null")
	}
	out.Item.Name, out.Item.Price = c.ItemName, c.ItemPrice
	if c.ThumbUrl.Valid {
		// Antarmuka tidak boleh memanggil marketplace langsung; gambar disajikan lewat server (caseThumb).
		t := "/api/cases/" + url.PathEscape(c.ID) + "/thumb"
		out.Thumb = &t
	}
	if c.DeadlineAt != nil {
		d := c.DeadlineAt.UTC().Format(time.RFC3339)
		out.DeadlineAt = &d
	}
	if c.CheckRetryAt != nil {
		d := c.CheckRetryAt.UTC().Format(time.RFC3339)
		out.CheckRetryAt = &d
	}
	return out
}

// queueSyncInterval membatasi sinkron antrean: paling sering sekali per toko dalam rentang ini.
const queueSyncInterval = 30 * time.Second

func (s *server) listCases(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	ctx := r.Context()
	syncErr := s.syncer.SyncIfStale(ctx, sess.Shop.ID, queueSyncInterval)
	rows, err := store.New(s.Pool).ListCases(ctx, sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	if syncErr != nil {
		if !errors.Is(syncErr, context.Canceled) {
			s.Log.Warn("sinkron dari marketplace gagal", "err", syncErr)
		}
		if len(rows) == 0 {
			writeError(w, http.StatusBadGateway, "marketplace_error", "Marketplace tidak menjawab. Coba lagi sebentar lagi.", true)
			return
		}
		// Ada data lama di database: tampilkan itu daripada halaman gagal.
	}
	// Kasus checking masuk antrean analisis (idempoten); ANALYZE_ONLY dihormati di dalamnya.
	if s.Analyzer != nil {
		s.Analyzer.Enqueue(ctx, sess.Shop.ID)
	}
	cases := make([]caseSummary, 0, len(rows))
	for _, c := range rows {
		cases = append(cases, newCaseSummary(c))
	}
	writeJSON(w, http.StatusOK, map[string][]caseSummary{"cases": cases})
}

// caseThumb menyajikan gambar kasus yang disimpan di marketplace. URL hanya diikuti bila hostnya sama dengan
// MARKETPLACE_BASE_URL, dan responsnya dikunci (nosniff + CSP sandbox) karena SVG dari luar bisa memuat skrip.
func (s *server) caseThumb(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	t, err := store.New(s.Pool).GetCaseThumbURL(r.Context(), store.GetCaseThumbURLParams{ShopID: sess.Shop.ID, ID: r.PathValue("id")})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !t.Valid) {
		writeError(w, http.StatusNotFound, "not_found", "Gambar tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca thumb", err)
		return
	}
	// URL relatif di database disambungkan ke MARKETPLACE_BASE_URL; URL absolut dengan host lain tetap ditolak.
	resolved, ok := platform.ResolveMediaURL(s.MarketplaceBaseURL, t.String)
	u, err := url.Parse(resolved)
	base, berr := url.Parse(s.MarketplaceBaseURL)
	if berr != nil || !ok || err != nil || !strings.EqualFold(u.Host, base.Host) || (u.Scheme != "http" && u.Scheme != "https") {
		s.Log.Warn("thumb ditolak: host bukan marketplace", "url", t.String)
		writeError(w, http.StatusNotFound, "not_found", "Gambar tidak ditemukan.", false)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
	if err != nil {
		s.serverError(w, "siapkan thumb", err)
		return
	}
	resp, err := s.HTTP.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "marketplace_error", "Gambar tidak bisa diambil.", true)
		return
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(ct, "image/") {
		writeError(w, http.StatusBadGateway, "marketplace_error", "Gambar tidak bisa diambil.", false)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Cache-Control", "private, max-age=300")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 2<<20))
}

// --- detail kasus (GET /api/cases/{id}) ---

// caseDetail adalah CaseDetail di docs/API.md. Bagian yang belum dianalisis dikembalikan dalam bentuk yang
// dikontrakkan: null untuk objek, [] untuk daftar — tidak dikarang.
type caseDetail struct {
	caseSummary
	Revision         int32           `json:"revision"`
	Buyer            buyer           `json:"buyer"`
	Comparison       json.RawMessage `json:"comparison"` // null selama belum dianalisis
	Evidence         json.RawMessage `json:"evidence"`
	Verdict          json.RawMessage `json:"verdict"` // null selama checking/check_failed
	Options          json.RawMessage `json:"options"`
	Findings         json.RawMessage `json:"findings"`
	Ask              json.RawMessage `json:"ask,omitempty"`
	BuyerThread      json.RawMessage `json:"buyer_thread"`
	BuyerReplyStatus string          `json:"buyer_reply_status"`
	Steps            json.RawMessage `json:"steps"`
	History          json.RawMessage `json:"history"`
	Offer            json.RawMessage `json:"offer"`
	Appeal           json.RawMessage `json:"appeal"`
	CheckError       *string         `json:"check_error,omitempty"`
	CheckStep        string          `json:"check_step,omitempty"`
	CheckStartedAt   *string         `json:"check_started_at,omitempty"`
}

type buyer struct {
	Masked string `json:"masked"`
}

type caseStep struct {
	Label  string `json:"label"`
	Tool   string `json:"tool"`
	Status string `json:"status"`
	Ms     *int32 `json:"ms"`
}

// analysisJSON memetakan kolom jsonb analysis; terisi mulai slice 3 (agen).
type analysisJSON struct {
	Comparison       json.RawMessage `json:"comparison"`
	Evidence         json.RawMessage `json:"evidence"`
	Verdict          json.RawMessage `json:"verdict"`
	Options          json.RawMessage `json:"options"`
	Findings         json.RawMessage `json:"findings"`
	Ask              json.RawMessage `json:"ask"`
	ModelObservation struct {
		ClaimStatus       string `json:"claim_status"`
		MissingEvidence   string `json:"missing_evidence"`
		SuggestedQuestion string `json:"suggested_question"`
	} `json:"model_observation"`
}

func detailSummary(c store.Case, analysisStale bool) caseSummary {
	out := newCaseSummary(store.ListCasesRow{
		ID: c.ID, ReturnSn: c.ReturnSn, OrderSn: c.OrderSn, Title: c.Title, Reason: c.Reason, Status: c.Status,
		ItemName: c.ItemName, ItemPrice: c.ItemPrice, ThumbUrl: c.ThumbUrl, DeadlineAt: c.DeadlineAt,
		Suggestion: c.Suggestion, Outcome: c.Outcome, QuotaBlocked: c.QuotaBlocked,
	})
	out.AnalysisStale = analysisStale
	if analysisStale {
		out.Suggestion = json.RawMessage("null")
	}
	return out
}

func newCaseDetail(c store.Case, steps []store.GetCaseStepsRow, analysisStale bool, appPacking *store.PackingVideo) caseDetail {
	d := caseDetail{
		caseSummary:      detailSummary(c, analysisStale),
		Revision:         c.Revision,
		Buyer:            buyer{Masked: c.BuyerMasked},
		Verdict:          json.RawMessage("null"),
		Options:          json.RawMessage("[]"),
		Findings:         json.RawMessage("[]"),
		BuyerThread:      c.BuyerThread,
		BuyerReplyStatus: c.BuyerReplyStatus,
		History:          c.History,
		Offer:            c.Offer,
		Appeal:           c.Appeal,
	}
	if c.CheckError.Valid {
		ce := c.CheckError.String
		d.CheckError = &ce
	}
	if len(d.BuyerThread) == 0 || string(d.BuyerThread) == "null" {
		d.BuyerThread = json.RawMessage("[]")
	}
	if d.BuyerReplyStatus == "" {
		d.BuyerReplyStatus = "none"
	}
	if len(c.Analysis) > 0 && string(c.Analysis) != "null" {
		var a analysisJSON
		if err := json.Unmarshal(c.Analysis, &a); err == nil {
			d.Comparison, d.Evidence = a.Comparison, a.Evidence
			if a.Verdict != nil {
				d.Verdict = a.Verdict
				var verdict struct {
					Confidence string `json:"confidence"`
				}
				if json.Unmarshal(a.Verdict, &verdict) == nil && verdict.Confidence == "low" {
					d.Suggestion = json.RawMessage("null")
				}
			}
			if a.Options != nil {
				d.Options = a.Options
			}
			if a.Findings != nil {
				d.Findings = a.Findings
			}
			var ask struct {
				DraftQuestion string `json:"draft_question"`
			}
			askValid := json.Unmarshal(a.Ask, &ask) == nil && strings.TrimSpace(ask.DraftQuestion) != ""
			if askValid && a.ModelObservation.ClaimStatus == "unverifiable_from_video" &&
				strings.TrimSpace(a.ModelObservation.MissingEvidence) != "" && strings.TrimSpace(a.ModelObservation.SuggestedQuestion) != "" &&
				c.Status == "needs_decision" && d.BuyerReplyStatus == "none" &&
				(len(d.BuyerThread) == 0 || string(d.BuyerThread) == "[]") && !analysisStale {
				d.Ask = a.Ask
			}
		}
	}
	if c.Status != "needs_decision" || d.BuyerReplyStatus != "none" || analysisStale {
		d.Ask = nil
	}
	if c.Status != "needs_decision" {
		d.Suggestion = json.RawMessage("null")
		var options []map[string]any
		if json.Unmarshal(d.Options, &options) == nil {
			for _, option := range options {
				option["recommended"] = false
			}
			d.Options, _ = json.Marshal(options)
		}
	}
	if d.Evidence == nil {
		d.Evidence = evidenceFromBuyer(c, appPacking)
	}
	raw := json.RawMessage("[]")
	if len(steps) > 0 {
		out := make([]caseStep, 0, len(steps))
		for _, st := range steps {
			cs := caseStep{Label: st.Label, Tool: st.Tool, Status: st.Status}
			if st.Ms.Valid {
				v := st.Ms.Int32
				cs.Ms = &v
			}
			out = append(out, cs)
		}
		raw, _ = json.Marshal(out)
	}
	d.Steps = raw
	return d
}

func validAnalysis(c store.Case) bool {
	if len(c.Analysis) == 0 || string(c.Analysis) == "null" {
		return false
	}
	var a analysisJSON
	if err := json.Unmarshal(c.Analysis, &a); err != nil || len(a.Options) == 0 || len(a.Verdict) == 0 || string(a.Verdict) == "null" {
		return false
	}
	if len(c.Suggestion) == 0 || string(c.Suggestion) == "null" {
		var verdict struct {
			Confidence string `json:"confidence"`
		}
		if json.Unmarshal(a.Verdict, &verdict) != nil || verdict.Confidence != "low" {
			return false
		}
	}
	return true
}

type evidenceFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// evidenceFromBuyer membangun blok evidence saat analisis belum ada dari daftar bukti marketplace;
// evidence.seller tetap null hanya bila kasus memang belum punya video packing.
func evidenceFromBuyer(c store.Case, appPacking *store.PackingVideo) json.RawMessage {
	var files []evidenceFile
	_ = json.Unmarshal(c.Evidence, &files)
	ev := map[string]any{"buyer": nil, "seller": nil, "frames": []any{}, "note": ""}
	var chosen, packing *evidenceFile
	for i := range files {
		if isPackingUpload(files[i].Name) {
			if files[i].Type == "video" && packing == nil {
				packing = &files[i]
			}
			continue
		}
		if files[i].Type == "image" {
			chosen = &files[i]
			break
		}
		if chosen == nil && files[i].Type == "video" {
			chosen = &files[i]
		}
	}
	if chosen != nil {
		caption, sub := "", ""
		if rest, ok := strings.CutPrefix(c.Title, "Pembeli bilang "); ok {
			caption = "Kata pembeli: " + rest
		}
		if c.Status == "checking" || c.Status == "not_checked" {
			sub = "Belum dicocokkan"
		}
		label, meta := "Foto dari pembeli", fmt.Sprintf("foto 1 dari %d", len(files))
		if chosen.Type == "video" {
			label, meta = "Video unboxing pembeli", "video unboxing"
		}
		block := map[string]any{
			"label": label, "meta": meta,
			"media":   "/api/cases/" + c.ID + "/media/" + url.PathEscape(chosen.Name),
			"caption": caption, "sub": sub, "referenced": false,
		}
		if chosen.Type == "video" {
			block["kind"] = "buyer"
		}
		ev["buyer"] = block
	}
	if appPacking != nil || packing != nil {
		sub := ""
		if c.Status == "checking" || c.Status == "not_checked" {
			sub = "Belum dicocokkan"
		}
		name := packingFilename
		if appPacking == nil {
			name = packing.Name
		}
		ev["seller"] = map[string]any{
			"label": "Video packing kamu", "meta": "video packing", "kind": "seller",
			"media":   fmt.Sprintf("/api/cases/%s/media/%s", c.ID, url.PathEscape(name)),
			"caption": "Kondisi paket sebelum dikirim", "sub": sub, "referenced": false,
		}
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}

func isPackingUpload(name string) bool {
	return name == "packing.mp4" || name == "packing.mov" || strings.HasPrefix(name, "packing-")
}

func (s *server) getCase(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	// Hanya DB: halaman kasus polling tiap beberapa detik, jadi tidak boleh memanggil marketplace.
	// Data segar datang dari sinkron antrean, penjadwal latar, dan sinkron setelah aksi penjual.
	ctx := r.Context()
	c, err := store.New(s.Pool).GetCase(ctx, store.GetCaseParams{ShopID: sess.Shop.ID, ID: r.PathValue("id")})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Kasus tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	if s.Analyzer != nil {
		s.Analyzer.Enqueue(ctx, sess.Shop.ID)
	}
	steps, err := store.New(s.Pool).GetCaseSteps(ctx, store.GetCaseStepsParams{ShopID: sess.Shop.ID, CaseID: c.ID})
	if err != nil {
		s.serverError(w, "baca langkah kasus", err)
		return
	}
	analysisStale := false
	if versions, versionsErr := store.New(s.Pool).GetAnalysisVersions(ctx, store.GetAnalysisVersionsParams{ShopID: sess.Shop.ID, CaseID: c.ID}); versionsErr == nil {
		analysisStale = c.Status == "needs_decision" && isStaleAnalysis(versions.RulesVersion, versions.PromptVersion)
	} else if !errors.Is(versionsErr, pgx.ErrNoRows) {
		s.serverError(w, "baca versi analisis", versionsErr)
		return
	}
	var appPacking *store.PackingVideo
	if packing, packingErr := store.New(s.Pool).GetPackingVideo(ctx, sess.Shop.ID, c.OrderSn); packingErr == nil {
		appPacking = &packing
	} else if !errors.Is(packingErr, pgx.ErrNoRows) {
		s.serverError(w, "baca video packing", packingErr)
		return
	}
	d := newCaseDetail(c, steps, analysisStale, appPacking)
	if run, runErr := store.New(s.Pool).GetRun(ctx, store.GetRunParams{ShopID: sess.Shop.ID, CaseID: c.ID}); runErr == nil {
		d.CheckState, d.CheckStep = run.CheckState, run.CheckStep
		if run.StartedAt != nil {
			v := run.StartedAt.UTC().Format(time.RFC3339)
			d.CheckStartedAt = &v
		}
		if run.NextAt != nil {
			v := run.NextAt.UTC().Format(time.RFC3339)
			d.CheckRetryAt = &v
		}
	}
	writeJSON(w, http.StatusOK, d)
}

// --- media bukti (GET /api/cases/{id}/media/{nama}) ---

// maxEvidenceMedia membatasi berkas bukti yang diteruskan; sama dengan batas unggah video di docs/API.md.
const maxEvidenceMedia = 100 << 20

// mediaContentTypes: Content-Type diputuskan dari akhiran nama berkas lewat daftar ini,
// bukan diteruskan dari marketplace.
var mediaContentTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".svg":  "image/svg+xml",
	".mp4":  "video/mp4",
	".mov":  "video/quicktime",
}

// safeEvidenceName hanya mengizinkan nama berkas sederhana; jalur, path absolut, dan URL ditolak.
// Gerbang utamanya tetap kecocokan nama dengan daftar bukti di database.
func safeEvidenceName(name string) bool {
	if name == "" || len(name) > 200 {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
		default:
			return false
		}
	}
	return !strings.HasPrefix(name, ".") && !strings.Contains(name, "..")
}

func hasEvidenceName(files []evidenceFile, name string) bool {
	for _, f := range files {
		if f.Name == name {
			return true
		}
	}
	return false
}

func (s *server) caseMedia(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	ctx := r.Context()
	name := r.PathValue("name")
	if !safeEvidenceName(name) {
		writeError(w, http.StatusNotFound, "not_found", "Berkas tidak ditemukan.", false)
		return
	}
	q := store.New(s.Pool)
	c, err := q.GetCase(ctx, store.GetCaseParams{ShopID: sess.Shop.ID, ID: r.PathValue("id")})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Berkas tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	if name == packingFilename {
		if packing, packingErr := q.GetPackingVideo(ctx, sess.Shop.ID, c.OrderSn); packingErr == nil {
			s.servePackingVideo(w, r, packing)
			return
		} else if !errors.Is(packingErr, pgx.ErrNoRows) {
			s.serverError(w, "baca video packing", packingErr)
			return
		}
	}
	var files []evidenceFile
	if json.Unmarshal(c.Evidence, &files) != nil || !hasEvidenceName(files, name) {
		// nama bukan bukti kasus ini (termasuk kasus toko lain: tidak terlihat sejak kueri per toko)
		writeError(w, http.StatusNotFound, "not_found", "Berkas tidak ditemukan.", false)
		return
	}
	ct, ok := mediaContentTypes[strings.ToLower(path.Ext(name))]
	if !ok {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media", "Jenis berkas tidak didukung.", false)
		return
	}
	// Legacy direct uploads remain readable; marketplace-created demo returns go through the mock.
	if strings.HasPrefix(c.ReturnSn, "DEMO-") && !strings.HasPrefix(c.ReturnSn, "DEMO-MOCK-") {
		f, err := os.Open(path.Join(s.MediaDir, "uploads", c.ID, name))
		if err != nil {
			writeError(w, http.StatusNotFound, "not_found", "Berkas tidak ditemukan.", false)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			s.serverError(w, "baca berkas", err)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "private")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, name, info.ModTime(), f)
		return
	}
	shop, err := q.GetShop(ctx, sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca toko", err)
		return
	}
	// Aplikasi mengambil berkas dari marketplace sendiri (return_sn + nama), tidak pernah memakai URL dari klien.
	marketplaceClient := s.ReturnsFor(shop.MarketplaceShopID.String)
	var file *returns.EvidenceBody
	if ranged, ok := marketplaceClient.(returns.EvidenceRangeClient); ok {
		file, err = ranged.GetEvidenceFileRange(ctx, c.ReturnSn, name, r.Header.Get("Range"))
	} else {
		file, err = marketplaceClient.GetEvidenceFile(ctx, c.ReturnSn, name)
	}
	if err != nil {
		var marketplaceErr *marketplace.Error
		if errors.As(err, &marketplaceErr) && marketplaceErr.Status == http.StatusNotFound {
			writeError(w, http.StatusNotFound, "not_found", "Berkas tidak ditemukan.", false)
			return
		}
		if errors.As(err, &marketplaceErr) && marketplaceErr.Status == http.StatusRequestedRangeNotSatisfiable {
			if cr := marketplaceErr.Header.Get("Content-Range"); cr != "" {
				w.Header().Set("Content-Range", cr)
			}
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		s.Log.Warn("bukti tidak bisa diambil dari marketplace", "case", c.ID, "name", name, "err", err)
		writeError(w, http.StatusBadGateway, "marketplace_error", "Berkas bukti tidak bisa diambil.", true)
		return
	}
	defer file.Body.Close()
	// Ukuran total dari Content-Range/Content-Length diputuskan sebelum satu byte diteruskan.
	if total := evidenceTotalSize(file); total > maxEvidenceMedia {
		s.Log.Warn("bukti melewati batas ukuran", "case", c.ID, "name", name, "size", total)
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "Berkas bukti terlalu besar.", false)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Cache-Control", "private")
	h.Set("X-Content-Type-Options", "nosniff")
	// SVG dari luar bisa memuat skrip; kunci seperti thumb.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	for _, key := range []string{"Content-Range", "Content-Length", "Accept-Ranges"} {
		if value := file.Header.Get(key); value != "" {
			h.Set(key, value)
		}
	}
	if h.Get("Content-Length") == "" && file.Size >= 0 {
		h.Set("Content-Length", strconv.FormatInt(file.Size, 10))
	}
	status := file.StatusCode
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	// Isi disalurkan langsung (streaming), tidak ditampung di memori. Bila marketplace tidak memberi
	// (atau berbohong tentang) Content-Length, aliran diputus begitu batas terlampaui: status 200 sudah
	// terkirim, jadi tidak bisa diganti 413 — klien menerima isi terpotong, tidak pernah isi utuh.
	n, err := io.Copy(w, io.LimitReader(file.Body, maxEvidenceMedia+1))
	if err != nil {
		if clientDisconnected(r, err) {
			s.Log.Debug("klien memutus aliran bukti", "case", c.ID, "name", name)
		} else {
			s.Log.Warn("aliran bukti terputus", "case", c.ID, "name", name, "err", err)
		}
	}
	if n > maxEvidenceMedia {
		s.Log.Warn("bukti melewati batas ukuran di tengah aliran, aliran diputus", "case", c.ID, "name", name)
	}
}

func (s *server) servePackingVideo(w http.ResponseWriter, r *http.Request, packing store.PackingVideo) {
	if !safePackingStoragePath(packing.StoragePath) {
		writeError(w, http.StatusNotFound, "not_found", "Berkas tidak ditemukan.", false)
		return
	}
	f, err := os.Open(filepath.Join(s.MediaDir, filepath.FromSlash(packing.StoragePath)))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "not_found", "Berkas tidak ditemukan.", false)
			return
		}
		s.serverError(w, "baca video packing", err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.serverError(w, "baca video packing", err)
		return
	}
	ct := mediaContentTypes[strings.ToLower(path.Ext(packing.StoragePath))]
	if ct == "" {
		ct = mediaContentTypes[".mp4"]
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, packingFilename, info.ModTime(), f)
}

func safePackingStoragePath(storagePath string) bool {
	clean := path.Clean(storagePath)
	return storagePath != "" && !path.IsAbs(storagePath) && clean == storagePath && clean != "." && !strings.HasPrefix(clean, "../")
}

func clientDisconnected(r *http.Request, err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(r.Context().Err(), context.Canceled) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET)
}

func evidenceTotalSize(file *returns.EvidenceBody) int64 {
	if file == nil {
		return -1
	}
	if contentRange := file.Header.Get("Content-Range"); contentRange != "" {
		if _, total, ok := strings.Cut(contentRange, "/"); ok && total != "*" {
			if n, err := strconv.ParseInt(total, 10, 64); err == nil && n >= 0 {
				return n
			}
		}
	}
	return file.Size
}

// caseFrame menyajikan frame JPEG turunan yang dibuat server dari video bukti. Akses tetap dibatasi
// pada pemilik kasus; nama aman dan folder per kasus mencegah pembacaan berkas media lain.
func (s *server) caseFrame(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	name := r.PathValue("name")
	if !safeEvidenceName(name) || strings.ToLower(path.Ext(name)) != ".jpg" {
		writeError(w, http.StatusNotFound, "not_found", "Frame tidak ditemukan.", false)
		return
	}
	c, err := store.New(s.Pool).GetCase(r.Context(), store.GetCaseParams{ShopID: sess.Shop.ID, ID: r.PathValue("id")})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Frame tidak ditemukan.", false)
		return
	}
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	f, err := os.Open(path.Join(s.MediaDir, "frames", c.ID, name))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "Frame tidak ditemukan.", false)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.serverError(w, "baca frame", err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, info.ModTime(), f)
}
