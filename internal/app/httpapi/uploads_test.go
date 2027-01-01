package httpapi_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/testdb"
	"saksiretur/web"
)

const packingOrder = "261209HC4P7R1D"

func newPackingEnv(t *testing.T) (*env, string) {
	return newPackingEnvCap(t, 10)
}

func newPackingEnvCap(t *testing.T, cap int) (*env, string) {
	return newPackingEnvLimits(t, cap, 2)
}

func newPackingEnvLimits(t *testing.T, cap, shopCap int) (*env, string) {
	t.Helper()
	pool, dir := testdb.New(t), t.TempDir()
	mock := demoMockServer(t, dir)
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", DemoMode: true,
		DemoUploadDailyCap: cap, DemoUploadSessionDailyCap: shopCap, MediaDir: dir, MarketplaceBaseURL: mock.URL,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(mock.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		OrdersFor: func(shopID string) orders.Client {
			return orders.NewMockClient(mock.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID})
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &env{h: h, pool: pool, mock: mock}, dir
}

func syntheticPackingVideo(t *testing.T, ext string) []byte {
	t.Helper()
	if ext != ".mp4" && ext != ".mov" {
		t.Fatalf("ekstensi video sintetis salah: %q", ext)
	}
	out := filepath.Join(t.TempDir(), "packing"+ext)
	args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc=size=32x32:rate=2", "-t", "1", "-c:v", "libopenh264", "-pix_fmt", "yuv420p"}
	if ext == ".mov" {
		args = append(args, "-f", "mov")
	}
	args = append(args, "-y", out)
	if output, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("buat video sintetis: %v\n%s", err, output)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func packingUploadRequest(t *testing.T, cookies []*http.Cookie, order, filename string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("order_sn", order); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/uploads", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-Requested-With", "saksiretur")
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	return req
}

func uploadPacking(t *testing.T, e *env, cookies []*http.Cookie, order, filename string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, packingUploadRequest(t, cookies, order, filename, data))
	return rec
}

func syncPackingCases(t *testing.T, e *env, cookies []*http.Cookie) {
	t.Helper()
	if rec := e.do(http.MethodGet, "/api/cases", cookies, false); rec.Code != http.StatusOK {
		t.Fatalf("sinkron kasus: %d %s", rec.Code, rec.Body)
	}
}

