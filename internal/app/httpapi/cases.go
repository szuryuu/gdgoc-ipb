package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"returjaga/internal/app/auth"
	"returjaga/internal/app/store"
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
	Thumb      *string         `json:"thumb"`
	Status     string          `json:"status"`
	DeadlineAt *string         `json:"deadline_at"`
	Suggestion json.RawMessage `json:"suggestion"` // null selama belum dianalisis
	Outcome    json.RawMessage `json:"outcome"`
}

func newCaseSummary(c store.ListCasesRow) caseSummary {
	out := caseSummary{
		ID: c.ID, ReturnSN: c.ReturnSn, OrderSN: c.OrderSn, Title: c.Title, Reason: c.Reason, Status: c.Status,
		Suggestion: c.Suggestion, Outcome: c.Outcome,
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
	return out
}

func (s *server) listCases(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	ctx := r.Context()
	syncErr := s.syncer.Sync(ctx, sess.Shop.ID)
	rows, err := store.New(s.Pool).ListCases(ctx, sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca kasus", err)
		return
	}
	if syncErr != nil {
		s.Log.Warn("sinkron dari marketplace gagal", "err", syncErr)
		if len(rows) == 0 {
			writeError(w, http.StatusBadGateway, "marketplace_error", "Marketplace tidak menjawab. Coba lagi sebentar lagi.", true)
			return
		}
		// Ada data lama di database: tampilkan itu daripada halaman gagal.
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
	u, err := url.Parse(t.String)
	base, berr := url.Parse(s.MarketplaceBaseURL)
	if err != nil || berr != nil || !strings.EqualFold(u.Host, base.Host) || (u.Scheme != "http" && u.Scheme != "https") {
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
