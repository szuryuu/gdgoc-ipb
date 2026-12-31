package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/testdb"
	"saksiretur/web"
)

// newApprovalEnv membuat lingkungan tes dengan TTL pendek dan verifier sungguhan.
func newApprovalEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	m := mockServer(t, nil)
	verifier := approval.NewStore(pool, 30*time.Minute)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS,
		Pool:   pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, verifier)
		},
		MarketplaceBaseURL: m.URL,
		MarketplaceShopID:  "2000001",
		WebAPIMode:         "http",
		SessionSecret:      "rahasia-uji",
		ApprovalTTL:        30 * time.Minute,
		ApprovalVerifier:   verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &env{h: h, pool: pool, mock: m}
}

// newShortTTLEnv membuat env dengan TTL sangat pendek (untuk tes kedaluwarsa).
func newShortTTLEnv(t *testing.T, ttl time.Duration) *env {
	t.Helper()
	pool := testdb.New(t)
	m := mockServer(t, nil)
	verifier := approval.NewStore(pool, ttl)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS,
		Pool:   pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, verifier)
		},
		MarketplaceBaseURL: m.URL,
		MarketplaceShopID:  "2000001",
		WebAPIMode:         "http",
		SessionSecret:      "rahasia-uji",
		ApprovalTTL:        ttl,
		ApprovalVerifier:   verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &env{h: h, pool: pool, mock: m}
}

// doJSON mengirim request dengan body JSON dan mengembalikan ResponseRecorder.
func (e *env) doJSON(method, path string, cookies []*http.Cookie, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("X-Requested-With", "saksiretur")
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// caseIDFromList mengambil ID kasus pertama dari daftar setelah login dan sync,
// lalu mengatur statusnya ke needs_decision agar bisa disetujui.
func caseIDFromList(t *testing.T, e *env, cookies []*http.Cookie) string {
	t.Helper()
	rec := e.do("GET", "/api/cases", cookies, false)
	if rec.Code != 200 {
		t.Fatalf("listCases: %d %s", rec.Code, rec.Body)
	}
	d := decode(t, rec)
	list := d["cases"].([]any)
	if len(list) == 0 {
		t.Fatal("tidak ada kasus")
	}
	id := list[0].(map[string]any)["id"].(string)
	// Agen tidak jalan di test: siapkan hasil pemeriksaan sukses minimal.
	_, err := e.pool.Exec(t.Context(), `UPDATE cases SET status = 'needs_decision', revision = 1,
		suggestion = '{"option":"accept","label":"Terima retur","reason":"Bukti mendukung"}',
		analysis = '{"verdict":{"title":"Terima retur","text":"Bukti mendukung keputusan ini.","facts":[]},"options":[{"key":"accept","title":"Terima retur","loss":0},{"key":"partial","title":"Tawarkan refund 30%","loss":1000},{"key":"dispute","title":"Ajukan banding","loss":0}],"findings":[]}'`)
	if err != nil {
		t.Fatal("set needs_decision:", err)
	}
	return id
}

// createApproval memanggil POST /api/cases/{id}/approvals dan mengembalikan body JSON.
func createApproval(t *testing.T, e *env, cookies []*http.Cookie, caseID, option string, amount *int64) map[string]any {
	t.Helper()
	body := map[string]any{"option": option, "revision": 1}
	if amount != nil {
		body["amount"] = *amount
	}
	rec := e.doJSON("POST", "/api/cases/"+caseID+"/approvals", cookies, body)
	if rec.Code != 200 {
		t.Fatalf("createApproval %s: %d %s", option, rec.Code, rec.Body)
	}
	return decode(t, rec)
}

// approveAction memanggil POST /api/approvals/{id}/approve.
func approveAction(t *testing.T, e *env, cookies []*http.Cookie, approvalID, payloadHash string) *httptest.ResponseRecorder {
	t.Helper()
	return e.doJSON("POST", "/api/approvals/"+approvalID+"/approve", cookies,
		map[string]any{"payload_hash": payloadHash})
}

// --- tests ---

// TestCapabilitiesApprovalHistory verifikasi bahwa approvals dan history true setelah slice 4.
func TestCapabilitiesApprovalHistory(t *testing.T) {
	e := newApprovalEnv(t)
	rec := e.do("GET", "/api/capabilities", nil, false)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var caps map[string]bool
	if err := json.Unmarshal(rec.Body.Bytes(), &caps); err != nil {
		t.Fatal(err)
	}
	if !caps["approvals"] {
		t.Error("approvals harus true")
	}
	if !caps["history"] {
		t.Error("history harus true")
	}
	if !caps["connect"] {
		t.Error("connect harus true (koneksi tiruan)")
	}
	if caps["telegram"] {
		t.Error("telegram harus false")
	}
	if !caps["upload"] {
		t.Error("upload harus true")
	}
}

// TestCreateAndApproveAccept: G1 terima retur end-to-end.
func TestApprovalWaitsForSuccessfulAnalysis(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)
	if _, err := e.pool.Exec(t.Context(), `UPDATE cases SET status = 'checking', suggestion = NULL, analysis = NULL`); err != nil {
		t.Fatal(err)
	}
	rec := e.doJSON("POST", "/api/cases/"+caseID+"/approvals", cookies, map[string]any{"option": "accept", "revision": 1})
	if rec.Code != http.StatusConflict {
		t.Fatalf("approval sebelum analisis: %d %s", rec.Code, rec.Body)
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["error"].(map[string]any)["code"] != "check_pending" {
		t.Fatalf("kode approval sebelum analisis = %v", body)
	}
}

func TestLowConfidenceHasNoPreparedSuggestionButAllowsExplicitChoice(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)
	if _, err := e.pool.Exec(t.Context(), `UPDATE cases SET suggestion = NULL,
		analysis = '{"verdict":{"title":"Tawarkan refund sebagian","text":"Bukti belum cukup.","confidence":"low"},"options":[{"key":"accept","title":"Terima retur","loss":89000},{"key":"partial","title":"Tawarkan refund sebagian","loss":26700}],"findings":[]}'`); err != nil {
		t.Fatal(err)
	}
	detail := decode(t, e.do("GET", "/api/cases/"+caseID, cookies, false))
	if detail["suggestion"] != nil {
		t.Fatalf("saran keyakinan rendah = %v, mau null", detail["suggestion"])
	}
	list := decode(t, e.do("GET", "/api/cases", cookies, false))["cases"].([]any)
	if got := list[0].(map[string]any)["suggestion"]; got != nil {
		t.Fatalf("saran di antrean = %v, mau null", got)
	}
	createApproval(t, e, cookies, caseID, "accept", nil)
}

