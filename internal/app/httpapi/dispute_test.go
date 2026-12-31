package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/mock/api"
	"saksiretur/internal/mock/state"
	"saksiretur/internal/testdb"
	"saksiretur/seed"
	"saksiretur/web"
)

// disputeAnalysisJSON adalah hasil pemeriksaan sintetis untuk R-01 seed (barang tidak lengkap):
// dua temuan yang mengutip frame, saran banding.
func disputeAnalysisJSON(caseID string) string {
	return fmt.Sprintf(`{
  "comparison": {"label": "Cocok", "tone": "match"},
  "evidence": {
    "buyer": {"label": "Foto dari pembeli", "meta": "foto 1 dari 1", "media": "/api/cases/%s/media/bottle.svg",
      "caption": "Kata pembeli: tutupnya tidak ada", "sub": "Dipakai sebagai bukti", "referenced": false, "kind": "buyer"},
    "seller": {"label": "Video packing kamu", "meta": "video packing", "media": "/api/cases/%s/media/packing.mp4",
      "caption": "Kondisi paket sebelum dikirim", "sub": "Dipakai sebagai bukti", "referenced": true, "kind": "seller"},
    "frames": [
      {"media": "/api/cases/%s/frames/f1.jpg", "t": "0:14", "source": "seller", "referenced": true},
      {"media": "/api/cases/%s/frames/f2.jpg", "t": "0:03", "source": "buyer", "referenced": true}
    ],
    "note": ""
  },
  "verdict": {"title": "Ajukan banding", "text": "Di video packing detik 0:14 tutupnya ikut masuk kardus.", "confidence": "high", "facts": []},
  "options": [
    {"key": "accept", "title": "Terima retur", "loss": 89000, "evidence": "Tanpa bukti, hari ini", "note": "Barang dikirim balik ke kamu, dana penuh kembali ke pembeli.", "recommended": false},
    {"key": "partial", "title": "Tawarkan refund 30%%", "loss": 26700, "evidence": "1–2 hari kerja", "note": "Pembeli tetap pegang barangnya dan dapat sebagian dana.", "default_amount": 26700, "recommended": false},
    {"key": "dispute", "title": "Ajukan banding", "loss": 0, "evidence": "5–7 hari kerja", "note": "Rp89.000 kalau banding ditolak. Dananya ditahan sampai ada keputusan.", "recommended": true}
  ],
  "findings": [
    {"side": "seller", "text": "Di video packing detik 0:14 tutupnya ikut dikemas", "source": "Video packing detik 0:14", "clarity": "high", "at": "0:14", "video": "seller"},
    {"side": "neutral", "text": "Video unboxing memperlihatkan botol dalam kondisi baik", "source": "Video unboxing pembeli detik 0:03", "clarity": "medium", "at": "0:03", "video": "buyer"}
  ]
}`, caseID, caseID, caseID, caseID)
}

// frameJPEG membuat frame kecil sintetis.
func frameJPEG(c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 48, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80})
	return buf.Bytes()
}

// newDisputeEnv: seperti newApprovalEnv, ditambah MediaDir dengan frame untuk kasus R-01.
func newDisputeEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	m := mockServer(t, nil)
	dir := t.TempDir()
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
		MediaDir:           dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool, mock: m, media: dir}
	cookies := e.login(t)
	// Sinkronkan retur dari mock dulu (di produksi /api/cases menjalankannya).
	if rec := e.do("GET", "/api/cases", cookies, false); rec.Code != 200 {
		t.Fatalf("sinkron kasus: %d %s", rec.Code, rec.Body)
	}
	e.seedDisputeCase(t, cookies)
	return e
}

