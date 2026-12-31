package httpapi_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/brand"
	"saksiretur/internal/mock/api"
	"saksiretur/internal/mock/state"
	"saksiretur/internal/testdb"
	"saksiretur/seed"
	"saksiretur/web"
)

const (
	partner = "1000001"
	key     = "kunci-uji"
)

type env struct {
	h     http.Handler
	pool  *pgxpool.Pool
	mock  *httptest.Server
	media string // MediaDir aplikasi (frame/PDF lokal)
}

// mockServer menjalankan marketplace tiruan; data nil = seed bawaan (seed/cases.json).
func mockServer(t *testing.T, data []byte) *httptest.Server {
	t.Helper()
	if data == nil {
		var err error
		if data, err = seed.FS.ReadFile("cases.json"); err != nil {
			t.Fatal(err)
		}
	}
	st, err := state.Load(data, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	media, _ := fs.Sub(seed.FS, "media")
	// DemoMode aktif: endpoint demo (mis. set_dispute_result) tersedia untuk toko demo.
	srv := httptest.NewServer(api.New(api.Config{PartnerID: partner, PartnerKey: key, Store: st, Media: media, DemoMode: true}))
	t.Cleanup(srv.Close)
	return srv
}

func newEnv(t *testing.T, mode string) *env { return newEnvSeed(t, mode, nil) }

func newEnvSeed(t *testing.T, mode string, seedJSON []byte) *env {
	t.Helper()
	pool := testdb.New(t)
	m := mockServer(t, seedJSON)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS,
		Pool:   pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		MarketplaceBaseURL:   m.URL,
		MarketplaceShopID:    "2000001",
		WebAPIMode:           mode,
		SessionSecret:        "rahasia-uji",
		InternalIngressToken: "test-ingress-token",
	})
	if err != nil {
		t.Fatal(err)
	}
	return &env{h: h, pool: pool, mock: m}
}

// do mengirim request; mutating=true menambah header X-Requested-With seperti yang dikirim web/js/api-http.js.
func (e *env) do(method, path string, cookies []*http.Cookie, xhr bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if xhr {
		req.Header.Set("X-Requested-With", "saksiretur")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) login(t *testing.T) []*http.Cookie {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/session/demo", nil, true)
	if rec.Code != 200 {
		t.Fatalf("masuk demo: %d %s", rec.Code, rec.Body)
	}
	return rec.Result().Cookies()
}

// shopID mengembalikan ID toko dari sesi yang sedang aktif.
func (e *env) shopID(t *testing.T, cookies []*http.Cookie) string {
	t.Helper()
	rec := e.do(http.MethodGet, "/api/session", cookies, false)
	if rec.Code != 200 {
		t.Fatalf("ambil sesi: %d %s", rec.Code, rec.Body)
	}
	body := decode(t, rec)
	shop, ok := body["shop"].(map[string]any)
	if !ok {
		t.Fatalf("tidak ada field shop di sesi: %v", body)
	}
	id, _ := shop["id"].(string)
	return id
}

// --- pemeriksa bentuk JSON: nama field dan tipe harus persis seperti docs/API.md ---

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("bukan JSON objek: %v\n%s", err, rec.Body)
	}
	return m
}

// kind: string, number, integer, bool, object, array, null; boleh digabung dengan "|", mis. "string|null".
func kindOf(v any) []string {
	switch x := v.(type) {
	case nil:
		return []string{"null"}
	case string:
		return []string{"string"}
	case bool:
		return []string{"bool"}
	case float64:
		if x == float64(int64(x)) {
			return []string{"integer", "number"}
		}
		return []string{"number"}
	case []any:
		return []string{"array"}
	case map[string]any:
		return []string{"object"}
	}
	return []string{"?"}
}