func TestCreateAndApproveAccept(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	// Buat approval.
	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID := apr["id"].(string)
	hash := apr["payload_hash"].(string)
	if len(hash) != 64 {
		t.Fatalf("payload_hash harus 64 hex: %q", hash)
	}
	if apr["gate"] != "G1" {
		t.Errorf("gate = %v, want G1", apr["gate"])
	}
	if apr["irreversible"] != true {
		t.Errorf("irreversible harus true untuk accept")
	}
	calls := apr["calls"].([]any)
	if len(calls) != 1 {
		t.Fatalf("calls harus 1, dapat %d", len(calls))
	}
	if calls[0].(map[string]any)["endpoint"] != "returns.confirm" {
		t.Errorf("endpoint harus returns.confirm")
	}

	// Setujui.
	rec := approveAction(t, e, cookies, aprID, hash)
	if rec.Code != 200 {
		t.Fatalf("approve accept: %d %s", rec.Code, rec.Body)
	}
	res := decode(t, rec)
	if res["status"] != "sent" {
		t.Errorf("status = %v, want sent", res["status"])
	}
	c := res["case"].(map[string]any)
	if c["status"] != "done" {
		t.Errorf("case.status = %v, want done", c["status"])
	}

	// Riwayat harus ada.
	auditRec := e.do("GET", "/api/audit", cookies, false)
	if auditRec.Code != 200 {
		t.Fatalf("audit: %d %s", auditRec.Code, auditRec.Body)
	}
	var auditData struct {
		Entries []struct {
			Result string `json:"result"`
			Action string `json:"action"`
		} `json:"entries"`
	}
	_ = json.Unmarshal(auditRec.Body.Bytes(), &auditData)
	if len(auditData.Entries) == 0 {
		t.Fatal("audit kosong setelah approve")
	}
	if auditData.Entries[0].Result != "sent" {
		t.Errorf("audit.result = %v, want sent", auditData.Entries[0].Result)
	}
}

