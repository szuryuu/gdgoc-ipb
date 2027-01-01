package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/color"
	"io"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/genai"

	"saksiretur/internal/app/agent"
	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
	"saksiretur/internal/mock/api"
	"saksiretur/internal/mock/state"
	"saksiretur/internal/testdb"
	"saksiretur/seed"
	"saksiretur/web"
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
	r.Header.Set("X-Requested-With", "saksiretur")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r
}

func demoRegistryMockServer(t *testing.T, pool *pgxpool.Pool, mediaDir string) *httptest.Server {
	t.Helper()
	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	media, err := fs.Sub(seed.FS, "media")
	if err != nil {
		t.Fatal(err)
	}
	reg := state.NewRegistry(data, pool, time.Now)
	return httptest.NewServer(api.New(api.Config{PartnerID: partner, PartnerKey: key, Registry: reg, Media: media, MediaDir: mediaDir, DemoMode: true}))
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
	return newTestCaseEnvLimits(t, cap, 2)
}

func newTestCaseEnvLimits(t *testing.T, cap, shopCap int) (*env, string) {
	t.Helper()
	pool, dir := testdb.New(t), t.TempDir()
	m := demoMockServer(t, dir)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", DemoMode: true, DemoUploadDailyCap: cap, DemoUploadSessionDailyCap: shopCap, MediaDir: dir,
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

func newTestCaseEnvWithAnalyzeOnly(t *testing.T, analyzeOnly map[string]bool) (*env, string) {
	t.Helper()
	pool, dir := testdb.New(t), t.TempDir()
	m := demoMockServer(t, dir)
	queue := agent.NewQueue(&agent.Analyzer{Pool: pool, AnalyzeOnly: analyzeOnly})
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", DemoMode: true, DemoUploadDailyCap: 50, DemoUploadSessionDailyCap: 2, MediaDir: dir,
		MarketplaceBaseURL: m.URL, Analyzer: queue,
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
	cookies := e.login(t)
	shopID := e.shopID(t, cookies)
	if _, err := e.pool.Exec(t.Context(), `UPDATE shops SET demo=false WHERE id=$1`, shopID); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, cookies, []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 0, 0, 0, 0}))
	errorShape(t, rec, 404, "not_found")
}

func TestConnectedGoogleLikeShopCanCreateTestCaseUnderDemoModeAndKeepsCap(t *testing.T) {
	e, _ := newTestCaseEnvLimits(t, 10, 1)
	cookies := e.login(t)
	shopID := e.shopID(t, cookies)
	if _, err := e.pool.Exec(t.Context(), `UPDATE shops SET demo=false WHERE id=$1`, shopID); err != nil {
		t.Fatal(err)
	}
	video := []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}
	first := httptest.NewRecorder()
	e.h.ServeHTTP(first, testCaseRequestWithOrder(t, cookies, video, "GOOGLETEST001"))
	if first.Code != http.StatusCreated {
		t.Fatalf("Google shop case: %d %s", first.Code, first.Body)
	}
	second := httptest.NewRecorder()
	e.h.ServeHTTP(second, testCaseRequestWithOrder(t, cookies, video, "GOOGLETEST002"))
	assertUploadLimit(t, second, shopUploadLimitMsg(1))
}

