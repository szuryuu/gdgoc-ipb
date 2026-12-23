package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"returjaga/internal/app/httpapi"
	"returjaga/internal/app/marketplace"
	"returjaga/internal/app/returns"
	"returjaga/internal/mock/api"
	"returjaga/internal/mock/state"
	"returjaga/internal/testdb"
	"returjaga/seed"
	"returjaga/web"
)

func testCaseRequest(t *testing.T, cookies []*http.Cookie, buyer []byte) *http.Request {
	return testCaseRequestWithOrder(t, cookies, buyer, "UJIPESAN01")
}

func testCaseRequestWithOrder(t *testing.T, cookies []*http.Cookie, buyer []byte, order string) *http.Request {
	return testCaseRequestWithVideoName(t, cookies, buyer, order, "asli.mp4")
}

func testCaseRequestWithVideoName(t *testing.T, cookies []*http.Cookie, buyer []byte, order, videoName string) *http.Request {
	return testCaseRequestWithPacking(t, cookies, buyer, order, videoName, nil)
}

func testCaseRequestWithPacking(t *testing.T, cookies []*http.Cookie, buyer []byte, order, videoName string, packing []byte) *http.Request {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	for k, v := range map[string]string{"item_name": "Botol uji", "order_sn": order, "reason": "ITEM_DAMAGED", "complaint": "Barang retak", "price": "89000"} {
		_ = m.WriteField(k, v)
	}
	p, _ := m.CreateFormFile("buyer_video", videoName)
	_, _ = p.Write(buyer)
	if packing != nil {
		p, _ = m.CreateFormFile("packing_video", "packing.mp4")
		_, _ = p.Write(packing)
	}
	_ = m.Close()
	r := httptest.NewRequest(http.MethodPost, "/api/test-cases", &b)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.Header.Set("X-Requested-With", "clockwork")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r
}

func demoMockServer(t *testing.T, mediaDir string) *httptest.Server {
	t.Helper()
	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	st, err := state.Load(data, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	media, err := fs.Sub(seed.FS, "media")
	if err != nil {
		t.Fatal(err)
	}
	m := httptest.NewServer(api.New(api.Config{PartnerID: partner, PartnerKey: key, Store: st, Media: media, MediaDir: mediaDir, DemoMode: true}))
	t.Cleanup(m.Close)
	return m
}

func newTestCaseEnv(t *testing.T) (*env, string) {
	return newTestCaseEnvCap(t, 10)
}

func newTestCaseEnvCap(t *testing.T, cap int) (*env, string) {
	t.Helper()
	pool, dir := testdb.New(t), t.TempDir()
	m := demoMockServer(t, dir)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", DemoMode: true, DemoUploadDailyCap: cap, MediaDir: dir,
		MarketplaceBaseURL: m.URL,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &env{h: h, pool: pool, mock: m}, dir
}

func TestTestCaseDisabledUnlessDemoMode(t *testing.T) {
	e := newEnv(t, "http")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, e.login(t), []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 0, 0, 0, 0}))
	errorShape(t, rec, 404, "not_found")
}