// seedDisputeCase memakai R-01 seed (2612110187, MISSING_ITEM) dan mengisi hasil pemeriksaan
// dengan temuan yang mengutip frame; frame ditulis ke MediaDir.
func (e *env) seedDisputeCase(t *testing.T, cookies []*http.Cookie) string {
	t.Helper()
	ctx := context.Background()
	// Pastikan retur toko ini sudah disinkronkan (GET /api/cases menjalankan sync).
	if rec := e.do("GET", "/api/cases", cookies, false); rec.Code != 200 {
		t.Fatalf("sinkron kasus: %d %s", rec.Code, rec.Body)
	}
	shopID := e.shopID(t, cookies)
	var caseID string
	if err := e.pool.QueryRow(ctx, `SELECT id FROM cases WHERE shop_id = $1 AND return_sn = '2612110187'`, shopID).Scan(&caseID); err != nil {
		t.Fatalf("cari R-01: %v", err)
	}
	for name, c := range map[string]color.RGBA{"f1.jpg": {0x8a, 0x8a, 0x8a, 0xff}, "f2.jpg": {0x2a, 0x2a, 0x2a, 0xff}} {
		dir := filepath.Join(e.media, "frames", caseID)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), frameJPEG(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	suggestion := `{"option":"dispute","label":"Ajukan banding","reason":"Di video packing detik 0:14 tutupnya ikut masuk kardus"}`
	if _, err := e.pool.Exec(ctx, `UPDATE cases SET status = 'needs_decision', revision = 1, analysis = $1, suggestion = $2 WHERE shop_id = $3 AND id = $4`,
		disputeAnalysisJSON(caseID), suggestion, shopID, caseID); err != nil {
		t.Fatal(err)
	}
	return caseID
}

// createDispute membuat persetujuan G2 dan mengembalikan body + kode HTTP.
func createDispute(t *testing.T, e *env, cookies []*http.Cookie, caseID string, frames []map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	body := map[string]any{"option": "dispute", "revision": 1, "frames": frames}
	rec := e.doJSON("POST", "/api/cases/"+caseID+"/approvals", cookies, body)
	var out map[string]any
	if rec.Code == 200 {
		out = decode(t, rec)
	}
	return rec, out
}

// TestApproveDisputeRejectsWithoutConfirmedFrames: 422 bila frame kosong atau bukan milik kasus.
func TestApproveDisputeRejectsWithoutConfirmedFrames(t *testing.T) {
	e := newDisputeEnv(t)
	cookies := e.login(t)
	caseID := e.seedDisputeCase(t, cookies)

	// Tanpa konfirmasi: server menolak, bukan hanya UI.
	rec, _ := createDispute(t, e, cookies, caseID, nil)
	if rec.Code != 422 {
		t.Fatalf("tanpa frame: %d %s, want 422", rec.Code, rec.Body)
	}
	// Frame yang bukan dari kasus: 422.
	rec, _ = createDispute(t, e, cookies, caseID, []map[string]string{{"at": "0:99", "source": "seller"}})
	if rec.Code != 422 {
		t.Fatalf("frame asing: %d %s, want 422", rec.Code, rec.Body)
	}
	// Frame sah tapi sumbernya salah: 422.
	rec, _ = createDispute(t, e, cookies, caseID, []map[string]string{{"at": "0:14", "source": "buyer"}})
	if rec.Code != 422 {
		t.Fatalf("frame sumber salah: %d %s, want 422", rec.Code, rec.Body)
	}
}

// TestDisputeApprovalBuildsPackAndBindsHash: paket PDF dibuat, tautan disajikan, dan payload_hash
// berubah bila daftar frame (yang mengubah PDF) berubah.
func TestDisputeApprovalBuildsPackAndBindsHash(t *testing.T) {
	e := newDisputeEnv(t)
	cookies := e.login(t)
	caseID := e.seedDisputeCase(t, cookies)

	frames := []map[string]string{{"at": "0:14", "source": "seller"}, {"at": "0:03", "source": "buyer"}}
	rec, apr := createDispute(t, e, cookies, caseID, frames)
	if rec.Code != 200 {
		t.Fatalf("buat approval: %d %s", rec.Code, rec.Body)
	}
	if apr["gate"] != "G2" || apr["irreversible"] != true {
		t.Errorf("gate/irreversible: %v/%v", apr["gate"], apr["irreversible"])
	}
	if hash, ok := apr["payload_hash"].(string); !ok || len(hash) != 64 {
		t.Fatalf("payload_hash harus 64 hex: %v", apr["payload_hash"])
	}
	calls := apr["calls"].([]any)
	if len(calls) != 2 || calls[0].(map[string]any)["endpoint"] != "returns.dispute" ||
		calls[1].(map[string]any)["endpoint"] != "returns.upload_proof" {
		t.Fatalf("calls salah: %v", calls)
	}
	uploadArgs := calls[1].(map[string]any)["args"].(map[string]any)
	if sum, ok := uploadArgs["pdf_sha256"].(string); !ok || len(sum) != 64 {
		t.Errorf("upload_proof harus memuat pdf_sha256 64 hex: %v", uploadArgs["pdf_sha256"])
	}

	// Paket bukti disajikan lewat endpoint terautentikasi.
	proofRec := e.do("GET", apr["proof_url"].(string), cookies, false)
	if proofRec.Code != 200 || !strings.HasPrefix(proofRec.Header().Get("Content-Type"), "application/pdf") {
		t.Fatalf("proof: %d %s", proofRec.Code, proofRec.Header().Get("Content-Type"))
	}
	if !bytes.HasPrefix(proofRec.Body.Bytes(), []byte("%PDF")) {
		t.Fatal("isi bukan PDF")
	}
	// Tanpa sesi: 401.
	if rec := e.do("GET", apr["proof_url"].(string), nil, false); rec.Code != 401 {
		t.Errorf("proof tanpa sesi: %d, want 401", rec.Code)
	}

	// Daftar frame berbeda (PDF ikut berubah) → payload_hash berbeda.
	_, apr2 := createDispute(t, e, cookies, caseID, []map[string]string{{"at": "0:14", "source": "seller"}})
	if apr2["payload_hash"] == apr["payload_hash"] {
		t.Error("payload_hash tidak berubah saat daftar frame berubah")
	}
}

// TestApproveDisputeEndToEnd: approve mengirim dispute + upload_proof, status menjadi
// "Banding diproses", trace tahap 5/6 terisi, audit dan riwayat mencatat semuanya.
func TestApproveDisputeEndToEnd(t *testing.T) {
	e := newDisputeEnv(t)
	cookies := e.login(t)
	caseID := e.seedDisputeCase(t, cookies)

	_, apr := createDispute(t, e, cookies, caseID, []map[string]string{{"at": "0:14", "source": "seller"}, {"at": "0:03", "source": "buyer"}})
	aprID, hash := apr["id"].(string), apr["payload_hash"].(string)

	rec := approveAction(t, e, cookies, aprID, hash)
	if rec.Code != 200 {
		t.Fatalf("approve banding: %d %s", rec.Code, rec.Body)
	}
	res := decode(t, rec)
	if res["status"] != "sent" {
		t.Errorf("status = %v, want sent", res["status"])
	}
	c := res["case"].(map[string]any)
	if c["status"] != "appeal_in_progress" {
		t.Fatalf("case.status = %v, want appeal_in_progress", c["status"])
	}
	appeal := c["appeal"].(map[string]any)
	if appeal["files"].(float64) != 3 { // PDF + 2 frame terkonfirmasi
		t.Errorf("appeal.files = %v, want 3", appeal["files"])
	}
	if appeal["submitted_at"] == "" || appeal["expected_at"] == "" {
		t.Errorf("appeal tidak lengkap: %v", appeal)
	}
	// Riwayat kasus mencatat banding.
	hist := c["history"].([]any)
	found := false
	for _, h := range hist {
		if strings.Contains(h.(map[string]any)["text"].(string), "mengajukan banding") {
			found = true
		}
	}
	if !found {
		t.Errorf("riwayat kasus tidak mencatat banding: %v", hist)
	}

	// Audit: satu entri sent dengan kedua endpoint.
	auditRec := e.do("GET", "/api/audit", cookies, false)
	var auditData struct {
		Entries []struct {
			Action    string   `json:"action"`
			Result    string   `json:"result"`
			Endpoints []string `json:"endpoints"`
		} `json:"entries"`
	}
	_ = json.Unmarshal(auditRec.Body.Bytes(), &auditData)
	if len(auditData.Entries) == 0 || auditData.Entries[0].Result != "sent" ||
		auditData.Entries[0].Action != "Ajukan banding" || len(auditData.Entries[0].Endpoints) != 2 {
		t.Fatalf("audit banding: %+v", auditData.Entries)
	}

	// Trace: tahap 5 berisi dua langkah tulis done, tahap 6 menunggu.
	traceRec := e.do("GET", "/api/cases/"+caseID+"/trace", cookies, false)
	if traceRec.Code != 200 {
		t.Fatalf("trace: %d", traceRec.Code)
	}
	var traceData struct {
		Steps []map[string]any `json:"steps"`
	}
	_ = json.Unmarshal(traceRec.Body.Bytes(), &traceData)
	stage5, stage6 := 0, false
	for _, s := range traceData.Steps {
		if s["stage"].(float64) == 5 && s["kind"] == "write" && s["status"] == "done" {
			stage5++
		}
		if s["stage"].(float64) == 6 && s["status"] == "waiting" {
			stage6 = true
		}
	}
	if stage5 != 2 {
		t.Errorf("tahap 5: %d langkah tulis done, want 2", stage5)
	}
	if !stage6 {
		t.Error("tahap 6 tidak menunggu hasil")
	}

	// Marketplace tiruan mencatat banding (status SELLER_DISPUTE).
	client := returns.NewMockClient(e.mock.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: "2000001"}, nil)
	list, err := client.GetReturnList(context.Background(), returns.ListParams{})
	if err != nil || len(list) == 0 {
		t.Fatalf("daftar retur mock: %v", err)
	}
	for _, r := range list {
		if r.ReturnSN == "2612110187" && r.Status != "SELLER_DISPUTE" {
			t.Errorf("status mock = %s, want SELLER_DISPUTE", r.Status)
		}
	}
}

