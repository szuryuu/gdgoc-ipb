package httpapi_test

// Tes kontrak CaseDetail dan keamanan media bukti (slice 2):
// bentuk data mengikuti docs/API.md, nama berkas divalidasi terhadap daftar bukti di database,
// kasus toko lain 404, batas ukuran dan daftar Content-Type ditegakkan aplikasi.

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/testdb"
	"saksiretur/web"
)

func detailKeys() map[string]string {
	return map[string]string{
		"id": "string", "return_sn": "string", "order_sn": "string", "title": "string", "reason": "string",
		"item": "object", "thumb": "string|null", "status": "string", "deadline_at": "string|null",
		"suggestion": "object|null", "outcome": "object|null", "quota_blocked": "bool", "revision": "integer",
		"buyer": "object", "comparison": "null", "evidence": "object", "verdict": "null",
		"options": "array", "findings": "array", "steps": "array", "history": "array",
		"offer": "null", "appeal": "null", "buyer_thread": "array", "buyer_reply_status": "string",
	}
}

func TestGetCaseDetailUnanalyzed(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false) // sinkron

	rec := e.do("GET", "/api/cases/R-01", cookies, false)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	top := decode(t, rec)
	shape(t, "", top, detailKeys())
	shape(t, "buyer", top["buyer"].(map[string]any), map[string]string{"masked": "string"})
	if top["revision"] != float64(1) || top["buyer"].(map[string]any)["masked"] != "n***a" {
		t.Errorf("revision/buyer = %v %v", top["revision"], top["buyer"])
	}

	// bentuk yang dikontrakkan untuk kasus yang belum dianalisis: tidak dikarang
	for _, k := range []string{"comparison", "verdict", "suggestion", "offer", "appeal"} {
		if top[k] != nil {
			t.Errorf("%s = %v, want null", k, top[k])
		}
	}
	if top["buyer_reply_status"] != "none" || len(top["buyer_thread"].([]any)) != 0 || top["ask"] != nil {
		t.Errorf("G4 fields = ask=%v thread=%v reply=%v", top["ask"], top["buyer_thread"], top["buyer_reply_status"])
	}
	for _, k := range []string{"options", "findings", "steps", "buyer_thread"} {
		if a := top[k].([]any); len(a) != 0 {
			t.Errorf("%s = %v, want []", k, a)
		}
	}
	if h := top["history"].([]any); len(h) != 1 {
		t.Errorf("history = %v, want 1 entri dari marketplace", h)
	}

	// bukti pembeli dari daftar bukti marketplace (data asli), tanpa perbandingan dan tanpa video packing
	ev := top["evidence"].(map[string]any)
	shape(t, "evidence", ev, map[string]string{"buyer": "object|null", "seller": "null", "frames": "array", "note": "string"})
	if ev["seller"] != nil {
		t.Fatalf("kasus tanpa packing harus seller null: %v", ev["seller"])
	}
	b := ev["buyer"].(map[string]any)
	shape(t, "evidence.buyer", b, map[string]string{"label": "string", "meta": "string", "media": "string", "caption": "string", "sub": "string", "referenced": "bool"})
	if b["label"] != "Foto dari pembeli" || b["meta"] != "foto 1 dari 1" || b["media"] != "/api/cases/R-01/media/bottle.svg" ||
		b["caption"] != "Kata pembeli: tutup botolnya tidak ada" || b["sub"] != "Belum dicocokkan" || b["referenced"] != false {
		t.Errorf("evidence.buyer = %v", b)
	}

	// R-08 selesai: outcome dari marketplace, sub bukti tidak bilang "Belum dicocokkan"
	r8 := decode(t, e.do("GET", "/api/cases/R-08", cookies, false))
	shape(t, "", r8, detailKeys())
	if r8["status"] != "done" {
		t.Fatalf("R-08: %v", r8)
	}
	out := r8["outcome"].(map[string]any)
	if out["type"] != "accepted" || out["amount"] != float64(45000) {
		t.Errorf("outcome R-08 = %v", out)
	}
	ev8 := r8["evidence"].(map[string]any)["buyer"].(map[string]any)
	if ev8["sub"] != "" || ev8["media"] != "/api/cases/R-08/media/socks.svg" {
		t.Errorf("bukti R-08 = %v", ev8)
	}

	// R-05: pembeli tidak melampirkan foto, jadi evidence.buyer null (bukan dikarang)
	r5 := decode(t, e.do("GET", "/api/cases/R-05", cookies, false))
	if r5["status"] != "appeal_in_progress" || r5["appeal"] != nil {
		t.Fatalf("R-05: %v", r5)
	}
	ev5 := r5["evidence"].(map[string]any)
	if ev5["buyer"] != nil {
		t.Errorf("evidence.buyer R-05 = %v, want null", ev5["buyer"])
	}
}