func shape(t *testing.T, path string, got map[string]any, want map[string]string) {
	t.Helper()
	var gotKeys, wantKeys []string
	for k := range got {
		gotKeys = append(gotKeys, k)
	}
	for k := range want {
		wantKeys = append(wantKeys, k)
	}
	sort.Strings(gotKeys)
	sort.Strings(wantKeys)
	if strings.Join(gotKeys, ",") != strings.Join(wantKeys, ",") {
		t.Errorf("%s: field = [%s], kontrak = [%s]", path, strings.Join(gotKeys, " "), strings.Join(wantKeys, " "))
		return
	}
	for k, spec := range want {
		ok := false
		for _, have := range kindOf(got[k]) {
			for _, w := range strings.Split(spec, "|") {
				if have == w {
					ok = true
				}
			}
		}
		if !ok {
			t.Errorf("%s.%s: tipe %v (nilai %v), kontrak %q", path, k, kindOf(got[k]), got[k], spec)
		}
	}
}

func errorShape(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (%s)", rec.Code, status, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
	body := decode(t, rec)
	shape(t, "", body, map[string]string{"error": "object"})
	e := body["error"].(map[string]any)
	shape(t, "error", e, map[string]string{"code": "string", "message": "string", "retryable": "bool"})
	if e["code"] != code || e["message"] == "" {
		t.Errorf("error = %v, want code %q dan pesan terisi", e, code)
	}
}

// --- tes ---

func TestHealthz(t *testing.T) {
	e := newEnv(t, "http")
	if rec := e.do("GET", "/healthz", nil, false); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"ok":true}` {
		t.Fatalf("got %d %q", rec.Code, rec.Body)
	}
}

func TestIndexModeAndStatic(t *testing.T) {
	e := newEnv(t, "http")
	rec := e.do("GET", "/", nil, false)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `<meta name="saksiretur-api" content="http">`) || strings.Contains(body, `content="fixture"`) {
		t.Fatalf("mode http: meta tidak diganti (%d)", rec.Code)
	}
	if !strings.Contains(body, "<title>"+brand.ProductName+"</title>") || strings.Contains(body, "fonts.googleapis.com") {
		t.Errorf("index.html tidak sesuai harapan")
	}

	f := newEnv(t, "fixture")
	if !strings.Contains(f.do("GET", "/", nil, false).Body.String(), `content="fixture"`) {
		t.Errorf("mode fixture: meta harus fixture")
	}

	if _, err := httpapi.New(httpapi.Deps{Static: web.FS, WebAPIMode: "https"}); err == nil {
		t.Errorf("mode tak dikenal harus ditolak")
	}

	for path, ctype := range map[string]string{
		"/css/tokens.css":                       "text/css",
		"/css/app.css":                          "text/css",
		"/js/main.js":                           "text/javascript",
		"/fonts/PlusJakartaSans-SemiBold.woff2": "font/woff2",
		"/fonts/JetBrainsMono-Regular.woff2":    "font/woff2",
		"/manifest.webmanifest":                 "application/manifest+json",
	} {
		rec := e.do("GET", path, nil, false)
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), ctype) {
			t.Errorf("%s: %d %q, want 200 %s", path, rec.Code, rec.Header().Get("Content-Type"), ctype)
		}
	}
}

func TestWebUnknownPaths(t *testing.T) {
	h, err := httpapi.New(httpapi.Deps{Static: web.FS, WebAPIMode: "http", SessionSecret: "uji"})
	if err != nil {
		t.Fatal(err)
	}
	do := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	for _, path := range []string{"/kasus/R-01", "/a/b/c"} {
		page := do(path)
		if page.Code != http.StatusNotFound || !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") || !strings.Contains(page.Body.String(), `<meta name="saksiretur-api" content="http">`) {
			t.Fatalf("unknown page %s: status=%d content-type=%q body=%q", path, page.Code, page.Header().Get("Content-Type"), page.Body.String())
		}
	}

	index := do("/").Body.String()
	assetRef := regexp.MustCompile(`(?:src|href)="([^"]+)"`)
	for _, match := range assetRef.FindAllStringSubmatch(index, -1) {
		ref := match[1]
		if strings.HasPrefix(ref, "#") {
			continue
		}
		if !strings.HasPrefix(ref, "/") {
			t.Errorf("asset URL %q harus dimulai dengan /", ref)
		}
	}

	errorShape(t, do("/api/alamat-yang-tidak-ada"), http.StatusNotFound, "not_found")

	asset := do("/css/tidak-ada.css")
	if asset.Code != http.StatusNotFound || strings.Contains(asset.Body.String(), `<meta name="saksiretur-api"`) {
		t.Fatalf("unknown asset: status=%d body=%q", asset.Code, asset.Body.String())
	}
}