func TestCreateTestCaseQueuesAfterTheBrowserLoadsIt(t *testing.T) {
	e, _ := newTestCaseEnvWithAnalyzeOnly(t, map[string]bool{"R-99": true})
	cookies := e.login(t)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequestWithOrder(t, cookies, []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, "2612230002TEST"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	caseID := out["case_id"]
	if caseID == "" {
		t.Fatal("case_id kosong")
	}
	// Browser langsung GET detail setelah POST; getCase sinkronisasi ulang lalu memanggil Queue.Enqueue.
	detail := e.do(http.MethodGet, "/api/cases/"+caseID, cookies, false)
	if detail.Code != http.StatusOK {
		t.Fatalf("get case: %d %s", detail.Code, detail.Body)
	}
	if got := decode(t, detail)["status"]; got != "checking" {
		t.Fatalf("kasus uji setelah GET detail berstatus %v, mau checking", got)
	}
	shopID := e.shopID(t, cookies)
	stored, err := store.New(e.pool).GetCase(context.Background(), store.GetCaseParams{ShopID: shopID, ID: caseID})
	if err != nil || stored.Status != "checking" {
		t.Fatalf("kasus uji tersimpan berstatus %q, mau checking: err=%v", stored.Status, err)
	}
	run, err := store.New(e.pool).GetRun(context.Background(), store.GetRunParams{ShopID: shopID, CaseID: caseID})
	if err != nil || run.Status != "queued" {
		t.Fatalf("kasus uji tidak tetap di antrean: status=%q err=%v", run.Status, err)
	}
}

// Antrean dibatasi 30 dtk per toko, tetapi kasus uji yang baru dibuat harus langsung muncul.
func TestCreateTestCaseAppearsInQueueWithinSyncInterval(t *testing.T) {
	e, _ := newTestCaseEnvWithAnalyzeOnly(t, map[string]bool{"R-99": true})
	cookies := e.login(t)
	if rec := e.do(http.MethodGet, "/api/cases", cookies, false); rec.Code != 200 {
		t.Fatalf("antrean awal: %d %s", rec.Code, rec.Body)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequestWithOrder(t, cookies, []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, "2612230003TEST"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	caseID := decode(t, rec)["case_id"].(string)
	queue := decode(t, e.do(http.MethodGet, "/api/cases", cookies, false))["cases"].([]any)
	for _, c := range queue {
		if c.(map[string]any)["id"] == caseID {
			return
		}
	}
	t.Fatalf("kasus uji %s tidak muncul di antrean: %v", caseID, queue)
}

type testcaseVideo struct{}

func (testcaseVideo) UploadVideo(context.Context, io.Reader, string, string) (agent.VideoUploadResult, error) {
	return agent.VideoUploadResult{Name: "files/testcase-video", URI: "https://files.example/testcase-video"}, nil
}

func (testcaseVideo) DeleteVideo(context.Context, string) error { return nil }

func TestCreateTestCaseResolvesEveryMockEndpointPerShopBeforeModel(t *testing.T) {
	pool, dir := testdb.New(t), t.TempDir()
	m := demoRegistryMockServer(t, pool, dir)
	defer m.Close()
	model := &scriptedModel{
		script: func(n int) string {
			if n == 2 {
				return `{"findings":[{"side":"buyer","text":"Video unboxing menunjukkan kondisi barang.","source":"video unboxing pembeli, detik 0:01","clarity":"high"}],"confidence":0.9}`
			}
			return `{"option":"partial","text":"Bukti pembeli tersedia untuk ditinjau. Menawarkan refund sebagian adalah pilihan yang terukur."}`
		},
		call: func(n int) *genai.FunctionCall {
			if n == 1 {
				return &genai.FunctionCall{Name: "evidence.open_buyer_evidence", Args: map[string]any{"name": "buyer.mp4"}}
			}
			return nil
		},
	}
	queue := agent.NewQueue(&agent.Analyzer{
		Pool: pool, Model: model, ModelName: "gemini-palsu", Video: testcaseVideo{},
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		OrdersFor: func(shopID string) orders.Client {
			return orders.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID})
		},
		BackoffBase: time.Millisecond, Sleep: func(time.Duration) {},
	})
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", DemoMode: true,
		DemoUploadDailyCap: 50, DemoUploadSessionDailyCap: 2, MediaDir: dir, MarketplaceBaseURL: m.URL, Analyzer: queue,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool, mock: m}
	cookies := e.login(t)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequestWithOrder(t, cookies, []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, "2612230002TEST"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	caseID := out["case_id"]
	if caseID == "" {
		t.Fatal("case_id kosong")
	}
	detail := decode(t, e.do(http.MethodGet, "/api/cases/"+caseID, cookies, false))
	returnSN, _ := detail["return_sn"].(string)
	shopID := e.shopID(t, cookies)
	if returnSN == "" || shopID == "" {
		t.Fatalf("detail kasus tidak lengkap: shop=%q return=%q", shopID, returnSN)
	}

	client := returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
	list, err := client.GetReturnList(context.Background(), returns.ListParams{})
	if err != nil || !containsReturn(list, returnSN) {
		t.Fatalf("daftar retur toko yang benar: err=%v return=%q list=%+v", err, returnSN, list)
	}
	got, err := client.GetReturnDetail(context.Background(), returnSN)
	if err != nil || got.ReturnSN != returnSN || len(got.Evidence) != 1 || got.Evidence[0].Name != "buyer.mp4" {
		t.Fatalf("detail retur toko yang benar: err=%v detail=%+v", err, got)
	}
	file, err := client.GetEvidenceFile(context.Background(), returnSN, "buyer.mp4")
	if err != nil {
		t.Fatalf("bukti toko yang benar: %v", err)
	}
	file.Body.Close()

	other := returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID + "-lain"}, nil)
	otherList, err := other.GetReturnList(context.Background(), returns.ListParams{})
	if err != nil || containsReturn(otherList, returnSN) {
		t.Fatalf("daftar retur bocor ke toko lain: err=%v list=%+v", err, otherList)
	}
	if _, err := other.GetReturnDetail(context.Background(), returnSN); marketplaceStatus(err) != http.StatusBadRequest {
		t.Fatalf("detail toko lain: err=%v, want HTTP 400", err)
	}
	if file, err := other.GetEvidenceFile(context.Background(), returnSN, "buyer.mp4"); err == nil {
		file.Body.Close()
		t.Fatal("bukti toko lain terbaca")
	} else if marketplaceStatus(err) != http.StatusNotFound {
		t.Fatalf("bukti toko lain: err=%v, want HTTP 404", err)
	}

	var stored store.Case
	var ran bool
	for i := 0; i < 20; i++ {
		if !queue.RunOne(context.Background()) {
			break
		}
		ran = true
		stored, err = store.New(pool).GetCase(context.Background(), store.GetCaseParams{ShopID: shopID, ID: caseID})
		if err != nil || stored.Status != "checking" {
			break
		}
	}
	if !ran {
		t.Fatal("worker tidak menjalankan kasus uji")
	}
	if err != nil {
		t.Fatalf("baca kasus sesudah worker: status=%q err=%v", stored.Status, err)
	}
	if model.calls() == 0 {
		t.Fatalf("model fake tidak dipanggil setelah pengambilan data berhasil: status=%q", stored.Status)
	}
	trace, err := store.New(pool).ListTrace(context.Background(), store.ListTraceParams{ShopID: shopID, CaseID: caseID})
	if err != nil {
		t.Fatal(err)
	}
	fetchDone := map[string]bool{}
	for _, step := range trace {
		switch step.Label {
		case "Sinkronkan detail retur", "Sinkronkan data pesanan", "Sinkronkan daftar bukti pembeli":
			if step.Status != "done" {
				t.Fatalf("langkah pengambilan data gagal: %+v", step)
			}
			fetchDone[step.Label] = true
		}
	}
	if len(fetchDone) != 3 {
		t.Fatalf("langkah pengambilan data tidak lengkap: %+v", trace)
	}
}