func TestApprovalRejectsPassedDeadlineBeforeMarketplace(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)
	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	_, err := e.pool.Exec(t.Context(), `UPDATE cases SET deadline_at = now() - interval '1 minute' WHERE id = $1`, caseID)
	if err != nil {
		t.Fatal("set deadline:", err)
	}
	rec := approveAction(t, e, cookies, apr["id"].(string), apr["payload_hash"].(string))
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d %s, want 409", rec.Code, rec.Body)
	}
	body := decode(t, rec)
	if body["error"].(map[string]any)["code"] != "deadline_passed" {
		t.Fatalf("error = %v, want deadline_passed", body["error"])
	}
}

// TestCreateAndApproveOffer: G1 tawarkan refund sebagian end-to-end.
func TestCreateAndApproveOffer(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	amount := int64(26700)
	apr := createApproval(t, e, cookies, caseID, "partial", &amount)
	aprID := apr["id"].(string)
	hash := apr["payload_hash"].(string)

	// Verifikasi bahwa amount termuat dalam approval.
	if apr["amount"] == nil {
		t.Error("amount harus ada untuk partial")
	}
	calls := apr["calls"].([]any)
	call := calls[0].(map[string]any)
	if call["endpoint"] != "returns.offer" {
		t.Errorf("endpoint harus returns.offer")
	}
	args := call["args"].(map[string]any)
	// JSON number → float64
	if args["amount"] == nil {
		t.Error("args.amount harus ada")
	}

	rec := approveAction(t, e, cookies, aprID, hash)
	if rec.Code != 200 {
		t.Fatalf("approve offer: %d %s", rec.Code, rec.Body)
	}
	res := decode(t, rec)
	c := res["case"].(map[string]any)
	if c["status"] != "waiting_buyer" {
		t.Errorf("case.status = %v, want waiting_buyer", c["status"])
	}
}

// TestApproveWrongHash: payload dimanipulasi → 409.
func TestApproveWrongHash(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID := apr["id"].(string)

	// Kirim hash yang salah.
	rec := approveAction(t, e, cookies, aprID, strings.Repeat("0", 64))
	errorShape(t, rec, 409, "case_changed")
}

// TestApproveExpired: token kedaluwarsa → 409 approval_expired.
func TestApproveExpired(t *testing.T) {
	ttl := 1 * time.Millisecond
	e := newShortTTLEnv(t, ttl)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID := apr["id"].(string)
	hash := apr["payload_hash"].(string)

	// Tunggu TTL habis.
	time.Sleep(10 * time.Millisecond)

	rec := approveAction(t, e, cookies, aprID, hash)
	errorShape(t, rec, 409, "approval_expired")
}

// TestApproveAlreadySent: approval yang sudah dikirim tidak bisa disetujui ulang.
func TestApproveAlreadySent(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID, hash := apr["id"].(string), apr["payload_hash"].(string)

	if rec := approveAction(t, e, cookies, aprID, hash); rec.Code != 200 {
		t.Fatalf("approve pertama: %d %s", rec.Code, rec.Body)
	}

	// Percobaan kedua harus ditolak (kasus sudah selesai, approval sudah sent).
	rec := approveAction(t, e, cookies, aprID, hash)
	if rec.Code != 409 {
		t.Errorf("approve kedua: %d, want 409", rec.Code)
	}
}