func TestCreateTestCaseRegistersMockThenSyncs(t *testing.T) {
	e, dir := newTestCaseEnv(t)
	cookies := e.login(t)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, cookies, []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var out map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	id := out["case_id"]
	if id == "" {
		t.Fatal("case_id kosong")
	}
	caseRec := e.do(http.MethodGet, "/api/cases/"+id, cookies, false)
	if caseRec.Code != http.StatusOK {
		t.Fatalf("get case: %d %s", caseRec.Code, caseRec.Body)
	}
	var detail map[string]any
	_ = json.Unmarshal(caseRec.Body.Bytes(), &detail)
	returnSN, _ := detail["return_sn"].(string)
	if !strings.HasPrefix(returnSN, "DEMO-MOCK-") {
		t.Fatalf("return_sn=%q, kasus harus berasal dari mock", returnSN)
	}
	if _, err := os.Stat(filepath.Join(dir, "mock", e.shopID(t, cookies), returnSN, "buyer.mp4")); err != nil {
		t.Fatalf("unggahan tidak disimpan mock: %v", err)
	}
	mediaReq := httptest.NewRequest(http.MethodGet, "/api/cases/"+id+"/media/buyer.mp4", nil)
	mediaReq.Header.Set("Range", "bytes=4-7")
	for _, c := range cookies {
		mediaReq.AddCookie(c)
	}
	mediaRec := httptest.NewRecorder()
	e.h.ServeHTTP(mediaRec, mediaReq)
	if mediaRec.Code != http.StatusPartialContent || mediaRec.Header().Get("Content-Range") != "bytes 4-7/12" {
		t.Fatalf("media mock range: %d %q", mediaRec.Code, mediaRec.Header().Get("Content-Range"))
	}
}

func TestCreateTestCaseShowsPackingEvidence(t *testing.T) {
	e, dir := newTestCaseEnv(t)
	cookies := e.login(t)
	packing := []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'p', 'a', 'c', 'k'}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequestWithPacking(t, cookies, packing, "UJIPESAN09", "asli.mp4", packing))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var out map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	id := out["case_id"]
	detail := decode(t, e.do(http.MethodGet, "/api/cases/"+id, cookies, false))
	seller := detail["evidence"].(map[string]any)["seller"].(map[string]any)
	if seller["media"] != "/api/cases/"+id+"/media/packing.mp4" {
		t.Fatalf("evidence.seller = %v", seller)
	}
	shopID := e.shopID(t, cookies)
	returnSN := detail["return_sn"].(string)
	if _, err := os.Stat(filepath.Join(dir, "mock", shopID, returnSN, "packing.mp4")); err != nil {
		t.Fatalf("packing tidak tersimpan sebagai bukti kasus: %v", err)
	}
	for _, name := range []string{"buyer.mp4", "packing.mp4"} {
		req := httptest.NewRequest(http.MethodGet, "/api/cases/"+id+"/media/"+name, nil)
		req.Header.Set("Range", "bytes=0-1023")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		media := httptest.NewRecorder()
		e.h.ServeHTTP(media, req)
		if media.Code != http.StatusPartialContent || media.Header().Get("Content-Type") != "video/mp4" {
			t.Fatalf("media %s: status=%d content-type=%q", name, media.Code, media.Header().Get("Content-Type"))
		}
	}
	if err := os.Remove(filepath.Join(dir, "mock", shopID, returnSN, "packing.mp4")); err != nil {
		t.Fatal(err)
	}
	errorShape(t, e.do(http.MethodGet, "/api/cases/"+id+"/media/packing.mp4", cookies, false), http.StatusNotFound, "not_found")
}

func TestCaseFrameRequiresCaseSessionAndSupportsRange(t *testing.T) {
	e, dir := newTestCaseEnv(t)
	cookies := e.login(t)
	create := httptest.NewRecorder()
	e.h.ServeHTTP(create, testCaseRequest(t, cookies, []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}))
	var out map[string]string
	_ = json.Unmarshal(create.Body.Bytes(), &out)
	id := out["case_id"]
	frameDir := filepath.Join(dir, "frames", id)
	if err := os.MkdirAll(frameDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(frameDir, "frame.jpg"), []byte("jpeg-preview"), 0600); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/cases/"+id+"/frames/frame.jpg", nil)
	req.Header.Set("Range", "bytes=0-3")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("frame: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func demoUploadCounts(t *testing.T, e *env, cookies []*http.Cookie) (session, global int) {
	t.Helper()
	shopID := e.shopID(t, cookies)
	if err := e.pool.QueryRow(t.Context(), `SELECT COALESCE((SELECT count FROM demo_upload_usage WHERE shop_id = $1 ORDER BY day DESC LIMIT 1), 0), COALESCE((SELECT count FROM demo_upload_global_usage ORDER BY day DESC LIMIT 1), 0)`, shopID).Scan(&session, &global); err != nil {
		t.Fatal(err)
	}
	return session, global
}