func containsReturn(list []returns.Return, want string) bool {
	for _, r := range list {
		if r.ReturnSN == want {
			return true
		}
	}
	return false
}

func marketplaceStatus(err error) int {
	var me *marketplace.Error
	if errors.As(err, &me) {
		return me.Status
	}
	return 0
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

func TestCreateTestCaseMediaSurvivesMockRestart(t *testing.T) {
	pool, dir := testdb.New(t), t.TempDir()
	m1 := demoRegistryMockServer(t, pool, dir)
	defer m1.Close()
	mockURL := m1.URL
	model := &scriptedModel{script: func(n int) string {
		if n%2 == 1 {
			return `{"findings":[{"side":"seller","text":"Video packing menunjukkan paket disiapkan.","source":"video packing","clarity":"high"}],"confidence":0.9}`
		}
		return `{"option":"partial","text":"Video packing tersedia untuk ditinjau. Menawarkan refund sebagian adalah pilihan yang terukur."}`
	}}
	verifier := approval.NewStore(pool, 30*time.Minute)
	queue := agent.NewQueue(&agent.Analyzer{
		Pool: pool, Model: model, ModelName: "gemini-palsu", MediaDir: "",
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(mockURL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		OrdersFor: func(shopID string) orders.Client {
			return orders.NewMockClient(mockURL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID})
		},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), CallTimeout: 5 * time.Second,
		BackoffBase: time.Millisecond, Sleep: func(time.Duration) {},
	})
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", DemoMode: true, DemoUploadDailyCap: 10, DemoUploadSessionDailyCap: 2, MediaDir: dir,
		MarketplaceBaseURL: m1.URL, Analyzer: queue, ApprovalVerifier: verifier,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(mockURL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, verifier)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	cookies := (&env{h: h, pool: pool}).login(t)
	packing := []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'p', 'a', 'c', 'k'}
	create := httptest.NewRecorder()
	h.ServeHTTP(create, testCaseRequestWithPacking(t, cookies, packing, "UJIPESAN-RESTART", "asli.mp4", packing))
	if create.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", create.Code, create.Body)
	}
	var out map[string]string
	if err := json.Unmarshal(create.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	caseID := out["case_id"]
	if caseID == "" {
		t.Fatal("case_id kosong")
	}
	if !queue.RunOne(context.Background()) {
		t.Fatal("analisis pertama tidak dijalankan")
	}

	m1.Close()
	m2 := demoRegistryMockServer(t, pool, dir)
	defer m2.Close()
	mockURL = m2.URL

	req := httptest.NewRequest(http.MethodGet, "/api/cases/"+caseID+"/media/packing.mp4", nil)
	req.Header.Set("Range", "bytes=4-7")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	media := httptest.NewRecorder()
	h.ServeHTTP(media, req)
	if media.Code != http.StatusPartialContent || media.Body.String() != "ftyp" || media.Header().Get("Content-Range") != "bytes 4-7/12" {
		t.Fatalf("media setelah restart: status=%d body=%q range=%q", media.Code, media.Body, media.Header().Get("Content-Range"))
	}

	// Recheck sesudah restart membaca ulang bukti dari registry mock yang baru.
	beforeRecheck := model.calls()
	if rec := (&env{h: h, pool: pool}).do(http.MethodPost, "/api/cases/"+caseID+"/recheck", cookies, true); rec.Code != http.StatusAccepted {
		t.Fatalf("recheck setelah restart: %d %s", rec.Code, rec.Body)
	}
	if !queue.RunOne(context.Background()) || model.calls() <= beforeRecheck {
		t.Fatalf("analisis ulang tidak membaca bukti setelah restart: before=%d after=%d", beforeRecheck, model.calls())
	}

	// Sinkronisasi ulang sesudah restart tetap melihat metadata bukti yang dipersist.
	if rec := (&env{h: h, pool: pool}).do(http.MethodGet, "/api/cases", cookies, false); rec.Code != http.StatusOK {
		t.Fatalf("sync setelah restart: %d %s", rec.Code, rec.Body)
	}

	// Jalur G2 sesudah restart memakai return dan bukti yang sama dari registry mock baru.
	framesDir := filepath.Join(dir, "frames", caseID)
	if err := os.MkdirAll(framesDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"f1.jpg", "f2.jpg"} {
		if err := os.WriteFile(filepath.Join(framesDir, name), frameJPEG(color.RGBA{R: 0x55, G: 0x55, B: 0x55, A: 0xff}), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(context.Background(), `UPDATE cases SET status = 'needs_decision', revision = 1, analysis = $1, suggestion = $2 WHERE id = $3`,
		disputeAnalysisJSON(caseID), `{"option":"dispute","label":"Ajukan banding","reason":"Video packing mendukung banding."}`, caseID); err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool, media: dir}
	approvalRec, approvalBody := createDispute(t, e, cookies, caseID, []map[string]string{{"at": "0:14", "source": "seller"}, {"at": "0:03", "source": "buyer"}})
	if approvalRec.Code != http.StatusOK {
		t.Fatalf("buat approval G2 setelah restart: %d %s", approvalRec.Code, approvalRec.Body)
	}
	approved := approveAction(t, e, cookies, approvalBody["id"].(string), approvalBody["payload_hash"].(string))
	if approved.Code != http.StatusOK {
		t.Fatalf("kirim G2 setelah restart: %d %s", approved.Code, approved.Body)
	}
}

func syntheticVideo(size int) []byte {
	data := bytes.Repeat([]byte{0xa5}, size)
	copy(data[4:8], []byte("ftyp"))
	copy(data[8:12], []byte("isom"))
	return data
}

func TestLargeDemoEvidenceRangesProxyWithoutBuffering(t *testing.T) {
	e, _ := newTestCaseEnv(t)
	cookies := e.login(t)
	const size = 20 << 20
	create := httptest.NewRecorder()
	e.h.ServeHTTP(create, testCaseRequest(t, cookies, syntheticVideo(size)))
	if create.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", create.Code, create.Body)
	}
	var out map[string]string
	if err := json.Unmarshal(create.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	caseID := out["case_id"]

	getMedia := func(rangeHeader string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/cases/"+caseID+"/media/buyer.mp4", nil)
		if rangeHeader != "" {
			req.Header.Set("Range", rangeHeader)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		return rec
	}
	first := getMedia("bytes=0-1023")
	if first.Code != http.StatusPartialContent || first.Header().Get("Content-Length") != "1024" || first.Header().Get("Content-Range") != "bytes 0-1023/20971520" || first.Header().Get("Accept-Ranges") != "bytes" || first.Body.Len() != 1024 {
		t.Fatalf("range awal: status=%d length=%q range=%q accept=%q body=%d", first.Code, first.Header().Get("Content-Length"), first.Header().Get("Content-Range"), first.Header().Get("Accept-Ranges"), first.Body.Len())
	}
	middle := getMedia("bytes=1048576-1049599")
	if middle.Code != http.StatusPartialContent || middle.Header().Get("Content-Length") != "1024" || middle.Header().Get("Content-Range") != "bytes 1048576-1049599/20971520" || middle.Body.Len() != 1024 {
		t.Fatalf("range tengah: status=%d length=%q range=%q body=%d", middle.Code, middle.Header().Get("Content-Length"), middle.Header().Get("Content-Range"), middle.Body.Len())
	}
	full := getMedia("")
	if full.Code != http.StatusOK || full.Header().Get("Content-Length") != "20971520" || full.Body.Len() != size {
		t.Fatalf("tanpa range: status=%d length=%q body=%d", full.Code, full.Header().Get("Content-Length"), full.Body.Len())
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
	if !strings.Contains(rec.Body.String(), "Tokomu sudah memakai 2 dari 2 unggahan hari ini. Coba lagi dalam") {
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