// TestDisputeUploadProofFailRetry: upload_proof gagal lalu dicoba ulang; mock hanya mencatat satu banding.
func TestDisputeUploadProofFailRetry(t *testing.T) {
	pool := testdb.New(t)

	// Mock dengan akses ke Store untuk memeriksa catatan banding.
	data, _ := seed.FS.ReadFile("cases.json")
	st, err := state.Load(data, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	media, err := fs.Sub(seed.FS, "media")
	if err != nil {
		t.Fatal(err)
	}
	m := httptest.NewServer(api.New(api.Config{PartnerID: partner, PartnerKey: key, Store: st, Media: media}))
	t.Cleanup(m.Close)

	// Proxy yang bisa memblokir upload_proof saja.
	var blocked atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "upload_proof") && blocked.Load() {
			http.Error(w, "timeout", http.StatusServiceUnavailable)
			return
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
		buf := make([]byte, 64<<10)
		n, _ := resp.Body.Read(buf)
		w.Write(buf[:n])
	}))
	t.Cleanup(proxy.Close)

	dir := t.TempDir()
	verifier := approval.NewStore(pool, 30*time.Minute)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(proxy.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, verifier)
		},
		MarketplaceBaseURL: proxy.URL, MarketplaceShopID: "2000001",
		WebAPIMode: "http", SessionSecret: "rahasia-uji",
		ApprovalTTL: 30 * time.Minute, ApprovalVerifier: verifier, MediaDir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool, mock: proxy, media: dir}
	cookies := e.login(t)
	caseID := e.seedDisputeCase(t, cookies)

	_, apr := createDispute(t, e, cookies, caseID, []map[string]string{{"at": "0:14", "source": "seller"}, {"at": "0:03", "source": "buyer"}})
	aprID, hash := apr["id"].(string), apr["payload_hash"].(string)

	// upload_proof gagal: dispute tetap tercatat di mock, approval kembali 'failed'.
	blocked.Store(true)
	rec := approveAction(t, e, cookies, aprID, hash)
	if rec.Code != 502 {
		t.Fatalf("approve gagal: %d %s, want 502", rec.Code, rec.Body)
	}
	if d := st.Disputed("2612110187"); d == nil {
		t.Fatal("dispute tidak tercatat setelah langkah kedua gagal")
	}

	// Retry berhasil; mock tetap satu catatan banding (idempotency key sama).
	blocked.Store(false)
	rec = approveAction(t, e, cookies, aprID, hash)
	if rec.Code != 200 {
		t.Fatalf("retry: %d %s", rec.Code, rec.Body)
	}
	if _, err := st.Dispute("2612110187", "alasan", "key-lain"); err == nil {
		t.Error("banding dengan key lain harus ditolak: mock seharusnya hanya punya satu catatan")
	}
}