func TestDemoTestCaseInvalidUploadDoesNotConsumeSlot(t *testing.T) {
	e, _ := newTestCaseEnvCap(t, 10)
	cookies := e.login(t)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequestWithVideoName(t, cookies, []byte("not a video"), "UJIPESAN01", "asli.txt"))
	errorShape(t, rec, http.StatusUnsupportedMediaType, "unsupported_media")
	session, global := demoUploadCounts(t, e, cookies)
	if session != 0 || global != 0 {
		t.Fatalf("unggahan tipe salah mengurangi slot: session=%d global=%d", session, global)
	}

	rec = httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequestWithVideoName(t, cookies, bytes.Repeat([]byte("x"), (100<<20)+1), "UJIPESAN02", "besar.mp4"))
	errorShape(t, rec, http.StatusRequestEntityTooLarge, "file_too_large")
	session, global = demoUploadCounts(t, e, cookies)
	if session != 0 || global != 0 {
		t.Fatalf("unggahan terlalu besar mengurangi slot: session=%d global=%d", session, global)
	}
}

func TestDemoTestCasePreGeminiFailureRefundsSlot(t *testing.T) {
	e, _ := newTestCaseEnvCap(t, 10)
	cookies := e.login(t)
	e.mock.Close()
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, cookies, []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}))
	errorShape(t, rec, http.StatusBadGateway, "marketplace_error")
	session, global := demoUploadCounts(t, e, cookies)
	if session != 0 || global != 0 {
		t.Fatalf("gagal sebelum Gemini tidak mengembalikan slot: session=%d global=%d", session, global)
	}
}

func TestDemoTestCaseSuccessConsumesOneSlot(t *testing.T) {
	e, _ := newTestCaseEnvCap(t, 10)
	cookies := e.login(t)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, cookies, []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("unggahan sukses: %d %s", rec.Code, rec.Body)
	}
	session, global := demoUploadCounts(t, e, cookies)
	if session != 1 || global != 1 {
		t.Fatalf("unggahan sukses tidak mengurangi satu slot: session=%d global=%d", session, global)
	}
}

func TestDemoTestCaseUploadLimitPerSession(t *testing.T) {
	e, _ := newTestCaseEnvCap(t, 10)
	cookies := e.login(t)
	video := []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, testCaseRequestWithOrder(t, cookies, video, "UJIPESAN0"+string(rune('2'+i))))
		if rec.Code != http.StatusCreated {
			t.Fatalf("unggahan ke-%d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, cookies, video))
	errorShape(t, rec, http.StatusTooManyRequests, "demo_upload_limit")
	if !strings.Contains(rec.Body.String(), "Batas unggah hari ini sudah tercapai. Coba kasus contoh di toko ini, atau kembali besok.") {
		t.Errorf("pesan batas unggah tidak sesuai: %s", rec.Body)
	}
}

func TestDemoTestCaseUploadGlobalLimit(t *testing.T) {
	e, _ := newTestCaseEnvCap(t, 1)
	video := []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}
	cookiesA := e.login(t)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, cookiesA, video))
	if rec.Code != http.StatusCreated {
		t.Fatalf("unggahan pertama: %d %s", rec.Code, rec.Body)
	}
	cookiesB := e.login(t)
	rec = httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequestWithOrder(t, cookiesB, video, "UJIPESAN02"))
	errorShape(t, rec, http.StatusTooManyRequests, "demo_upload_limit")
}

func TestCreateTestCaseRejectsNonVideo(t *testing.T) {
	e, _ := newTestCaseEnv(t)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, e.login(t), []byte("bukan video")))
	errorShape(t, rec, http.StatusUnsupportedMediaType, "unsupported_media")
}