// Logo "G" Google di halaman masuk: SVG resmi yang ikut ter-embed di web/ dan disajikan lokal (200), bukan hotlink ke server Google.
// Kalau berkas ini hilang dari web/js atau dari daftar go:embed, tombol masuk kehilangan logonya tanpa ada yang gagal.
func TestGoogleLogoIsServedLocally(t *testing.T) {
	e := newEnv(t, "http")
	rec := e.do("GET", "/js/google-g.js", nil, false)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("/js/google-g.js: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(body, "<svg") || !strings.Contains(body, "<mask") || !strings.Contains(body, "M29.3987 18.1814") {
		t.Errorf("google-g.js tidak memuat SVG logo G")
	}
	svg := body[strings.Index(body, "<svg") : strings.LastIndex(body, "</svg>")+len("</svg>")]
	for _, bad := range []string{"gstatic.com", "googleapis.com", "google.com", "<img", ".png", `href="http`, "url(http"} {
		if strings.Contains(svg, bad) {
			t.Errorf("logo tidak boleh memuat %q (harus SVG lokal, bukan gambar dari luar)", bad)
		}
	}
	login := e.do("GET", "/js/views/login.js", nil, false).Body.String()
	if !strings.Contains(login, "GOOGLE_G") || strings.Contains(login, "gstatic") || strings.Contains(login, ".png") {
		t.Errorf("login.js harus memakai GOOGLE_G lokal")
	}
	// Berkas yang dirujuk mock tidak boleh bergantung pada jaringan: tidak ada URL gambar luar di CSS.
	if css := e.do("GET", "/css/app.css", nil, false).Body.String(); strings.Contains(css, "url(http") {
		t.Errorf("app.css memuat gambar dari luar")
	}
}

func TestSessionUnauthenticated(t *testing.T) {
	e := newEnv(t, "http")
	errorShape(t, e.do("GET", "/api/session", nil, false), 401, "unauthenticated")
	// cookie ngawur tidak dianggap sesi
	errorShape(t, e.do("GET", "/api/session", []*http.Cookie{{Name: "rj_session", Value: "palsu"}}, false), 401, "unauthenticated")
}

// TestCapabilitiesGoogleLogin: tanpa GOOGLE_CLIENT_ID/SECRET, /api/capabilities
// melaporkan google_login=false; halaman masuk memakainya untuk menonaktifkan tombol Google + chip "Segera".
func TestPlansEndpointReturnsCatalogAndUsage(t *testing.T) {
	e := newEnv(t, "http")
	rec := e.do("GET", "/api/plans", nil, false)
	if rec.Code != http.StatusOK {
		t.Fatalf("plans public: %d %s", rec.Code, rec.Body)
	}
	body := decode(t, rec)
	shape(t, "", body, map[string]string{"plans": "array", "capabilities": "object", "current": "null"})
	list := body["plans"].([]any)
	if len(list) != 3 {
		t.Fatalf("paket = %d, mau 3", len(list))
	}
	for _, raw := range list {
		p := raw.(map[string]any)
		expected := map[string]string{"id": "string", "name": "string", "price": "integer", "checks_per_month": "integer", "stores": "integer", "features": "array"}
		if p["id"] == "gratis" {
			expected["history_days"] = "integer"
		} else {
			expected["history_months"] = "integer"
		}
		shape(t, "plan", p, expected)
	}
	cookies := e.login(t)
	rec = e.do("GET", "/api/plans", cookies, false)
	body = decode(t, rec)
	if body["current"] == nil {
		t.Fatal("paket toko yang masuk harus punya current")
	}
	current := body["current"].(map[string]any)
	shape(t, "current", current, map[string]string{"id": "string", "used": "integer", "limit": "integer", "remaining": "integer", "month": "string"})
	if current["id"] != "gratis" || current["limit"] != float64(10) || current["used"] != float64(0) {
		t.Errorf("pemakaian awal: %v", current)
	}
}

