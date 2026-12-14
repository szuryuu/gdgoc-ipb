package httpapi_test

// Tes SSE: langkah trace terkirim berurutan (snapshot dulu, lalu langkah baru), ditutup event done.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/genai"

	"returjaga/internal/app/agent"
	"returjaga/internal/app/events"
	"returjaga/internal/app/httpapi"
	"returjaga/internal/app/marketplace"
	"returjaga/internal/app/orders"
	"returjaga/internal/app/returns"
	"returjaga/internal/app/store"
	"returjaga/internal/testdb"
	"returjaga/web"
)

type scriptedModel struct {
	mu     sync.Mutex
	n      int
	script func(n int) string
}

func (f *scriptedModel) Generate(_ context.Context, _ string, _ []*genai.Content, _ *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	if f.script == nil {
		return nil, errors.New("script kosong")
	}
	return &genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{{Content: &genai.Content{Role: "model", Parts: []*genai.Part{{Text: f.script(f.n)}}}}},
	}, nil
}

func (f *scriptedModel) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

func TestCaseEventsStreamsOrderedSteps(t *testing.T) {
	pool := testdb.New(t)
	m := mockServer(t, nil)
	fm := &scriptedModel{script: func(n int) string {
		if n == 1 {
			b, _ := json.Marshal(map[string]any{"findings": []map[string]any{
				{"side": "buyer", "text": "Foto hanya memperlihatkan botol", "source": "foto pembeli bottle.svg", "clarity": "medium"},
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
	demoReq.Header.Set("X-Requested-With", "returjaga")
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

	// Recheck untuk toko demo (dengan pemeriksa): 202 dan kasus kembali ke checking + masuk antrean.
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/cases/R-01/recheck", nil)
	req.Header.Set("X-Requested-With", "returjaga")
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