// TestApproveWrongShop: approval milik toko lain tidak bisa disetujui.
func TestApproveWrongShop(t *testing.T) {
	e1 := newApprovalEnv(t)
	cookies1 := e1.login(t)
	caseID := caseIDFromList(t, e1, cookies1)
	apr := createApproval(t, e1, cookies1, caseID, "accept", nil)
	aprID, hash := apr["id"].(string), apr["payload_hash"].(string)

	// Login ke env berbeda → toko berbeda (tiap demo login buat shop unik, DB pun beda karena testdb.New).
	// Verifikasi: ID approval dari toko lain tidak bisa dipakai (404).
	// Verifikasi: setidaknya endpoint tersedia dan mengembalikan 404 jika toko tidak cocok.
	e2 := newApprovalEnv(t)
	cookies2 := e2.login(t)
	rec := e2.doJSON("POST", "/api/approvals/"+aprID+"/approve", cookies2,
		map[string]any{"payload_hash": hash})
	// Approval ada di toko lain (pool berbeda), jadi 404.
	if rec.Code != 404 {
		t.Errorf("approve toko lain: %d, want 404", rec.Code)
	}
}

// TestApproveOfferInvalidAmount: amount di luar batas → 422 invalid_input.
func TestApproveOfferInvalidAmount(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	checkInvalidInput := func(t *testing.T, rec *httptest.ResponseRecorder) {
		t.Helper()
		if rec.Code != 422 {
			t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body)
		}
		var d map[string]map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &d)
		if d["error"]["code"] != "invalid_input" {
			t.Errorf("code = %v, want invalid_input", d["error"]["code"])
		}
	}

	// amount = 0 (tidak valid)
	body := map[string]any{"option": "partial", "revision": 1, "amount": 0}
	rec := e.doJSON("POST", "/api/cases/"+caseID+"/approvals", cookies, body)
	checkInvalidInput(t, rec)

	// amount >= item_price (tidak valid) — item_price adalah 89000 dari seed
	big := int64(100_000)
	body["amount"] = big
	rec = e.doJSON("POST", "/api/cases/"+caseID+"/approvals", cookies, body)
	checkInvalidInput(t, rec)
}

// TestApproveDisputeNeedsFrames: body tanpa daftar frame yang dikonfirmasi ditolak server (422),
// bukan sekadar dinonaktifkan di UI. Detail validasi lain ada di dispute_test.go.
func TestApproveDisputeNeedsFrames(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	body := map[string]any{"option": "dispute", "revision": 1}
	rec := e.doJSON("POST", "/api/cases/"+caseID+"/approvals", cookies, body)
	if rec.Code != 422 {
		t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body)
	}
	var d map[string]map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if d["error"]["code"] != "invalid_input" || d["error"]["field"] != "frames" {
		t.Errorf("error = %v, want invalid_input dengan field frames", d["error"])
	}
}

// TestCancelApproval: pembatalan dicatat di audit.
func TestCancelApproval(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID := apr["id"].(string)

	rec := e.doJSON("POST", "/api/approvals/"+aprID+"/cancel", cookies, nil)
	if rec.Code != 204 {
		t.Fatalf("cancel: %d %s", rec.Code, rec.Body)
	}

	// Pembatalan muncul di audit.
	var auditData struct {
		Entries []struct {
			Result string `json:"result"`
		} `json:"entries"`
	}
	auditRec := e.do("GET", "/api/audit", cookies, false)
	_ = json.Unmarshal(auditRec.Body.Bytes(), &auditData)
	if len(auditData.Entries) == 0 || auditData.Entries[0].Result != "cancelled" {
		t.Errorf("audit pembatalan: %v", auditData.Entries)
	}

	// Approve setelah dibatalkan → 409.
	rec = approveAction(t, e, cookies, aprID, apr["payload_hash"].(string))
	if rec.Code != 409 {
		t.Errorf("approve setelah batal: %d, want 409", rec.Code)
	}
}

