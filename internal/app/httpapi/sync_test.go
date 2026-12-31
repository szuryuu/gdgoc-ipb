package httpapi_test

// Tes frekuensi sinkron marketplace: membaca kasus tidak boleh memanggil marketplace,
// antrean dibatasi per toko, dan perubahan dari marketplace tetap masuk lewat penjadwal.

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/casesync"
	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/scheduler"
	"saksiretur/internal/mock/api"
	"saksiretur/internal/mock/state"
	"saksiretur/internal/testdb"
	"saksiretur/seed"
	"saksiretur/web"
)

// countingReturns menghitung panggilan baca ke marketplace.
type countingReturns struct {
	returns.Client
	calls *marketplaceCalls
}

type marketplaceCalls struct{ list, detail atomic.Int64 }

func (m *marketplaceCalls) total() int64 { return m.list.Load() + m.detail.Load() }

func (c countingReturns) GetReturnList(ctx context.Context, p returns.ListParams) ([]returns.Return, error) {
	c.calls.list.Add(1)
	return c.Client.GetReturnList(ctx, p)
}

func (c countingReturns) GetReturnDetail(ctx context.Context, sn string) (returns.ReturnDetail, error) {
	c.calls.detail.Add(1)
	return c.Client.GetReturnDetail(ctx, sn)
}

type syncEnv struct {
	*env
	calls   *marketplaceCalls
	syncer  *casesync.Syncer
	mockSt  *state.Store
	advance func(time.Duration)
}

func newSyncEnv(t *testing.T) *syncEnv {
	t.Helper()
	pool := testdb.New(t)
	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	st, err := state.Load(data, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	media, _ := fs.Sub(seed.FS, "media")
	m := httptest.NewServer(api.New(api.Config{PartnerID: partner, PartnerKey: key, Store: st, Media: media, DemoMode: true}))
	t.Cleanup(m.Close)

	calls := &marketplaceCalls{}
	verifier := approval.NewStore(pool, 30*time.Minute)
	returnsFor := func(shopID string) returns.Client {
		real := returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, verifier)
		return countingReturns{Client: real, calls: calls}
	}
	var skew atomic.Int64
	clock := func() time.Time { return time.Now().Add(time.Duration(skew.Load())) }
	syncer := &casesync.Syncer{Pool: pool, ReturnsFor: returnsFor, Now: clock}
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", ReturnsFor: returnsFor, Syncer: syncer,
		MarketplaceBaseURL: m.URL, MarketplaceShopID: "2000001", Now: clock,
		ApprovalTTL: 30 * time.Minute, ApprovalVerifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &syncEnv{
		env: &env{h: h, pool: pool, mock: m}, calls: calls, syncer: syncer, mockSt: st,
		advance: func(d time.Duration) { skew.Add(int64(d)) },
	}
}

