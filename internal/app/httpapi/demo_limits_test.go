package httpapi_test

// Tes batas demo yang bisa diatur lewat env. Untuk tiap batas: nilai yang diatur dihormati,
// dan saat tercapai seller mendapat 429 dengan pesan yang menyebut batasnya dan kapan dibuka lagi.

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"testing"
	"time"

	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/testdb"
	"saksiretur/web"
)

// newLimitEnv membuat server tanpa model; tune mengisi batas yang diuji.
func newLimitEnv(t *testing.T, tune func(*httpapi.Deps)) *env {
	t.Helper()
	pool := testdb.New(t)
	m := mockServer(t, nil)
	d := httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "rahasia-uji", MarketplaceBaseURL: m.URL,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
	}
	tune(&d)
	h, err := httpapi.New(d)
	if err != nil {
		t.Fatal(err)
	}
	return &env{h: h, pool: pool, mock: m}
}

func errMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	msg, _ := decode(t, rec)["error"].(map[string]any)["message"].(string)
	return msg
}

func retryAfter(t *testing.T, rec *httptest.ResponseRecorder) int {
	t.Helper()
	n, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil {
		t.Fatalf("Retry-After = %q: %v", rec.Header().Get("Retry-After"), err)
	}
	return n
}

func TestDemoLoginLimitSaysWhenToRetry(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 37, 0, 0, time.UTC) // 17.37 WIB; jendela jam habis 23 menit lagi
	e := newLimitEnv(t, func(d *httpapi.Deps) {
		d.DemoMaxPerHour = 2
		d.Now = func() time.Time { return now }
	})
	e.login(t)
	e.login(t)
	rec := e.do(http.MethodPost, "/api/session/demo", nil, true)
	errorShape(t, rec, http.StatusTooManyRequests, "rate_limited")
	want := "Terlalu banyak toko contoh dibuka dari jaringan ini (maksimal 2 per jam). Coba lagi dalam 23 menit (sekitar pukul 18.00 WIB)."
	if got := errMessage(t, rec); got != want {
		t.Errorf("pesan = %q, want %q", got, want)
	}
	if got := retryAfter(t, rec); got != 23*60 {
		t.Errorf("Retry-After = %d, want %d", got, 23*60)
	}
	now = now.Add(24 * time.Minute) // jam berikutnya: jatah baru
	if rec := e.do(http.MethodPost, "/api/session/demo", nil, true); rec.Code != http.StatusOK {
		t.Errorf("setelah jendela berganti: %d %s", rec.Code, rec.Body)
	}
}

func TestDemoLoginLimitHonorsConfiguredValue(t *testing.T) {
	for _, tc := range []struct{ limit, ok int }{{1, 1}, {5, 5}} {
		e := newLimitEnv(t, func(d *httpapi.Deps) { d.DemoMaxPerHour = tc.limit })
		for i := 1; i <= tc.ok; i++ {
			if rec := e.do(http.MethodPost, "/api/session/demo", nil, true); rec.Code != http.StatusOK {
				t.Fatalf("batas %d, masuk ke-%d: %d %s", tc.limit, i, rec.Code, rec.Body)
			}
		}
		rec := e.do(http.MethodPost, "/api/session/demo", nil, true)
		errorShape(t, rec, http.StatusTooManyRequests, "rate_limited")
		if want := "(maksimal " + strconv.Itoa(tc.limit) + " per jam)"; !regexp.MustCompile(regexp.QuoteMeta(want)).MatchString(errMessage(t, rec)) {
			t.Errorf("batas %d: pesan %q tidak menyebut %s", tc.limit, errMessage(t, rec), want)
		}
	}
}