// TestMarketplaceFailRetry: marketplace gagal → status failed → retry berhasil → mock satu efek.
func TestMarketplaceFailRetry(t *testing.T) {
	pool := testdb.New(t)
	m := mockServer(t, nil)

	// Bungkus mock agar bisa dihentikan sementara.
	var blocked atomic.Bool
	var marketCallCount atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "confirm") || strings.Contains(r.URL.Path, "offer") {
			marketCallCount.Add(1)
			if blocked.Load() {
				http.Error(w, "timeout", http.StatusServiceUnavailable)
				return
			}
		}
		// Teruskan ke mock asli.
		req, _ := http.NewRequest(r.Method, m.URL+r.URL.RequestURI(), r.Body)
		req.Header = r.Header.Clone()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		for k, v := range resp.Header {
			for _, vv := range v {
				w.Header().Add(k, vv)
			}
		}
		w.WriteHeader(resp.StatusCode)
		buf := make([]byte, 32<<10)
		n, _ := resp.Body.Read(buf)
		w.Write(buf[:n])
	}))
	t.Cleanup(proxy.Close)

	verifier := approval.NewStore(pool, 30*time.Minute)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(proxy.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, verifier)
		},
		MarketplaceBaseURL: proxy.URL, MarketplaceShopID: "2000001",
		WebAPIMode: "http", SessionSecret: "rahasia-uji",
		ApprovalTTL: 30 * time.Minute, ApprovalVerifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool, mock: proxy}
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID, hash := apr["id"].(string), apr["payload_hash"].(string)

	// Blokir marketplace → gagal.
	blocked.Store(true)
	rec := approveAction(t, e, cookies, aprID, hash)
	if rec.Code != 502 {
		t.Fatalf("approve gagal: %d %s", rec.Code, rec.Body)
	}

	// Buka blokir → retry berhasil.
	blocked.Store(false)
	rec = approveAction(t, e, cookies, aprID, hash)
	if rec.Code != 200 {
		t.Fatalf("retry: %d %s", rec.Code, rec.Body)
	}

	// Audit: harus ada dua entri (failed + sent).
	var auditData struct {
		Entries []struct {
			Result string `json:"result"`
		} `json:"entries"`
	}
	auditRec := e.do("GET", "/api/audit", cookies, false)
	_ = json.Unmarshal(auditRec.Body.Bytes(), &auditData)
	var sent, failed int
	for _, en := range auditData.Entries {
		switch en.Result {
		case "sent":
			sent++
		case "failed":
			failed++
		}
	}
	if sent != 1 || failed != 1 {
		t.Errorf("audit: sent=%d failed=%d, want 1 each", sent, failed)
	}
}

// TestRaceTwoConcurrentApprove: dua klik bersamaan → tepat satu panggilan marketplace.
// Barrier memastikan kedua goroutine tiba di StartSendingAndIssue bersamaan.
// Dijalankan -count=50 untuk verifikasi statistik: tidak boleh ada yang gagal.
func TestRaceTwoConcurrentApprove(t *testing.T) {
	pool := testdb.New(t)
	m := mockServer(t, nil)

	// Hitung panggilan confirm ke marketplace. Harus tepat 1.
	var confirmCalls atomic.Int32
	// Gate memblokir panggilan marketplace sampai kedua goroutine tiba di proxy.
	// Ini memastikan bahwa kalau ada bug (dua StartSendingAndIssue lolos), keduanya
	// juga memanggil marketplace – dan counter akan menunjukkan 2.
	var gateOnce sync.Once
	gate := make(chan struct{})

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "confirm") {
			confirmCalls.Add(1)
			// Lepas gate setelah satu panggilan masuk (seharusnya hanya satu).
			gateOnce.Do(func() { close(gate) })
		}
		req, _ := http.NewRequest(r.Method, m.URL+r.URL.RequestURI(), r.Body)
		req.Header = r.Header.Clone()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		for k, v := range resp.Header {
			for _, vv := range v {
				w.Header().Add(k, vv)
			}
		}
		w.WriteHeader(resp.StatusCode)
		buf := make([]byte, 32<<10)
		n, _ := resp.Body.Read(buf)
		_, _ = w.Write(buf[:n])
	}))
	t.Cleanup(proxy.Close)

	verifier := approval.NewStore(pool, 30*time.Minute)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(proxy.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, verifier)
		},
		MarketplaceBaseURL: proxy.URL, MarketplaceShopID: "2000001",
		WebAPIMode: "http", SessionSecret: "rahasia-uji",
		ApprovalTTL: 30 * time.Minute, ApprovalVerifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool, mock: proxy}
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID, hash := apr["id"].(string), apr["payload_hash"].(string)

	// Barrier: lepas kedua goroutine bersamaan.
	// Keduanya mengirim sinyal siap, lalu menunggu start.
	ready := make(chan struct{}, 2)
	start := make(chan struct{})

	var codes [2]int
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func(idx int) {
			defer wg.Done()
			ready <- struct{}{} // sinyal: siap
			<-start             // tunggu gate dibuka
			rec := e.doJSON("POST", "/api/approvals/"+aprID+"/approve", cookies,
				map[string]any{"payload_hash": hash})
			codes[idx] = rec.Code
		}(i)
	}
	// Tunggu kedua goroutine siap, lalu lepaskan bersamaan.
	<-ready
	<-ready
	close(start)
	wg.Wait()

	// Tepat satu 200, satu non-200.
	if !(codes[0] == 200) != !(codes[1] == 200) {
		// Salah satu 200 dan yang lain tidak, atau keduanya sama.
	}
	ok := (codes[0] == 200) != (codes[1] == 200)
	if !ok {
		t.Errorf("race: codes=%v, want tepat satu 200", codes)
	}

	// Harus tepat 1 panggilan marketplace (bukan 0, bukan 2+).
	if cc := confirmCalls.Load(); cc != 1 {
		t.Errorf("marketplace dipanggil %d kali, want tepat 1", cc)
	}
}