func TestGetCaseNeverCallsMarketplace(t *testing.T) {
	e := newSyncEnv(t)
	cookies := e.login(t)
	if rec := e.do("GET", "/api/cases", cookies, false); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	before := e.calls.total()
	if before == 0 {
		t.Fatal("antrean pertama harus menyinkronkan toko")
	}
	for i := 0; i < 10; i++ {
		if rec := e.do("GET", "/api/cases/R-01", cookies, false); rec.Code != 200 {
			t.Fatalf("GET kasus ke-%d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	if got := e.calls.total() - before; got != 0 {
		t.Fatalf("10 GET kasus memanggil marketplace %d kali, mau 0", got)
	}
}

func TestQueueSyncIsLimitedToOncePer30SecondsPerShop(t *testing.T) {
	e := newSyncEnv(t)
	cookies := e.login(t)
	for i := 0; i < 5; i++ {
		if rec := e.do("GET", "/api/cases", cookies, false); rec.Code != 200 {
			t.Fatal(rec.Body)
		}
	}
	if got := e.calls.list.Load(); got != 1 {
		t.Fatalf("5 antrean beruntun = %d daftar retur, mau 1", got)
	}
	e.advance(29 * time.Second)
	e.do("GET", "/api/cases", cookies, false)
	if got := e.calls.list.Load(); got != 1 {
		t.Fatalf("di bawah 30 dtk sinkron lagi: %d", got)
	}
	e.advance(2 * time.Second)
	e.do("GET", "/api/cases", cookies, false)
	if got := e.calls.list.Load(); got != 2 {
		t.Fatalf("setelah 30 dtk harus sinkron lagi: %d", got)
	}

	// toko lain punya batas sendiri
	other := e.login(t)
	e.do("GET", "/api/cases", other, false)
	if got := e.calls.list.Load(); got != 3 {
		t.Fatalf("toko lain harus sinkron sendiri: %d", got)
	}
}

func TestUnchangedReturnsSkipDetailOnNextSync(t *testing.T) {
	e := newSyncEnv(t)
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false)
	first := e.calls.detail.Load()
	if first != 8 {
		t.Fatalf("sinkron pertama mengambil %d detail, mau 8", first)
	}
	e.advance(31 * time.Second)
	e.do("GET", "/api/cases", cookies, false)
	if got := e.calls.detail.Load() - first; got != 0 {
		t.Fatalf("retur tanpa perubahan diambil detailnya %d kali", got)
	}
	if e.calls.list.Load() != 2 {
		t.Fatalf("daftar retur tetap harus dibaca: %d", e.calls.list.Load())
	}

	sn := firstRequested(t, e)
	if _, err := e.mockSt.Confirm(sn, "uji"); err != nil {
		t.Fatal(err)
	}
	e.advance(31 * time.Second)
	e.do("GET", "/api/cases", cookies, false)
	if got := e.calls.detail.Load() - first; got != 1 {
		t.Fatalf("hanya retur yang berubah yang diambil detailnya: %d", got)
	}
}

func firstRequested(t *testing.T, e *syncEnv) string {
	t.Helper()
	list, _ := e.mockSt.Returns(0, 50)
	for _, r := range list {
		if r.Status == "REQUESTED" {
			return r.ReturnSN
		}
	}
	t.Fatal("seed tidak punya retur REQUESTED")
	return ""
}

func caseStatusOf(t *testing.T, e *syncEnv, cookies []*http.Cookie, returnSN string) string {
	t.Helper()
	var list struct {
		Cases []struct {
			ID       string `json:"id"`
			ReturnSN string `json:"return_sn"`
		}
	}
	rec := e.do("GET", "/api/cases", cookies, false)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, c := range list.Cases {
		if c.ReturnSN == returnSN {
			// status dibaca dari detail: jalur yang dipakai halaman kasus
			return decode(t, e.do("GET", "/api/cases/"+c.ID, cookies, false))["status"].(string)
		}
	}
	t.Fatalf("retur %s tidak ada di antrean", returnSN)
	return ""
}

func TestMarketplaceChangeArrivesThroughBackgroundScheduler(t *testing.T) {
	e := newSyncEnv(t)
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false)
	sn := firstRequested(t, e)
	if got := caseStatusOf(t, e, cookies, sn); got == "done" {
		t.Fatalf("status awal sudah done")
	}

	// Marketplace berubah di luar aplikasi (mis. retur disetujui otomatis setelah tenggat).
	if _, err := e.mockSt.Confirm(sn, "uji"); err != nil {
		t.Fatal(err)
	}
	if got := caseStatusOf(t, e, cookies, sn); got == "done" {
		t.Fatalf("antrean dalam 30 dtk tidak boleh sinkron, tetapi status sudah %q", got)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	scheduler.SyncActiveShops(context.Background(), e.syncer, log)
	if got := caseStatusOf(t, e, cookies, sn); got != "done" {
		t.Fatalf("setelah penjadwal jalan status = %q, mau done", got)
	}
}

func TestSchedulerSkipsShopsWithoutRecentActivity(t *testing.T) {
	e := newSyncEnv(t)
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false)
	e.advance(scheduler.ActiveShopWindow + time.Minute)
	before := e.calls.total()
	scheduler.SyncActiveShops(context.Background(), e.syncer, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if got := e.calls.total() - before; got != 0 {
		t.Fatalf("toko tidak aktif disinkron %d panggilan", got)
	}
}

func TestApprovalSyncsOnlyThatReturnRightAway(t *testing.T) {
	e := newSyncEnv(t)
	cookies := e.login(t)
	caseID := caseIDFromList(t, e.env, cookies)
	apr := createApproval(t, e.env, cookies, caseID, "accept", nil)

	list, detail := e.calls.list.Load(), e.calls.detail.Load()
	rec := approveAction(t, e.env, cookies, apr["id"].(string), apr["payload_hash"].(string))
	if rec.Code != 200 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	if got := e.calls.list.Load() - list; got != 0 {
		t.Fatalf("approval membaca daftar retur %d kali, mau 0", got)
	}
	if got := e.calls.detail.Load() - detail; got != 1 {
		t.Fatalf("approval mengambil %d detail retur, mau 1 (retur itu saja)", got)
	}
	var status string
	if err := e.pool.QueryRow(context.Background(), `SELECT marketplace_status FROM cases WHERE id = $1`, caseID).Scan(&status); err != nil || status != "ACCEPTED" {
		t.Fatalf("status marketplace tersinkron = %q (%v), mau ACCEPTED", status, err)
	}
}

// Satu tab halaman kasus terbuka 60 detik saat pemeriksaan berjalan: muat halaman (kasus + antrean untuk lonceng),
// lalu polling cadangan tiap 2,5 dtk. Dulu tiap polling menyinkronkan toko (1 daftar + 8 detail = 9 panggilan).
func TestOneCaseTabForSixtySecondsBarelyCallsMarketplace(t *testing.T) {
	e := newSyncEnv(t)
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false) // toko sudah dikenal: antrean pernah dibuka
	warm := e.calls.total()
	e.advance(5 * time.Second)

	e.do("GET", "/api/cases/R-01", cookies, false)
	e.do("GET", "/api/cases", cookies, false)
	for at := 2500 * time.Millisecond; at <= 60*time.Second; at += 2500 * time.Millisecond {
		e.advance(2500 * time.Millisecond)
		if rec := e.do("GET", "/api/cases/R-01", cookies, false); rec.Code != 200 {
			t.Fatalf("polling: %d", rec.Code)
		}
		if at == 55*time.Second {
			scheduler.SyncActiveShops(context.Background(), e.syncer, slog.New(slog.NewTextHandler(io.Discard, nil)))
		}
	}
	if got := e.calls.total() - warm; got > 2 {
		t.Fatalf("60 dtk satu tab = %d panggilan marketplace (daftar %d, detail %d), mau paling banyak 2",
			got, e.calls.list.Load(), e.calls.detail.Load())
	}
	t.Logf("60 dtk satu tab: %d panggilan marketplace (daftar %d, detail %d total sejak awal)", e.calls.total()-warm, e.calls.list.Load(), e.calls.detail.Load())
}