func TestAuditHistoryUsesGratisRetention(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	shopID := e.shopID(t, cookies)
	_, err := e.pool.Exec(t.Context(), `
		INSERT INTO audit_entries (id, shop_id, at, case_id, item, action, endpoints, approved_by, result, payload_hash)
		VALUES ($1, $2, $3, 'R-01', 'Botol uji', 'Terima retur', ARRAY['returns.confirm'], 'Dewi', 'sent', 'old'),
		       ($4, $2, $5, 'R-01', 'Botol uji', 'Terima retur', ARRAY['returns.confirm'], 'Dewi', 'sent', 'new')`,
		"old-audit", shopID, time.Now().AddDate(0, 0, -31), "new-audit", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rec := e.do("GET", "/api/audit", cookies, false)
	body := decode(t, rec)
	entries := body["entries"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["id"] != "new-audit" {
		t.Fatalf("riwayat Gratis = %v; entri >30 hari harus hilang", entries)
	}
}

func TestCapabilitiesGoogleLogin(t *testing.T) {
	e := newEnv(t, "http")
	rec := e.do("GET", "/api/capabilities", nil, false)
	if rec.Code != 200 {
		t.Fatalf("capabilities: %d %s", rec.Code, rec.Body)
	}
	body := decode(t, rec)
	if v, ok := body["google_login"].(bool); !ok || v {
		t.Fatalf("google_login wajib false selama OAuth belum ada: %v", body["google_login"])
	}
}

func TestPostNeedsXRequestedWith(t *testing.T) {
	e := newEnv(t, "http")
	errorShape(t, e.do("POST", "/api/session/demo", nil, false), 403, "forbidden")

	req := httptest.NewRequest("POST", "/api/session/demo", nil)
	req.Header.Set("X-Requested-With", "XMLHttpRequest") // nilai lain tidak cukup
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	errorShape(t, rec, 403, "forbidden")
	if len(rec.Result().Cookies()) != 0 {
		t.Errorf("penolakan tidak boleh membuat sesi")
	}

	// rute 501 dan logout juga dijaga; GET tidak butuh header
	errorShape(t, e.do("POST", "/api/shop/connect", nil, false), 403, "forbidden")
	errorShape(t, e.do("POST", "/api/session/logout", nil, false), 403, "forbidden")
	if rec := e.do("POST", "/api/session/demo", nil, true); rec.Code != 200 {
		t.Errorf("dengan header harus lolos: %d", rec.Code)
	}
}

func sessionSpec() (map[string]string, map[string]string, map[string]string, map[string]string) {
	return map[string]string{"user": "object", "shop": "object", "telegram": "object"},
		map[string]string{"name": "string", "email": "string", "initials": "string"},
		map[string]string{"id": "string", "name": "string", "initials": "string", "marketplace": "string", "connected": "bool", "demo": "bool"},
		map[string]string{"connected": "bool"}
}

func checkSession(t *testing.T, body map[string]any) {
	t.Helper()
	top, user, shop, tg := sessionSpec()
	shape(t, "", body, top)
	shape(t, "user", body["user"].(map[string]any), user)
	shape(t, "shop", body["shop"].(map[string]any), shop)
	shape(t, "telegram", body["telegram"].(map[string]any), tg)
}

func TestDemoLoginSessionAndLogout(t *testing.T) {
	e := newEnv(t, "http")
	rec := e.do("POST", "/api/session/demo", nil, true)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	body := decode(t, rec)
	checkSession(t, body)
	shop := body["shop"].(map[string]any)
	shopID := shop["id"].(string)
	if !strings.HasPrefix(shopID, "shop_demo_") || shop["demo"] != true || shop["connected"] != true || shop["name"] != "Rumah Rapi" || shop["marketplace"] != "shopee" {
		t.Errorf("toko demo salah: %v", shop)
	}
	if u := body["user"].(map[string]any); u["name"] != "Dewi Wulandari" || u["initials"] != "DW" {
		t.Errorf("pengguna demo salah: %v", u)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookie = %v", cookies)
	}
	c := cookies[0]
	if c.Name != "rj_session" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge <= 0 || len(c.Value) < 32 {
		t.Errorf("atribut cookie salah: %+v", c)
	}

	// token mentah tidak boleh tersimpan di database
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE token_hash = $1`, c.Value).Scan(&n); err != nil || n != 0 {
		t.Errorf("token mentah ada di database (n=%d, err=%v)", n, err)
	}
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions`).Scan(&n); err != nil || n != 1 {
		t.Errorf("harus ada tepat 1 sesi, ada %d (%v)", n, err)
	}

	got := e.do("GET", "/api/session", cookies, false)
	if got.Code != 200 {
		t.Fatalf("GET /api/session: %d %s", got.Code, got.Body)
	}
	checkSession(t, decode(t, got))

	out := e.do("POST", "/api/session/logout", cookies, true)
	if out.Code != 204 || out.Body.Len() != 0 {
		t.Fatalf("logout: %d %q", out.Code, out.Body)
	}
	if lc := out.Result().Cookies(); len(lc) != 1 || lc[0].MaxAge >= 0 {
		t.Errorf("logout harus mengosongkan cookie: %v", lc)
	}
	errorShape(t, e.do("GET", "/api/session", cookies, false), 401, "unauthenticated")

	// logout tanpa sesi pun 204
	if rec := e.do("POST", "/api/session/logout", nil, true); rec.Code != 204 {
		t.Errorf("logout tanpa sesi: %d", rec.Code)
	}
}

func TestSecureCookieFollowsConfig(t *testing.T) {
	pool := testdb.New(t)
	h, err := httpapi.New(httpapi.Deps{Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", SecureCookies: true})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/session/demo", nil)
	req.Header.Set("X-Requested-With", "saksiretur")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if c := rec.Result().Cookies(); len(c) != 1 || !c[0].Secure {
		t.Errorf("cookie harus Secure bila SecureCookies: %v", c)
	}
}

var rfc3339Z = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`)

func TestListCasesShapeAndContent(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)

	rec := e.do("GET", "/api/cases", cookies, false)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	top := decode(t, rec)
	shape(t, "", top, map[string]string{"cases": "array"})
	list := top["cases"].([]any)
	if len(list) != 8 {
		t.Fatalf("%d kasus, want 8", len(list))
	}

	byID := map[string]map[string]any{}
	for i, raw := range list {
		c := raw.(map[string]any)
		shape(t, "cases["+string(rune('0'+i))+"]", c, map[string]string{
			"id": "string", "return_sn": "string", "order_sn": "string", "title": "string", "reason": "string",
			"item": "object", "thumb": "string|null", "status": "string", "deadline_at": "string|null",
			"suggestion": "object|null", "outcome": "object|null", "quota_blocked": "bool",
		})
		shape(t, "item", c["item"].(map[string]any), map[string]string{"name": "string", "price": "integer"})
		if d, ok := c["deadline_at"].(string); ok && !rfc3339Z.MatchString(d) {
			t.Errorf("deadline_at %q bukan ISO 8601 UTC (detik, akhiran Z)", d)
		}
		switch c["status"] {
		case "not_checked", "checking", "check_failed", "needs_decision", "awaiting_buyer", "waiting_buyer", "appeal_in_progress", "done":
		default:
			t.Errorf("status %q tidak ada di kontrak", c["status"])
		}
		byID[c["id"].(string)] = c
	}
	for _, id := range []string{"R-01", "R-02", "R-03", "R-04", "R-05", "R-06", "R-07", "R-08"} {
		if byID[id] == nil {
			t.Fatalf("nomor tampilan %s tidak ada (padanan fixtures.js)", id)
		}
	}

	r1 := byID["R-01"]
	item := r1["item"].(map[string]any)
	if r1["return_sn"] != "2612110187" || r1["order_sn"] != "261209HC4P7R1D" || r1["title"] != "Pembeli bilang tutup botolnya tidak ada" ||
		r1["reason"] != "Barang tidak lengkap" || item["name"] != "Botol minum 1 L + tutup" || item["price"] != float64(89000) {
		t.Errorf("R-01 tidak sama dengan fixture: %v", r1)
	}
	// belum dianalisis: belum dicek dan tanpa saran
	if r1["status"] != "not_checked" || r1["suggestion"] != nil || r1["outcome"] != nil {
		t.Errorf("R-01 harus not_checked tanpa saran: status=%v suggestion=%v", r1["status"], r1["suggestion"])
	}
	if r1["thumb"] != "/api/cases/R-01/thumb" {
		t.Errorf("thumb = %v", r1["thumb"])
	}
	dl, _ := time.Parse(time.RFC3339, r1["deadline_at"].(string))
	if d := time.Until(dl); d < 300*time.Minute || d > 321*time.Minute {
		t.Errorf("deadline R-01 harus ±320 menit dari sekarang (waktu seed relatif), sisa %v", d)
	}

	r5, r8 := byID["R-05"], byID["R-08"]
	if r5["status"] != "appeal_in_progress" || r5["deadline_at"] != nil {
		t.Errorf("R-05: %v", r5)
	}
	if r8["status"] != "done" || r8["deadline_at"] != nil {
		t.Errorf("R-08: %v", r8)
	}
	out, ok := r8["outcome"].(map[string]any)
	if !ok {
		t.Fatalf("R-08 harus punya outcome: %v", r8)
	}
	shape(t, "outcome", out, map[string]string{"type": "string", "amount": "integer", "at": "string"})
	if out["type"] != "accepted" || out["amount"] != float64(45000) || !rfc3339Z.MatchString(out["at"].(string)) {
		t.Errorf("outcome R-08: %v", out)
	}

	// sinkron ulang tidak menggandakan kasus dan tidak mengubah nomor
	again := decode(t, e.do("GET", "/api/cases", cookies, false))["cases"].([]any)
	if len(again) != 8 {
		t.Fatalf("setelah sinkron ke-2: %d kasus", len(again))
	}
	for _, raw := range again {
		c := raw.(map[string]any)
		if c["return_sn"] != byID[c["id"].(string)]["return_sn"] {
			t.Errorf("nomor %v berpindah retur", c["id"])
		}
	}
}

func TestListCasesNeedsSession(t *testing.T) {
	e := newEnv(t, "http")
	errorShape(t, e.do("GET", "/api/cases", nil, false), 401, "unauthenticated")
}

func TestListCasesMarketplaceDown(t *testing.T) {
	// belum pernah sinkron: 502 marketplace_error yang bisa dicoba lagi
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.mock.Close()
	rec := e.do("GET", "/api/cases", cookies, false)
	errorShape(t, rec, 502, "marketplace_error")
	if decode(t, rec)["error"].(map[string]any)["retryable"] != true {
		t.Errorf("harus retryable")
	}

	// sudah pernah sinkron: data lama tetap tampil. Antrean hanya sinkron bila sinkron terakhir > 30 dtk, jadi jam
	// dimajukan supaya jalur gagal benar-benar dilewati (dihitung dari panggilan daftar retur yang dicoba).
	e2 := newSyncEnv(t)
	c2 := e2.login(t)
	if rec := e2.do("GET", "/api/cases", c2, false); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	e2.mock.Close()
	attempts := func() int64 { return e2.calls.list.Load() }
	base := attempts()

	rec = e2.do("GET", "/api/cases", c2, false)
	if rec.Code != 200 || attempts() != base {
		t.Fatalf("di bawah 30 dtk antrean tidak menyinkron: %d, percobaan %d", rec.Code, attempts()-base)
	}

	e2.advance(31 * time.Second)
	rec = e2.do("GET", "/api/cases", c2, false)
	if attempts() != base+1 {
		t.Fatalf("setelah 30 dtk sinkron harus dicoba (dan gagal): %d percobaan", attempts()-base)
	}
	if rec.Code != 200 || len(decode(t, rec)["cases"].([]any)) != 8 {
		t.Errorf("marketplace mati: harus menyajikan 8 kasus tersimpan: %d %s", rec.Code, rec.Body)
	}

	// marketplace yang masih mati tidak dihujani percobaan di setiap permintaan, tetapi data lama tetap tampil
	rec = e2.do("GET", "/api/cases", c2, false)
	if attempts() != base+1 || rec.Code != 200 || len(decode(t, rec)["cases"].([]any)) != 8 {
		t.Errorf("masa tunggu setelah gagal: %d, percobaan %d, %s", rec.Code, attempts()-base, rec.Body)
	}
	e2.advance(6 * time.Second)
	rec = e2.do("GET", "/api/cases", c2, false)
	if attempts() != base+2 || rec.Code != 200 || len(decode(t, rec)["cases"].([]any)) != 8 {
		t.Errorf("setelah masa tunggu dicoba lagi: %d, percobaan %d, %s", rec.Code, attempts()-base, rec.Body)
	}
}

func TestNotImplementedRoutes(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	// connect dan approvals/history sudah diimplementasikan; dihapus dari daftar 501.
	routes := []string{
		"POST /api/telegram/link", "GET /api/telegram/status",
	}
	for _, r := range routes {
		method, path, _ := strings.Cut(r, " ")
		t.Run(r, func(t *testing.T) {
			errorShape(t, e.do(method, path, cookies, true), 501, "not_implemented")
			errorShape(t, e.do(method, path, nil, true), 401, "unauthenticated")
		})
	}
	errorShape(t, e.do("GET", "/api/tidak-ada", cookies, false), 404, "not_found")
}

func TestShopConnectMock(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)

	errorShape(t, e.do("POST", "/api/shop/connect", nil, true), 401, "unauthenticated")

	if rec := e.do("POST", "/api/shop/disconnect", cookies, true); rec.Code != 204 {
		t.Fatalf("putus koneksi: %d %s", rec.Code, rec.Body)
	}
	connected := func() any {
		body := decode(t, e.do("GET", "/api/session", cookies, false))
		return body["shop"].(map[string]any)["connected"]
	}
	if got := connected(); got != false {
		t.Errorf("setelah putus koneksi connected = %v, mau false", got)
	}

	rec := e.do("POST", "/api/shop/connect", cookies, true)
	if rec.Code != 200 {
		t.Fatalf("hubungkan toko: %d %s", rec.Code, rec.Body)
	}
	body := decode(t, rec)
	shape(t, "", body, map[string]string{"authorize_url": "string"})
	if body["authorize_url"] != "#/hubungkan?status=ok" {
		t.Errorf("authorize_url = %v, mau tujuan di dalam aplikasi", body["authorize_url"])
	}
	if got := connected(); got != true {
		t.Errorf("setelah hubungkan connected = %v, mau true", got)
	}
}

// Rute yang dibuat slice 3a: trace dan peristiwa sudah ada, recheck hanya untuk toko demo.
func TestTraceEventsAndRecheckRoutes(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false) // sinkron: kasus dibuat

	tr := decode(t, e.do("GET", "/api/cases/R-01/trace", cookies, false))
	shape(t, "", tr, map[string]string{"case_id": "string", "steps": "array"})
	if tr["case_id"] != "R-01" {
		t.Errorf("case_id = %v", tr["case_id"])
	}

	// Rute SSE harus menjawab 200 dengan Content-Type event-stream (bukan 501 lagi).
	req := httptest.NewRequest("GET", "/api/cases/R-01/events", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	// Tanpa membaca aliran, cukup periksa handler tidak menolak: pakai recorder + context cancel.
	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { e.h.ServeHTTP(rec, req); close(done) }()
	select {
	case <-done:
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream") {
			t.Errorf("events: %d %q", rec.Code, rec.Header().Get("Content-Type"))
		}
	case <-time.After(2 * time.Second):
		cancel() // kasus masih checking: aliran memang terbuka; menutupnya membuktikan 200 + streaming
		<-done
		if rec.Code != 200 {
			t.Errorf("events: %d, mau 200 streaming", rec.Code)
		}
	}

	// Recheck tanpa pemeriksa (env test ini): 501, bukan crash. Jalur 202 diuji di events_test.go.
	rc := e.do("POST", "/api/cases/R-01/recheck", cookies, true)
	if rc.Code != 501 {
		t.Errorf("recheck tanpa pemeriksa: %d, mau 501", rc.Code)
	}
}

func TestGoogleStartNotImplemented(t *testing.T) {
	e := newEnv(t, "http")
	// Tanpa konfigurasi OAuth Google: 501 kontrak, sama dengan rute belum-ada lain (google_login=false).
	errorShape(t, e.do("GET", "/auth/google/start", e.login(t), false), 501, "not_implemented")
}

func TestCaseThumb(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false) // sinkron

	rec := e.do("GET", "/api/cases/R-01/thumb", cookies, false)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(rec.Body.String(), "<svg") {
		t.Fatalf("%d %q %.40q", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("header pengaman thumb kurang: %v", rec.Header())
	}
	errorShape(t, e.do("GET", "/api/cases/R-01/thumb", nil, false), 401, "unauthenticated")
	errorShape(t, e.do("GET", "/api/cases/R-99/thumb", cookies, false), 404, "not_found")

	// URL di database yang menunjuk host lain tidak boleh diikuti (SSRF)
	if _, err := e.pool.Exec(context.Background(), `UPDATE cases SET thumb_url = 'http://169.254.169.254/latest/meta-data' WHERE id = 'R-01'`); err != nil {
		t.Fatal(err)
	}
	errorShape(t, e.do("GET", "/api/cases/R-01/thumb", cookies, false), 404, "not_found")
}

// URL thumb di database disambungkan ke MARKETPLACE_BASE_URL (path relatif maupun absolut);
// URL dengan host asing tetap ditolak tanpa diikuti.
func TestCaseThumbResolvesAgainstMarketplaceBase(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false) // sinkron
	shopID := e.shopID(t, cookies)

	base := e.mock.URL // marketplace tiruan tempat /media/bottle.svg disajikan
	for _, tc := range []struct {
		name, thumb string
		want        int
	}{
		{"path absolut relatif disambung", "/media/bottle.svg", 200},
		{"URL absolut ke marketplace dibiarkan", base + "/media/bottle.svg", 200},
		{"path relatif tanpa garis miring disambung", "media/bottle.svg", 200},
		{"host asing ditolak", "http://169.254.169.254/latest/meta-data", 404},
		{"host berbeda ditolak", "http://evil.invalid/media/bottle.svg", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := e.pool.Exec(context.Background(), `UPDATE cases SET thumb_url = $1 WHERE shop_id = $2 AND id = 'R-01'`, tc.thumb, shopID); err != nil {
				t.Fatal(err)
			}
			rec := e.do("GET", "/api/cases/R-01/thumb", cookies, false)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

// Retur tanpa gambar di marketplace: thumb harus null (bukan string kosong), dan rutenya 404.
func TestThumbIsNullWithoutImage(t *testing.T) {
	e := newEnvSeed(t, "http", []byte(`[{"return_sn":"1","order_sn":"O1","reason":"ITEM_DAMAGED","text_reason":"LED mati","status":"REQUESTED",
		"buyer_username":"ab","refund_amount":5000,"image":"","item":{"name":"Lampu","price":5000,"qty":1},"created_min_ago":10,"due_in_min":60}]`))
	cookies := e.login(t)
	list := decode(t, e.do("GET", "/api/cases", cookies, false))["cases"].([]any)
	if len(list) != 1 {
		t.Fatalf("%d kasus", len(list))
	}
	c := list[0].(map[string]any)
	if v, present := c["thumb"]; !present || v != nil {
		t.Errorf("thumb = %#v, want null", v)
	}
	// aturan judul: singkatan di awal tidak diturunkan hurufnya; nama pendek disamarkan aman
	if c["title"] != "Pembeli bilang LED mati" {
		t.Errorf("title = %v", c["title"])
	}
	errorShape(t, e.do("GET", "/api/cases/R-01/thumb", cookies, false), 404, "not_found")
}

// Marketplace yang mengalihkan thumb ke host lain tidak boleh diikuti.
func TestCaseThumbDoesNotFollowRedirects(t *testing.T) {
	hits := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits++ }))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/rahasia", http.StatusFound)
	}))
	defer redirector.Close()

	pool := testdb.New(t)
	h, err := httpapi.New(httpapi.Deps{Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", MarketplaceBaseURL: redirector.URL})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool}
	cookies := e.login(t)
	shopID := e.shopID(t, cookies)
	testdb.SeedCase(t, pool, shopID, "R-01", "1")
	if _, err := pool.Exec(context.Background(), `UPDATE cases SET thumb_url = $1 WHERE shop_id = $2 AND id = 'R-01'`, redirector.URL+"/img.svg", shopID); err != nil {
		t.Fatal(err)
	}

	rec := e.do("GET", "/api/cases/R-01/thumb", cookies, false)
	if rec.Code != http.StatusBadGateway || hits != 0 {
		t.Fatalf("status %d, host tujuan redirect dihubungi %d kali; want 502 dan 0", rec.Code, hits)
	}
}