// TestDevDisputeResultMapsMissingDisputeToConflict keeps a mock precondition failure
// visible to the caller rather than turning it into an unrelated server error.
func TestDevDisputeResultMapsMissingDisputeToConflict(t *testing.T) {
	e := newDisputeEnv(t)
	cookies := e.login(t)
	caseID := e.seedDisputeCase(t, cookies)

	rec := e.doJSON("POST", "/api/cases/"+caseID+"/dev-dispute-result", cookies, map[string]any{"result": "won"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("hasil tanpa banding: %d %s, want 409", rec.Code, rec.Body)
	}
	errBody := decode(t, rec)["error"].(map[string]any)
	if errBody["code"] != "dispute_not_started" {
		t.Errorf("error.code = %q, want dispute_not_started", errBody["code"])
	}
	if !strings.Contains(errBody["message"].(string), "Banding belum diajukan") {
		t.Errorf("error.message = %q, want clear missing-dispute message", errBody["message"])
	}
}

// TestDevDisputeResultWon: endpoint dev menetapkan hasil, casesync menutup kasus dengan hasilnya.
func TestDevDisputeResultWon(t *testing.T) {
	e := newDisputeEnv(t)
	cookies := e.login(t)
	caseID := e.seedDisputeCase(t, cookies)

	_, apr := createDispute(t, e, cookies, caseID, []map[string]string{{"at": "0:14", "source": "seller"}})
	rec := approveAction(t, e, cookies, apr["id"].(string), apr["payload_hash"].(string))
	if rec.Code != 200 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}

	rec = e.doJSON("POST", "/api/cases/"+caseID+"/dev-dispute-result", cookies, map[string]any{"result": "won"})
	if rec.Code != 200 {
		t.Fatalf("hasil won: %d %s", rec.Code, rec.Body)
	}
	caseRec := e.do("GET", "/api/cases/"+caseID, cookies, false)
	c := decode(t, caseRec)
	if c["status"] != "done" {
		t.Fatalf("status = %v, want done", c["status"])
	}
	outcome := c["outcome"].(map[string]any)
	if outcome["type"] != "appeal_won" {
		t.Errorf("outcome.type = %v, want appeal_won", outcome["type"])
	}
	hist := c["history"].([]any)
	last := hist[len(hist)-1].(map[string]any)["text"].(string)
	if !strings.Contains(last, "mengabulkan") {
		t.Errorf("riwayat tidak mencatat banding dikabulkan: %q", last)
	}
}
