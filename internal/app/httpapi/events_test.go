package httpapi_test

// Tes SSE: langkah trace terkirim berurutan (snapshot dulu, lalu langkah baru), ditutup event done.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/genai"

	"saksiretur/internal/app/agent"
	"saksiretur/internal/app/casesync"
	"saksiretur/internal/app/events"
	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
	"saksiretur/internal/platform"
	"saksiretur/internal/testdb"
	"saksiretur/web"
)

type scriptedModel struct {
	mu     sync.Mutex
	n      int
	script func(n int) string
	call   func(n int) *genai.FunctionCall
}

func (f *scriptedModel) Generate(_ context.Context, _ string, _ []*genai.Content, _ *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	if f.script == nil {
		return nil, errors.New("script kosong")
	}
	part := &genai.Part{Text: f.script(f.n)}
	if f.call != nil {
		if call := f.call(f.n); call != nil {
			part = &genai.Part{FunctionCall: call}
		}
	}
	return &genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{{Content: &genai.Content{Role: "model", Parts: []*genai.Part{part}}}},
	}, nil
}

func (f *scriptedModel) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

// gateModel menahan panggilan model pertama sampai release ditutup, supaya tes bisa
// membatalkan request di tengah analisis yang benar-benar sedang berjalan.
type gateModel struct {
	*scriptedModel
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (m *gateModel) Generate(ctx context.Context, prompt string, contents []*genai.Content, cfg *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	m.once.Do(func() { close(m.started) })
	<-m.release
	return m.scriptedModel.Generate(ctx, prompt, contents, cfg)
}

// Membatalkan request (pindah halaman/menutup tab) di tengah analisis tidak boleh menghentikan
// pemeriksaan: pekerja analisis memakai context sendiri, dan pembatalan klien bukan error di log.
func TestAnalysisFinishesWhenRequestCanceled(t *testing.T) {
	pool := testdb.New(t)
	m := mockServer(t, nil)
	// Mock lambat: request baca yang dibatalkan benar-benar berhenti di tengah sinkron.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		m.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(slow.Close)

	fm := &scriptedModel{script: func(n int) string {
		if n == 1 {
			b, _ := json.Marshal(map[string]any{"findings": []map[string]any{
				{"side": "buyer", "text": "Foto hanya memperlihatkan botol", "source": "foto pembeli 1", "clarity": "medium"},
			}, "confidence": 0.8})
			return string(b)
		}
		b, _ := json.Marshal(map[string]string{"option": "partial", "text": "Bukti pembeli belum cukup kuat dan tidak ada video packing. Menawarkan refund sebagian paling cepat selesai."})
		return string(b)
	}}
	gm := &gateModel{scriptedModel: fm, started: make(chan struct{}), release: make(chan struct{})}

	var logBuf bytes.Buffer
	apiLog := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	hub := events.NewHub()
	queue := agent.NewQueue(&agent.Analyzer{
		Pool:      pool,
		Model:     gm,
		ModelName: "gemini-uji",
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(slow.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		OrdersFor: func(shopID string) orders.Client {
			return orders.NewMockClient(slow.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID})
		},
		Hub:         hub,
		Log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		CallTimeout: 5 * time.Second,
		BackoffBase: time.Millisecond,
		Sleep:       func(time.Duration) {},
		AnalyzeOnly: map[string]bool{},
	})
	slowReturnsFor := func(shopID string) returns.Client {
		return returns.NewMockClient(slow.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
	}
	var skew atomic.Int64 // detik; memajukan jam sinkron supaya batas 30 dtk antrean tidak melewati sinkron lambat
	h, err := httpapi.New(httpapi.Deps{
		Static:     web.FS,
		Pool:       pool,
		ReturnsFor: slowReturnsFor,
		Syncer: &casesync.Syncer{Pool: pool, ReturnsFor: slowReturnsFor, Now: func() time.Time {
			return time.Now().Add(time.Duration(skew.Load()) * time.Second)
		}},
		MarketplaceBaseURL: m.URL,
		MarketplaceShopID:  "2000001",
		WebAPIMode:         "http",
		SessionSecret:      "rahasia-uji",
		Log:                apiLog,
		Analyzer:           queue,
		Events:             hub,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	// Masuk toko demo dan sinkron tanpa pembatalan: kasus masuk antrean analisis.
	demoReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/session/demo", nil)
	demoReq.Header.Set("X-Requested-With", "saksiretur")
	resp, err := http.DefaultClient.Do(demoReq)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("login demo: %v %v", err, resp.StatusCode)
	}
	cookies := resp.Cookies()
	syncReq, _ := http.NewRequest("GET", srv.URL+"/api/cases", nil)
	for _, c := range cookies {
		syncReq.AddCookie(c)
	}
	if r, err := http.DefaultClient.Do(syncReq); err != nil || r.StatusCode != 200 {
		t.Fatalf("sinkron: %v %v", err, r.StatusCode)
	}

	// Pekerja analisis berjalan dengan context sendiri (di produksi: context server), bukan context request.
	workerCtx, cancelWorker := context.WithCancel(context.Background())
	defer cancelWorker()
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); queue.RunOne(workerCtx) }()

	// Tunggu analisis benar-benar berjalan (panggilan model pertama sedang ditahan).
	select {
	case <-gm.started:
	case <-time.After(10 * time.Second):
		t.Fatal("analisis tidak mulai")
	}

	// Tutup tab di tengah analisis: batalkan aliran SSE kasus.
	streamCtx, cancelStream := context.WithCancel(context.Background())
	streamReq, _ := http.NewRequestWithContext(streamCtx, "GET", srv.URL+"/api/cases/R-01/events", nil)
	for _, c := range cookies {
		streamReq.AddCookie(c)
	}
	stream, err := http.DefaultClient.Do(streamReq)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Body.Read(make([]byte, 1)); err != nil {
		t.Fatalf("aliran SSE tidak terbuka: %v", err)
	}
	cancelStream()
	_ = stream.Body.Close()

	// Batalkan juga request baca antrean di tengah sinkron (mock lambat menahan handler).
	skew.Add(31)
	reqCtx, cancelReq := context.WithCancel(context.Background())
	cancReq, _ := http.NewRequestWithContext(reqCtx, "GET", srv.URL+"/api/cases", nil)
	for _, c := range cookies {
		cancReq.AddCookie(c)
	}
	errc := make(chan error, 1)
	go func() {
		_, err := http.DefaultClient.Do(cancReq)
		errc <- err
	}()
	time.Sleep(50 * time.Millisecond) // di tengah sinkron yang butuh 150 ms
	cancelReq()
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Fatalf("request baca: %v, want context.Canceled", err)
	}

	// Lepaskan model: analisis harus tetap selesai walau request sudah dibatalkan.
	close(gm.release)
	select {
	case <-workerDone:
	case <-time.After(10 * time.Second):
		t.Fatal("analisis tidak selesai setelah request dibatalkan")
	}
	c, err := store.New(pool).GetCase(context.Background(), store.GetCaseParams{ShopID: shopIDFromCookies(t, srv, cookies), ID: "R-01"})
	if err != nil || c.Status != "needs_decision" {
		t.Fatalf("kasus R-01: %v status=%q, want needs_decision", err, c.Status)
	}

	// Pembatalan klien bukan error: tidak boleh ada ERROR "baca kasus", hanya debug.
	logs := logBuf.String()
	if strings.Contains(logs, `level=ERROR msg="baca kasus"`) {
		t.Errorf("context.Canceled dicatat sebagai error:\n%s", logs)
	}
	if !strings.Contains(logs, `level=DEBUG msg="baca kasus"`) || !strings.Contains(logs, `err="context canceled"`) {
		t.Errorf("pembatalan klien harus turun ke debug:\n%s", logs)
	}
}