func TestPackingUploadStoresNeutralMetadataAndDuration(t *testing.T) {
	e, dir := newPackingEnv(t)
	cookies := e.login(t)
	syncPackingCases(t, e, cookies)
	data := syntheticPackingVideo(t, ".mp4")
	rec := uploadPacking(t, e, cookies, packingOrder, "nama-pribadi-asli.MP4", data)
	if rec.Code != http.StatusCreated {
		t.Fatalf("unggah: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		OrderSN  string  `json:"order_sn"`
		Matched  bool    `json:"matched"`
		CaseID   *string `json:"case_id"`
		Duration int32   `json:"duration_s"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.OrderSN != packingOrder || !out.Matched || out.CaseID == nil || *out.CaseID != "R-01" || out.Duration < 1 {
		t.Fatalf("respons unggah: %+v", out)
	}
	shopID := e.shopID(t, cookies)
	var filename, storage string
	var size, duration int
	if err := e.pool.QueryRow(t.Context(), `SELECT filename, storage_path, size_bytes, duration_s FROM packing_videos WHERE shop_id = $1 AND order_sn = $2`, shopID, packingOrder).Scan(&filename, &storage, &size, &duration); err != nil {
		t.Fatal(err)
	}
	if filename != "packing.mp4" || strings.Contains(storage, "nama-pribadi-asli") || size != len(data) || duration < 1 {
		t.Fatalf("metadata tidak netral: filename=%q storage=%q size=%d duration=%d", filename, storage, size, duration)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(storage))); err != nil {
		t.Fatalf("file packing tidak tersimpan: %v", err)
	}
}

func TestPackingUploadRejectsUnknownOrderAndBadMedia(t *testing.T) {
	e, _ := newPackingEnv(t)
	cookies := e.login(t)
	data := syntheticPackingVideo(t, ".mp4")
	unknown := uploadPacking(t, e, cookies, "NOORDER1234", "packing.mp4", data)
	errorShape(t, unknown, http.StatusNotFound, "order_not_found")
	if !strings.Contains(unknown.Body.String(), "Nomor pesanan tidak ditemukan di tokomu.") {
		t.Fatalf("pesan nomor pesanan: %s", unknown.Body)
	}

	badFormat := uploadPacking(t, e, cookies, packingOrder, "packing.txt", []byte("bukan video"))
	errorShape(t, badFormat, http.StatusUnsupportedMediaType, "unsupported_media")
	tooLarge := uploadPacking(t, e, cookies, packingOrder, "packing.mp4", bytes.Repeat([]byte("x"), (100<<20)+1))
	errorShape(t, tooLarge, http.StatusRequestEntityTooLarge, "file_too_large")
}

func TestPackingUploadReplacesOldFile(t *testing.T) {
	e, dir := newPackingEnv(t)
	cookies := e.login(t)
	first := uploadPacking(t, e, cookies, packingOrder, "pertama.mp4", syntheticPackingVideo(t, ".mp4"))
	if first.Code != http.StatusCreated {
		t.Fatalf("unggah pertama: %d %s", first.Code, first.Body)
	}
	shopID := e.shopID(t, cookies)
	var oldStorage string
	if err := e.pool.QueryRow(t.Context(), `SELECT storage_path FROM packing_videos WHERE shop_id = $1 AND order_sn = $2`, shopID, packingOrder).Scan(&oldStorage); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(dir, filepath.FromSlash(oldStorage))
	second := uploadPacking(t, e, cookies, packingOrder, "kedua.mov", syntheticPackingVideo(t, ".mov"))
	if second.Code != http.StatusCreated {
		t.Fatalf("unggah pengganti: %d %s", second.Code, second.Body)
	}
	var newStorage string
	if err := e.pool.QueryRow(t.Context(), `SELECT filename, storage_path FROM packing_videos WHERE shop_id = $1 AND order_sn = $2`, shopID, packingOrder).Scan(new(string), &newStorage); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(newStorage, "packing.mov") || newStorage == oldStorage {
		t.Fatalf("storage pengganti: old=%q new=%q", oldStorage, newStorage)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("file lama belum dihapus: err=%v", err)
	}
}

func TestPackingUploadRejectsReplacementAfterSentDecision(t *testing.T) {
	e, dir := newPackingEnv(t)
	cookies := e.login(t)
	syncPackingCases(t, e, cookies)
	firstData := syntheticPackingVideo(t, ".mp4")
	if rec := uploadPacking(t, e, cookies, packingOrder, "pertama.mp4", firstData); rec.Code != http.StatusCreated {
		t.Fatalf("unggah pertama: %d %s", rec.Code, rec.Body)
	}
	shopID := e.shopID(t, cookies)
	if _, err := e.pool.Exec(t.Context(), `
		INSERT INTO audit_entries (id, shop_id, at, case_id, item, action, endpoints, approved_by, result, payload_hash)
		VALUES ('sent-packing', $1, now(), 'R-01', 'Barang uji', 'Terima retur', ARRAY['returns.confirm'], 'Dewi', 'sent', 'hash')`, shopID); err != nil {
		t.Fatal(err)
	}
	rec := uploadPacking(t, e, cookies, packingOrder, "kedua.mp4", syntheticPackingVideo(t, ".mp4"))
	errorShape(t, rec, http.StatusConflict, "packing_locked")
	var storage string
	if err := e.pool.QueryRow(t.Context(), `SELECT storage_path FROM packing_videos WHERE shop_id = $1 AND order_sn = $2`, shopID, packingOrder).Scan(&storage); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(storage))); err != nil {
		t.Fatalf("video lama harus tetap ada: %v", err)
	}
}

func TestPackingUploadDailyCapAlsoAppliesToConnectedNonDemoShopInDemoMode(t *testing.T) {
	e, _ := newPackingEnvLimits(t, 10, 1)
	cookies := e.login(t)
	shopID := e.shopID(t, cookies)
	if _, err := e.pool.Exec(t.Context(), `UPDATE shops SET demo=false WHERE id=$1`, shopID); err != nil {
		t.Fatal(err)
	}
	video := syntheticPackingVideo(t, ".mp4")
	if rec := uploadPacking(t, e, cookies, packingOrder, "pertama.mp4", video); rec.Code != http.StatusCreated {
		t.Fatalf("unggah pertama: %d %s", rec.Code, rec.Body)
	}
	assertUploadLimit(t, uploadPacking(t, e, cookies, packingOrder, "kedua.mp4", video), shopUploadLimitMsg(1))
}

func TestPackingUploadClaimsDemoLimit(t *testing.T) {
	e, _ := newPackingEnvCap(t, 1)
	cookies := e.login(t)
	if rec := uploadPacking(t, e, cookies, packingOrder, "pertama.mp4", syntheticPackingVideo(t, ".mp4")); rec.Code != http.StatusCreated {
		t.Fatalf("unggah pertama: %d %s", rec.Code, rec.Body)
	}
	rec := uploadPacking(t, e, cookies, packingOrder, "kedua.mp4", syntheticPackingVideo(t, ".mp4"))
	errorShape(t, rec, http.StatusTooManyRequests, "demo_upload_limit")
}