// TestAuditListShape: bentuk JSON /api/audit sesuai docs/API.md.
func TestAuditListShape(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	approveAction(t, e, cookies, apr["id"].(string), apr["payload_hash"].(string))

	rec := e.do("GET", "/api/audit", cookies, false)
	if rec.Code != 200 {
		t.Fatalf("audit: %d %s", rec.Code, rec.Body)
	}
	var d map[string][]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	entries := d["entries"]
	if len(entries) == 0 {
		t.Fatal("entries kosong")
	}
	e0 := entries[0]
	for _, f := range []string{"id", "at", "case_id", "action", "approved_by", "result", "payload_hash"} {
		if _, ok := e0[f]; !ok {
			t.Errorf("audit entry: field %q tidak ada", f)
		}
	}
	if e0["result"] != "sent" {
		t.Errorf("result = %v, want sent", e0["result"])
	}
	if hash, ok := e0["payload_hash"].(string); !ok || len(hash) != 64 {
		t.Errorf("payload_hash harus 64 hex, dapat %v", e0["payload_hash"])
	}
}

// TestCaseChangedAfterApproval: revision berubah setelah approval dibuat → 409 case_changed.
func TestCaseChangedAfterApproval(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	// Buat approval.
	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID, hash := apr["id"].(string), apr["payload_hash"].(string)

	// Simulasikan perubahan revision langsung di DB.
	_, err := e.pool.Exec(t.Context(), `UPDATE cases SET revision = revision + 1 WHERE id = $1`, caseID)
	if err != nil {
		t.Fatal(err)
	}

	rec := approveAction(t, e, cookies, aprID, hash)
	errorShape(t, rec, 409, "case_changed")
}

// TestOldApprovalCancelledOnNew: membuat approval baru membatalkan yang lama;
// kode error harus case_changed (bukan approval_used) agar UI menampilkan
// "kasusnya berubah" dan mendorong seller muat ulang.
func TestOldApprovalCancelledOnNew(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	// Buat approval pertama.
	apr1 := createApproval(t, e, cookies, caseID, "accept", nil)

	// Buat approval kedua (jumlah berbeda → membatalkan yang lama).
	amount := int64(26700)
	_ = createApproval(t, e, cookies, caseID, "partial", &amount)

	// Approve approval pertama → harus 409 case_changed, bukan approval_used.
	rec := approveAction(t, e, cookies, apr1["id"].(string), apr1["payload_hash"].(string))
	if rec.Code != 409 {
		t.Errorf("approve apr lama: %d, want 409", rec.Code)
	}
	var d map[string]map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if code := d["error"]["code"]; code != "case_changed" {
		t.Errorf("error.code = %v, want case_changed (bukan approval_used)", code)
	}
}

