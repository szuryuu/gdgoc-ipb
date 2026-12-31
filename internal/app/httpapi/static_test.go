package httpapi_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"saksiretur/internal/app/httpapi"
	"saksiretur/web"
)

func staticHandler(t *testing.T, mode string) http.Handler {
	t.Helper()
	h, err := httpapi.New(httpapi.Deps{Static: web.FS, WebAPIMode: mode, SessionSecret: "uji"})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func gunzip(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestStaticAssetsHaveCacheHeadersAndETag(t *testing.T) {
	h := staticHandler(t, "http")
	want, err := fs.ReadFile(web.FS, "js/main.js")
	if err != nil {
		t.Fatal(err)
	}
	rec := get(h, "GET", "/js/main.js", nil)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, mau no-cache (URL tanpa sidik jari: validasi ulang tiap muat)", got)
	}
	etag := rec.Header().Get("ETag")
	if !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) || len(etag) < 10 {
		t.Errorf("ETag = %q", etag)
	}
	if rec.Header().Get("Content-Encoding") != "" || !bytes.Equal(rec.Body.Bytes(), want) {
		t.Errorf("tanpa Accept-Encoding harus isi asli (encoding=%q)", rec.Header().Get("Content-Encoding"))
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
		t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	// ETag stabil antar permintaan dan antar server (hash isi, bukan waktu)
	if again := get(staticHandler(t, "http"), "GET", "/js/main.js", nil).Header().Get("ETag"); again != etag {
		t.Errorf("ETag berubah: %q != %q", again, etag)
	}
}

// URL tanpa sidik jari: tidak satu pun berkas boleh memakai max-age, supaya JS/CSS lama dan baru tidak bercampur.
func TestEveryStaticAssetRevalidatesOnEveryLoad(t *testing.T) {
	h := staticHandler(t, "http")
	n := 0
	err := fs.WalkDir(web.FS, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == "index.html" {
			return err
		}
		n++
		rec := get(h, "GET", "/"+name, nil)
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-cache" || rec.Header().Get("ETag") == "" {
			t.Errorf("/%s: %d Cache-Control=%q ETag=%q", name, rec.Code, rec.Header().Get("Cache-Control"), rec.Header().Get("ETag"))
		}
		return nil
	})
	if err != nil || n < 30 {
		t.Fatalf("hanya %d berkas diperiksa: %v", n, err)
	}
}

func TestStaticGzipForTextOnly(t *testing.T) {
	h := staticHandler(t, "http")
	gz := map[string]string{"Accept-Encoding": "gzip, deflate, br"}
	for _, name := range []string{"/js/main.js", "/css/app.css", "/icon.svg", "/manifest.webmanifest"} {
		raw := get(h, "GET", name, nil)
		rec := get(h, "GET", name, gz)
		if rec.Code != 200 || rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("%s: %d encoding=%q", name, rec.Code, rec.Header().Get("Content-Encoding"))
		}
		if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
			t.Errorf("%s: Vary = %q", name, rec.Header().Get("Vary"))
		}
		if n, _ := strconv.Atoi(rec.Header().Get("Content-Length")); n != rec.Body.Len() || rec.Body.Len() >= raw.Body.Len() {
			t.Errorf("%s: gzip %d byte, asli %d byte, Content-Length %q", name, rec.Body.Len(), raw.Body.Len(), rec.Header().Get("Content-Length"))
		}
		if !bytes.Equal(gunzip(t, rec.Body.Bytes()), raw.Body.Bytes()) {
			t.Errorf("%s: isi gzip berbeda dari aslinya", name)
		}
		if rec.Header().Get("ETag") == raw.Header().Get("ETag") {
			t.Errorf("%s: representasi gzip harus punya ETag sendiri", name)
		}
	}

	// font dan gambar sudah terkompresi: tidak digzip; q=0 menolak gzip
	if rec := get(h, "GET", "/fonts/PlusJakartaSans-Bold.woff2", gz); rec.Header().Get("Content-Encoding") != "" {
		t.Errorf("woff2 tidak boleh digzip")
	}
	if rec := get(h, "GET", "/js/main.js", map[string]string{"Accept-Encoding": "gzip;q=0"}); rec.Header().Get("Content-Encoding") != "" {
		t.Errorf("gzip;q=0 harus ditolak")
	}
}