func shopIDFromCookies(t *testing.T, srv *httptest.Server, cookies []*http.Cookie) string {
	t.Helper()
	req, _ := http.NewRequest("GET", srv.URL+"/api/session", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("ambil sesi: %v %v", err, resp.StatusCode)
	}
	defer resp.Body.Close()
	var body struct {
		Shop struct {
			ID string `json:"id"`
		} `json:"shop"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Shop.ID
}

func TestCaseEventsStreamsOrderedSteps(t *testing.T) {
	pool := testdb.New(t)
	m := mockServer(t, nil)
	fm := &scriptedModel{script: func(n int) string {
		if n == 1 {
			b, _ := json.Marshal(map[string]any{"findings": []map[string]any{
				{"side": "buyer", "text": "Foto hanya memperlihatkan botol", "source": "foto pembeli 1", "clarity": "medium"},
			}, "confidence": 0.8})
			return string(b)
		}
		b, _ := json.Marshal(map[string]string{"option": "partial", "text": "Bukti pembeli belum cukup kuat dan tidak ada video packing. Menawarkan refund sebagian paling cepat selesai."})
		return string(b)
	}}
	hub := events.NewHub()
	queue := agent.NewQueue(&agent.Analyzer{
		Pool:      pool,
		Model:     fm,
		ModelName: "gemini-uji",
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		OrdersFor: func(shopID string) orders.Client {
			return orders.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID})
		},
		Hub:         hub,
		Log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		CallTimeout: 5 * time.Second,
		BackoffBase: time.Millisecond,
		Sleep:       func(time.Duration) {},
		AnalyzeOnly: map[string]bool{},
	})
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS,
		Pool:   pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		MarketplaceBaseURL: m.URL,
		MarketplaceShopID:  "2000001",
		WebAPIMode:         "http",
		SessionSecret:      "rahasia-uji",
		DemoMode:           true,
		Analyzer:           queue,
		Events:             hub,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	// Masuk sebagai toko demo, lalu sinkron (kasus masuk antrean analisis).
	demoReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/session/demo", nil)
	demoReq.Header.Set("X-Requested-With", "saksiretur")
	resp, err := http.DefaultClient.Do(demoReq)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("login demo: %v %v", err, resp.StatusCode)
	}
	cookies := resp.Cookies()
	// Ambil shopID dari sesi untuk query DB langsung.
	sessReq, _ := http.NewRequest("GET", srv.URL+"/api/session", nil)
	for _, c := range cookies {
		sessReq.AddCookie(c)
	}
	sessResp, err := http.DefaultClient.Do(sessReq)
	if err != nil || sessResp.StatusCode != 200 {
		t.Fatalf("ambil sesi: %v %v", err, sessResp.StatusCode)
	}
	var sessBody struct {
		Shop struct {
			ID string `json:"id"`
		} `json:"shop"`
	}
	_ = json.NewDecoder(sessResp.Body).Decode(&sessBody)
	_ = sessResp.Body.Close()
	shopID := sessBody.Shop.ID

	req, _ := http.NewRequest("GET", srv.URL+"/api/cases", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	if r, err := http.DefaultClient.Do(req); err != nil || r.StatusCode != 200 {
		t.Fatalf("sinkron: %v", err)
	}

	// Buktikan kasus R-01 mengantre untuk analisis.
	run, err := store.New(pool).GetRun(context.Background(), store.GetRunParams{ShopID: shopID, CaseID: "R-01"})
	if err != nil || run.Status != "queued" {
		t.Fatalf("R-01 harus queued: %v %v", run, err)
	}

	// Buka aliran SSE, lalu jalankan pemeriksaan sambil membaca kejadian.
	req, _ = http.NewRequest("GET", srv.URL+"/api/cases/R-01/events", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	stream, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if ct := stream.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content-type %q", ct)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		queue.RunOne(context.Background())
	}()

	type seen struct{ stage, step, attempt int }
	order := []seen{}
	sc := bufio.NewScanner(stream.Body)
	var event string
	gotDone := false
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "event: ") {
			event = strings.TrimPrefix(line, "event: ")
			continue
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var step map[string]any
		switch event {
		case "trace":
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &step); err != nil {
				t.Fatalf("data trace bukan JSON: %v", err)
			}
			cur := seen{int(step["stage"].(float64)), int(step["step"].(float64)), int(step["attempt"].(float64))}
			// Urutan langkah tidak pernah mundur (stage, step).
			if n := len(order); n > 0 {
				prev := order[n-1]
				if cur.stage < prev.stage || (cur.stage == prev.stage && cur.step < prev.step) {
					t.Errorf("langkah mundur: %v setelah %v", cur, prev)
				}
			}
			order = append(order, cur)
		case "done":
			var d map[string]string
			_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &d)
			if d["status"] != "needs_decision" {
				t.Errorf("done %v, mau needs_decision", d)
			}
			gotDone = true
		case "failed":
			t.Fatalf("pemeriksaan gagal padahal model palsu menjawab sah: %s", line)
		}
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("pemeriksaan tidak selesai")
	}
	if !gotDone {
		t.Fatal("event done tidak terkirim")
	}
	if len(order) < 5 {
		t.Errorf("langkah %d, mau minimal 5 (3 baca + analisis + ringkasan)", len(order))
	}
	// Tiap langkah melewati status running sebelum selesai: snapshot + kejadian live sudah mencakup
	// statusnya; pastikan tidak ada langkah berstatus kosong di database.
	rows, _ := store.New(pool).ListTrace(context.Background(), store.ListTraceParams{ShopID: shopID, CaseID: "R-01"})
	for _, r := range rows {
		if r.Status == "" {
			t.Error("langkah tanpa status di database")
		}
	}
	c, err := store.New(pool).GetCase(context.Background(), store.GetCaseParams{ShopID: shopID, ID: "R-01"})
	if err != nil || c.Status != "needs_decision" {
		t.Fatalf("kasus R-01: %v %v", c, err)
	}

	// Toko Google-like yang tetap terhubung boleh recheck selama DEMO_MODE aktif.
	if _, err := pool.Exec(context.Background(), `UPDATE shops SET demo=false WHERE id=$1`, shopID); err != nil {
		t.Fatal(err)
	}
	// Kasus kembali ke checking dan masuk antrean.
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/cases/R-01/recheck", nil)
	req.Header.Set("X-Requested-With", "saksiretur")
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	if r, err := http.DefaultClient.Do(req); err != nil || r.StatusCode != 202 {
		t.Fatalf("recheck demo: %v %v", err, r.StatusCode)
	}
	c, err = store.New(pool).GetCase(context.Background(), store.GetCaseParams{ShopID: shopID, ID: "R-01"})
	if err != nil || c.Status != "checking" || len(c.Analysis) != 0 {
		t.Fatalf("setelah recheck: %v %v analysis=%s", c.Status, err, c.Analysis)
	}
	run, err = store.New(pool).GetRun(context.Background(), store.GetRunParams{ShopID: shopID, CaseID: "R-01"})
	if err != nil || run.Status != "queued" {
		t.Fatalf("setelah recheck run: %v %v", run.Status, err)
	}
}

// Server berhenti: aliran SSE kasus yang masih terbuka harus selesai, tidak menunggu klien putus.
func TestCaseEventsEndWhenServerShutsDown(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false) // sinkron
	if _, err := e.pool.Exec(context.Background(), `UPDATE cases SET status = 'checking' WHERE id = 'R-01'`); err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	srv := httptest.NewUnstartedServer(e.h)
	srv.Config.BaseContext = func(net.Listener) context.Context {
		return platform.WithShutdownSignal(context.Background(), stop)
	}
	srv.Start()
	defer srv.Close()

	req, _ := http.NewRequest("GET", srv.URL+"/api/cases/R-01/events", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("SSE: %d", resp.StatusCode)
	}
	done := make(chan error, 1)
	go func() { _, err := io.Copy(io.Discard, resp.Body); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("aliran berakhir sebelum shutdown: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	close(stop)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("aliran harus berakhir bersih: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("aliran SSE tidak selesai saat server berhenti")
	}
}