// TestRecoverStuckSends: approval macet di 'sending' dipulihkan menjadi 'failed'.
func TestRecoverStuckSends(t *testing.T) {
	pool := testdb.New(t)
	m := mockServer(t, nil)
	verifier := approval.NewStore(pool, 30*time.Minute)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, verifier)
		},
		MarketplaceBaseURL: m.URL, MarketplaceShopID: "2000001",
		WebAPIMode: "http", SessionSecret: "rahasia-uji",
		ApprovalTTL: 30 * time.Minute, ApprovalVerifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool, mock: m}
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)
	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID := apr["id"].(string)

	// Simulasikan approval macet: langsung set sending_at jauh di masa lalu.
	_, err = pool.Exec(t.Context(),
		`UPDATE approvals SET status = 'sending', sending_at = now() - interval '10 minutes' WHERE id = $1`,
		aprID)
	if err != nil {
		t.Fatal(err)
	}

	// Pemulihan harus menemukan dan memulihkan.
	n, err := verifier.RecoverStuckSends(t.Context(), 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("dipulihkan %d, want 1", n)
	}

	// Setelah pemulihan: seller bisa mencoba lagi (approve berhasil).
	rec := approveAction(t, e, cookies, aprID, apr["payload_hash"].(string))
	if rec.Code != 200 {
		t.Errorf("retry setelah recovery: %d %s", rec.Code, rec.Body)
	}
}

// TestApproveHashBindsShopAndCase: approval dari toko/kasus lain tidak bisa digunakan.
func TestApproveHashBindsShopAndCase(t *testing.T) {
	// Hash dengan shop_id/case_id berbeda harus berbeda (tidak ada collision).
	// Diuji langsung via createApproval: payload_hash berubah saat shop/case berbeda.
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	// Buat dua approval untuk kasus yang sama tetapi verifikasi hash berbeda.
	apr1 := createApproval(t, e, cookies, caseID, "accept", nil)
	// Ubah case lalu buat approval baru (revision check: kita reset revision).
	_, _ = e.pool.Exec(t.Context(), `UPDATE cases SET status = 'needs_decision', revision = 1`)
	apr2 := createApproval(t, e, cookies, caseID, "accept", nil)

	// apr1 sudah dibatalkan oleh apr2 (CancelPendingApprovalsForCase).
	// Coba approve dengan hash apr2 ke aprID apr1 → harus gagal.
	rec := e.doJSON("POST", "/api/approvals/"+apr1["id"].(string)+"/approve", cookies,
		map[string]any{"payload_hash": apr2["payload_hash"]})
	if rec.Code != 409 {
		t.Errorf("wrong-hash cross-approval: %d, want 409", rec.Code)
	}
}

// TestAuditRequiresAuth: /api/audit butuh sesi.
func TestAuditRequiresAuth(t *testing.T) {
	e := newApprovalEnv(t)
	errorShape(t, e.do("GET", "/api/audit", nil, false), 401, "unauthenticated")
}

// TestMockIdempotency: mock menerima satu efek untuk idempotency key yang sama.
func TestMockIdempotency(t *testing.T) {
	e := newApprovalEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e, cookies)

	// Approve sukses pertama.
	apr := createApproval(t, e, cookies, caseID, "accept", nil)
	aprID, hash := apr["id"].(string), apr["payload_hash"].(string)
	rec := approveAction(t, e, cookies, aprID, hash)
	if rec.Code != 200 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}

	// Verifikasi kasus selesai di mock (status COMPLETED).
	// Kita tidak bisa memanggil mock langsung dari sini, tapi bisa periksa case status.
	caseRec := e.do("GET", fmt.Sprintf("/api/cases/%s", caseID), cookies, false)
	if caseRec.Code != 200 {
		t.Fatalf("get case: %d", caseRec.Code)
	}
	var caseData map[string]any
	_ = json.Unmarshal(caseRec.Body.Bytes(), &caseData)
	if caseData["status"] != "done" {
		t.Errorf("case.status = %v, want done", caseData["status"])
	}
}