func TestStaticConditionalGetReturns304(t *testing.T) {
	h := staticHandler(t, "http")
	for _, enc := range []string{"", "gzip"} {
		hdr := map[string]string{"Accept-Encoding": enc}
		first := get(h, "GET", "/css/app.css", hdr)
		etag := first.Header().Get("ETag")
		hdr["If-None-Match"] = etag
		rec := get(h, "GET", "/css/app.css", hdr)
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
			t.Fatalf("encoding=%q: If-None-Match cocok = %d (%d byte), mau 304 kosong", enc, rec.Code, rec.Body.Len())
		}
		if rec.Header().Get("ETag") != etag || rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("encoding=%q: 304 harus membawa ETag dan Cache-Control: %v", enc, rec.Header())
		}
		hdr["If-None-Match"] = `"basi"`
		if rec := get(h, "GET", "/css/app.css", hdr); rec.Code != 200 || rec.Body.Len() == 0 {
			t.Errorf("encoding=%q: ETag basi harus 200 penuh, dapat %d", enc, rec.Code)
		}
	}
	if rec := get(h, "GET", "/css/app.css", map[string]string{"If-None-Match": `W/"x", *`}); rec.Code != http.StatusNotModified {
		t.Errorf("If-None-Match: * harus 304, dapat %d", rec.Code)
	}
	if rec := get(h, "HEAD", "/js/main.js", nil); rec.Code != 200 || rec.Body.Len() != 0 || rec.Header().Get("ETag") == "" {
		t.Errorf("HEAD: %d %d byte etag=%q", rec.Code, rec.Body.Len(), rec.Header().Get("ETag"))
	}
}

func TestIndexIsNoCacheWithETagAndGzip(t *testing.T) {
	h := staticHandler(t, "http")
	rec := get(h, "GET", "/", nil)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("index: %d Cache-Control=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	etag := rec.Header().Get("ETag")
	if etag == "" || !strings.Contains(rec.Body.String(), `<meta name="saksiretur-api" content="http">`) {
		t.Fatalf("index tanpa ETag atau tanpa meta mode: %q", etag)
	}
	if fixtureTag := get(staticHandler(t, "fixture"), "GET", "/", nil).Header().Get("ETag"); fixtureTag == etag {
		t.Errorf("ETag harus mengikuti isi yang disajikan (meta mode berbeda)")
	}
	if got := get(h, "GET", "/", map[string]string{"If-None-Match": etag}); got.Code != http.StatusNotModified || got.Body.Len() != 0 {
		t.Errorf("index If-None-Match cocok = %d", got.Code)
	}
	zipped := get(h, "GET", "/", map[string]string{"Accept-Encoding": "gzip"})
	if zipped.Header().Get("Content-Encoding") != "gzip" || !bytes.Equal(gunzip(t, zipped.Body.Bytes()), rec.Body.Bytes()) {
		t.Errorf("index gzip: encoding=%q", zipped.Header().Get("Content-Encoding"))
	}
	if zipped.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("index gzip Cache-Control = %q", zipped.Header().Get("Cache-Control"))
	}

	// halaman tidak dikenal: index dengan 404, tanpa ETag (tidak boleh divalidasi sebagai cocok)
	nf := get(h, "GET", "/kasus/R-01", map[string]string{"If-None-Match": etag})
	if nf.Code != http.StatusNotFound || nf.Header().Get("ETag") != "" || nf.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("404 index: %d etag=%q cc=%q", nf.Code, nf.Header().Get("ETag"), nf.Header().Get("Cache-Control"))
	}
}

func TestAPIResponsesAreNotCached(t *testing.T) {
	h := staticHandler(t, "http")
	for _, p := range []string{"/api/capabilities", "/api/session", "/api/tidak-ada"} {
		rec := get(h, "GET", p, nil)
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, mau no-store", p, got)
		}
		if rec.Header().Get("ETag") != "" || rec.Header().Get("Content-Encoding") != "" {
			t.Errorf("%s: API tidak boleh punya ETag atau gzip", p)
		}
	}
}

func TestStaticFallbacksStayWithFileServer(t *testing.T) {
	h := staticHandler(t, "http")
	// folder, index.html langsung, dan berkas yang tidak ada tetap seperti sebelumnya
	if rec := get(h, "GET", "/css/tidak-ada.css", nil); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "saksiretur-api") {
		t.Errorf("aset tidak ada: %d", rec.Code)
	}
	if rec := get(h, "GET", "/index.html", nil); rec.Code != http.StatusMovedPermanently {
		t.Errorf("/index.html: %d, mau redirect seperti FileServer", rec.Code)
	}
	if rec := get(h, "GET", "/js/main.js", map[string]string{"Range": "bytes=0-9"}); rec.Code != http.StatusPartialContent || rec.Body.Len() != 10 {
		t.Errorf("Range: %d %d byte", rec.Code, rec.Body.Len())
	}
}