func TestDemoLoginLimitZeroMeansUnlimited(t *testing.T) {
	e := newLimitEnv(t, func(d *httpapi.Deps) { d.DemoMaxPerHour = 0 })
	for i := 0; i < 6; i++ {
		if rec := e.do(http.MethodPost, "/api/session/demo", nil, true); rec.Code != http.StatusOK {
			t.Fatalf("masuk ke-%d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
}

func TestDemoShopsAtCapacitySaysWhenToRetry(t *testing.T) {
	e := newLimitEnv(t, func(d *httpapi.Deps) { d.DemoMaxShops = 2 })
	e.login(t)
	e.login(t)
	rec := e.do(http.MethodPost, "/api/session/demo", nil, true)
	errorShape(t, rec, http.StatusTooManyRequests, "rate_limited")
	// Kedua toko punya sesi 24 jam, jadi slot pertama baru terbuka ~24 jam lagi.
	if msg := errMessage(t, rec); !regexp.MustCompile(`^Semua 2 slot toko contoh sedang dipakai\. Coba lagi dalam 24 jam \(sekitar pukul [0-9]{2}\.[0-9]{2} WIB\)\.$`).MatchString(msg) {
		t.Errorf("pesan = %q", msg)
	}
	if got := retryAfter(t, rec); got < 24*3600-120 || got > 24*3600 {
		t.Errorf("Retry-After = %d, want ~%d", got, 24*3600)
	}
}

var shopUploadLimitMsg = func(n int) *regexp.Regexp {
	return regexp.MustCompile(`^Tokomu sudah memakai ` + strconv.Itoa(n) + ` dari ` + strconv.Itoa(n) +
		` unggahan hari ini\. Coba lagi dalam [0-9]+ (jam|menit)[0-9a-z ]* \(sekitar pukul 00\.00 WIB\)\. Kasus yang sudah ada di toko ini tetap bisa dibuka\.$`)
}

func globalUploadLimitMsg(n int) *regexp.Regexp {
	return regexp.MustCompile(`^Batas unggah harian untuk semua toko sudah tercapai \(` + strconv.Itoa(n) +
		` per hari\)\. Coba lagi dalam [0-9]+ (jam|menit)[0-9a-z ]* \(sekitar pukul 00\.00 WIB\)\. Kasus yang sudah ada di toko ini tetap bisa dibuka\.$`)
}

func assertUploadLimit(t *testing.T, rec *httptest.ResponseRecorder, want *regexp.Regexp) {
	t.Helper()
	errorShape(t, rec, http.StatusTooManyRequests, "demo_upload_limit")
	if msg := errMessage(t, rec); !want.MatchString(msg) {
		t.Errorf("pesan = %q, want cocok %s", msg, want)
	}
	if got := retryAfter(t, rec); got < 1 || got > 24*3600 {
		t.Errorf("Retry-After = %d, want dalam 1..86400 (sampai 00.00 WIB)", got)
	}
}

func TestDemoUploadShopLimitHonorsConfiguredValue(t *testing.T) {
	e, _ := newTestCaseEnvLimits(t, 50, 3)
	cookies := e.login(t)
	video := []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, testCaseRequestWithOrder(t, cookies, video, "UJIBATAS0"+strconv.Itoa(i)))
		if rec.Code != http.StatusCreated {
			t.Fatalf("unggahan ke-%d dari 3: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequestWithOrder(t, cookies, video, "UJIBATAS09"))
	assertUploadLimit(t, rec, shopUploadLimitMsg(3))
}

func TestDemoUploadGlobalLimitSaysWhenItReopens(t *testing.T) {
	e, _ := newTestCaseEnvLimits(t, 1, 2)
	video := []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, e.login(t), video))
	if rec.Code != http.StatusCreated {
		t.Fatalf("unggahan pertama: %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder() // toko lain: batas per toko belum tercapai, batas global sudah
	e.h.ServeHTTP(rec, testCaseRequestWithOrder(t, e.login(t), video, "UJIBATAS02"))
	assertUploadLimit(t, rec, globalUploadLimitMsg(1))
}

func TestDemoUploadCapZeroClosesUploads(t *testing.T) {
	for name, caps := range map[string][2]int{"global": {0, 2}, "per toko": {50, 0}} {
		e, _ := newTestCaseEnvLimits(t, caps[0], caps[1])
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, testCaseRequest(t, e.login(t), []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}))
		errorShape(t, rec, http.StatusTooManyRequests, "demo_upload_limit")
		if msg := errMessage(t, rec); msg != "Unggahan kasus uji sedang ditutup." {
			t.Errorf("%s: pesan = %q", name, msg)
		}
		if ra := rec.Header().Get("Retry-After"); ra != "" {
			t.Errorf("%s: Retry-After = %q, want kosong (tidak ada waktu buka)", name, ra)
		}
	}
}

func TestPackingUploadLimitMessages(t *testing.T) {
	t.Run("per toko", func(t *testing.T) {
		e, _ := newPackingEnvLimits(t, 50, 1)
		cookies := e.login(t)
		if rec := uploadPacking(t, e, cookies, packingOrder, "pertama.mp4", syntheticPackingVideo(t, ".mp4")); rec.Code != http.StatusCreated {
			t.Fatalf("unggah pertama: %d %s", rec.Code, rec.Body)
		}
		assertUploadLimit(t, uploadPacking(t, e, cookies, packingOrder, "kedua.mp4", syntheticPackingVideo(t, ".mp4")), shopUploadLimitMsg(1))
	})
	t.Run("global", func(t *testing.T) {
		e, _ := newPackingEnvLimits(t, 1, 2)
		if rec := uploadPacking(t, e, e.login(t), packingOrder, "pertama.mp4", syntheticPackingVideo(t, ".mp4")); rec.Code != http.StatusCreated {
			t.Fatalf("unggah pertama: %d %s", rec.Code, rec.Body)
		}
		assertUploadLimit(t, uploadPacking(t, e, e.login(t), packingOrder, "kedua.mp4", syntheticPackingVideo(t, ".mp4")), globalUploadLimitMsg(1))
	})
}

// Kuota pemeriksaan toko demo mengikuti DEMO_CHECKS_PER_MONTH; 0 = ikut paket (Gratis: 10).
func TestDemoChecksPerMonthShownInPlans(t *testing.T) {
	for _, tc := range []struct {
		cfg  int
		want float64
	}{{0, 10}, {20, 20}} {
		e := newLimitEnv(t, func(d *httpapi.Deps) { d.DemoChecksPerMonth = tc.cfg })
		rec := e.do(http.MethodGet, "/api/plans", e.login(t), false)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/plans: %d %s", rec.Code, rec.Body)
		}
		cur, _ := decode(t, rec)["current"].(map[string]any)
		if cur["limit"] != tc.want || cur["remaining"] != tc.want {
			t.Errorf("DemoChecksPerMonth=%d: current = %v, want limit dan remaining %v", tc.cfg, cur, tc.want)
		}
	}
}