func TestOldAnalysisIsMarkedStale(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false)
	shopID := e.shopID(t, cookies)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE cases SET status = 'needs_decision', suggestion = '{"option":"accept","label":"Terima retur"}', analysis = '{"verdict":{"title":"Terima retur","text":"lama","confidence":"high"},"options":[{"key":"accept"}],"findings":[]}' WHERE shop_id = $1 AND id = 'R-01'`, shopID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO agent_runs (shop_id, case_id, status, input_hash) VALUES ($1, 'R-01', 'done', 'hash-lama')`, shopID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO analysis_cache (content_hash, analysis, model, rules_version, prompt_version) VALUES ('hash-lama', '{}', 'fake', 'rules-v2', 'prompt-v7')`); err != nil {
		t.Fatal(err)
	}
	top := decode(t, e.do("GET", "/api/cases/R-01", cookies, false))
	if top["analysis_stale"] != true {
		t.Fatalf("analysis_stale = %v, want true", top["analysis_stale"])
	}
}

func TestCaseDetailExposesServerCheckTimestamps(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false)
	shopID := e.shopID(t, cookies)
	started := time.Now().UTC().Add(-45 * time.Second).Truncate(time.Second)
	next := time.Now().UTC().Add(5 * time.Minute).Truncate(time.Second)
	_, err := e.pool.Exec(context.Background(), `INSERT INTO agent_runs (shop_id, case_id, status, started_at, next_at, check_state, check_step) VALUES ($1, 'R-01', 'running', $2, $3, 'running', 'matching')`, shopID, started, next)
	if err != nil {
		t.Fatal(err)
	}
	top := decode(t, e.do("GET", "/api/cases/R-01", cookies, false))
	for _, name := range []string{"check_started_at", "check_retry_at"} {
		value, ok := top[name].(string)
		if !ok {
			t.Fatalf("%s = %v, want RFC3339 string", name, top[name])
		}
		if _, err := time.Parse(time.RFC3339, value); err != nil {
			t.Fatalf("%s = %q: %v", name, value, err)
		}
	}
	if top["check_state"] != "running" || top["check_step"] != "matching" {
		t.Fatalf("server check state = %v/%v", top["check_state"], top["check_step"])
	}
}

func TestGetCaseDetailNotFoundAndAuth(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false)
	errorShape(t, e.do("GET", "/api/cases/R-99", cookies, false), 404, "not_found")
	errorShape(t, e.do("GET", "/api/cases/R-01", nil, false), 401, "unauthenticated")

	// kasus milik toko lain diperlakukan seperti tidak ada
	testdb.SeedCase(t, e.pool, "shop_lain", "R-99", "LAIN-1")
	errorShape(t, e.do("GET", "/api/cases/R-99", cookies, false), 404, "not_found")
	errorShape(t, e.do("GET", "/api/cases/R-99/media/bottle.svg", cookies, false), 404, "not_found")
}

func TestCaseMedia(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false) // sinkron

	rec := e.do("GET", "/api/cases/R-01/media/bottle.svg", cookies, false)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private" {
		t.Errorf("Cache-Control = %q, want private", cc)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("header pengaman kurang: %v", rec.Header())
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("<svg")) {
		t.Errorf("isi bukan SVG: %.40q", rec.Body)
	}

	// nama yang tidak tercatat, lintas jalur, path absolut, dan URL: ditolak — baik 404 langsung
	// maupun redirect pembersihan jalur ServeMux; tidak pernah 200 dengan isi berkas.
	for _, name := range []string{"tidak-ada.svg", "..", "../cases.json", "a/../../b", "a%2Fb", "https://jahat.test/x.svg", "C:%5Cx", "?x=1"} {
		rec := e.do("GET", "/api/cases/R-01/media/"+name, cookies, false)
		if rec.Code != 404 && (rec.Code < 300 || rec.Code >= 400) {
			t.Errorf("media/%s: status %d, want 404 atau redirect penolakan", name, rec.Code)
		}
		if bytes.Contains(rec.Body.Bytes(), []byte("<svg")) {
			t.Errorf("media/%s: isi berkas tidak boleh keluar", name)
		}
	}
	errorShape(t, e.do("GET", "/api/cases/R-01/media/bottle.svg", nil, false), 401, "unauthenticated")
	errorShape(t, e.do("GET", "/api/cases/R-99/media/bottle.svg", cookies, false), 404, "not_found")

	// akhiran di luar daftar yang diizinkan: 415, bukan diteruskan mentah dari mock
	if _, err := e.pool.Exec(context.Background(), `UPDATE cases SET evidence = '[{"name":"a.bin","type":"image"}]' WHERE id = 'R-01'`); err != nil {
		t.Fatal(err)
	}
	errorShape(t, e.do("GET", "/api/cases/R-01/media/a.bin", cookies, false), 415, "unsupported_media")
}

// stubEvidenceClient mengembalikan berkas bukti pura-pura dengan ukuran (Content-Length) tertentu;
// Size -1 berarti marketplace tidak memberi Content-Length.
type countingReadSeeker struct {
	io.ReadSeeker
	read *int64
}

func (r countingReadSeeker) Read(p []byte) (int, error) {
	n, err := r.ReadSeeker.Read(p)
	*r.read += int64(n)
	return n, err
}

type stubEvidenceClient struct {
	returns.Client
	body io.ReadCloser
	size int64
}

func (s stubEvidenceClient) GetEvidenceFile(context.Context, string, string) (*returns.EvidenceBody, error) {
	return &returns.EvidenceBody{Body: s.body, Size: s.size}, nil
}

func mediaEnv(t *testing.T, client returns.Client) (*env, []*http.Cookie) {
	t.Helper()
	pool := testdb.New(t)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x",
		ReturnsFor: func(string) returns.Client { return client },
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool}
	cookies := e.login(t)
	shopID := e.shopID(t, cookies)
	testdb.SeedCase(t, pool, shopID, "R-01", "1")
	if _, err := pool.Exec(context.Background(), `UPDATE cases SET evidence = '[{"name":"besar.svg","type":"image"}]' WHERE shop_id = $1 AND id = 'R-01'`, shopID); err != nil {
		t.Fatal(err)
	}
	return e, cookies
}

// boomReader gagalkan tes bila dibaca: dengan Content-Length yang melewati batas,
// aplikasi wajib menolak (413) tanpa membaca satu byte pun dari marketplace.
type boomReader struct{ t *testing.T }

func (b boomReader) Read([]byte) (int, error) {
	b.t.Fatal("isi tidak boleh dibaca kalau Content-Length sudah melewati batas")
	return 0, io.EOF
}
func (boomReader) Close() error { return nil }

func TestCaseMediaRangeForwardsHeaderAndStreamsOnlyRange(t *testing.T) {
	data := bytes.Repeat([]byte{0xa5}, 20<<20)
	var gotRange string
	var bytesRead int64
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRange = r.Header.Get("Range")
		w.Header().Set("Content-Type", "text/html")
		http.ServeContent(w, r, "besar.mp4", time.Time{}, countingReadSeeker{ReadSeeker: bytes.NewReader(data), read: &bytesRead})
	}))
	defer fake.Close()

	pool := testdb.New(t)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x",
		ReturnsFor: func(string) returns.Client {
			return returns.NewMockClient(fake.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key}, nil)
		},
		MarketplaceBaseURL: fake.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool}
	cookies := e.login(t)
	shopID := e.shopID(t, cookies)
	testdb.SeedCase(t, pool, shopID, "R-01", "1")
	if _, err := pool.Exec(context.Background(), `UPDATE cases SET evidence = '[{"name":"besar.mp4","type":"video"}]' WHERE shop_id = $1 AND id = 'R-01'`, shopID); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/cases/R-01/media/besar.mp4", nil)
	req.Header.Set("Range", "bytes=0-1023")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Header().Get("Content-Length") != "1024" || rec.Header().Get("Content-Range") != "bytes 0-1023/20971520" || rec.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("range proxy: status=%d length=%q range=%q accept=%q", rec.Code, rec.Header().Get("Content-Length"), rec.Header().Get("Content-Range"), rec.Header().Get("Accept-Ranges"))
	}
	if rec.Header().Get("Content-Type") != "video/mp4" || rec.Body.Len() != 1024 {
		t.Fatalf("range body/type: type=%q bytes=%d", rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	if gotRange != "bytes=0-1023" || bytesRead != 1024 {
		t.Fatalf("marketplace read: range=%q bytes=%d, want range and 1024 bytes", gotRange, bytesRead)
	}
}

func TestCaseMediaSizeLimitFromContentLength(t *testing.T) {
	e, cookies := mediaEnv(t, stubEvidenceClient{body: boomReader{t: t}, size: 100<<20 + 1})
	rec := e.do("GET", "/api/cases/R-01/media/besar.svg", cookies, false)
	errorShape(t, rec, 413, "file_too_large")
}

// Tanpa Content-Length dari marketplace, isi tetap disalurkan streaming dan aliran diputus
// tepat di batas + 1 byte — tidak pernah ditampung utuh di memori, tidak pernah melewati batas.
func TestCaseMediaSizeLimitWithoutContentLength(t *testing.T) {
	body := io.NopCloser(bytes.NewReader(make([]byte, 100<<20+1)))
	e, cookies := mediaEnv(t, stubEvidenceClient{body: body, size: -1})
	rec := e.do("GET", "/api/cases/R-01/media/besar.svg", cookies, false)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200 (status tidak bisa diganti setelah aliran mulai)", rec.Code)
	}
	if n := rec.Body.Len(); n != 100<<20+1 {
		t.Errorf("aliran diputus pada %d byte, want %d", n, 100<<20+1)
	}
}

// Content-Type diputuskan dari daftar yang diizinkan, bukan diteruskan dari marketplace.
func TestCaseMediaContentTypeFromAllowlist(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html") // harus diabaikan aplikasi
		_, _ = w.Write([]byte("<svg>isi</svg>"))
	}))
	defer fake.Close()

	pool := testdb.New(t)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x",
		ReturnsFor: func(string) returns.Client {
			return returns.NewMockClient(fake.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key}, nil)
		},
		MarketplaceBaseURL: fake.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool}
	cookies := e.login(t)
	shopID2 := e.shopID(t, cookies)
	testdb.SeedCase(t, pool, shopID2, "R-01", "1")
	if _, err := pool.Exec(context.Background(), `UPDATE cases SET evidence = '[{"name":"bottle.svg","type":"image"}]' WHERE shop_id = $1 AND id = 'R-01'`, shopID2); err != nil {
		t.Fatal(err)
	}
	rec := e.do("GET", "/api/cases/R-01/media/bottle.svg", cookies, false)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/svg+xml" || rec.Body.String() != "<svg>isi</svg>" {
		t.Fatalf("%d %q %.30q", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	if cl := rec.Header().Get("Content-Length"); cl != "14" {
		t.Errorf("Content-Length = %q, want 14 (ukuran dari marketplace diteruskan)", cl)
	}
}

// Marketplace yang tidak menjawab 200: 502 marketplace_error (retryable), tidak ada isi yang lolos.
func TestCaseMediaMarketplaceError(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer fake.Close()

	pool := testdb.New(t)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x",
		ReturnsFor: func(string) returns.Client {
			return returns.NewMockClient(fake.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key}, nil)
		},
		MarketplaceBaseURL: fake.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool}
	cookies := e.login(t)
	shopID3 := e.shopID(t, cookies)
	testdb.SeedCase(t, pool, shopID3, "R-01", "1")
	if _, err := pool.Exec(context.Background(), `UPDATE cases SET evidence = '[{"name":"bottle.svg","type":"image"}]' WHERE shop_id = $1 AND id = 'R-01'`, shopID3); err != nil {
		t.Fatal(err)
	}
	rec := e.do("GET", "/api/cases/R-01/media/bottle.svg", cookies, false)
	errorShape(t, rec, 502, "marketplace_error")
	if decode(t, rec)["error"].(map[string]any)["retryable"] != true {
		t.Errorf("harus retryable")
	}
}
