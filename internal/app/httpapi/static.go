package httpapi

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// Semua berkas statis (index.html juga) divalidasi ulang tiap muat: no-cache berarti boleh disimpan, tetapi wajib
// dicek ke server dulu, dan 304 membuat pengecekan itu murah. URL tanpa sidik jari plus max-age bisa mencampur modul
// JS lama dan baru setelah deploy.
const cacheControl = "no-cache"

// asset adalah satu berkas statis yang disiapkan sekali saat start: ETag dari hash isinya, plus versi gzip
// untuk teks. Berkas ter-embed tidak berubah selama proses hidup, jadi tidak perlu dibaca atau dikompres ulang.
type asset struct {
	ctype        string
	etag, gzETag string
	raw, gz      []byte // gz nil bila tidak dikompres (bukan teks, atau tidak lebih kecil)
}

var compressible = map[string]bool{".js": true, ".css": true, ".svg": true, ".html": true, ".json": true, ".webmanifest": true}

func newAsset(ext string, data []byte) *asset {
	sum := sha256.Sum256(data)
	tag := hex.EncodeToString(sum[:16])
	a := &asset{ctype: contentType(ext, data), etag: `"` + tag + `"`, gzETag: `"` + tag + `-gzip"`, raw: data}
	if compressible[ext] {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = zw.Write(data)
		if zw.Close() == nil && buf.Len() < len(data) {
			a.gz = buf.Bytes()
		}
	}
	return a
}

func contentType(ext string, data []byte) string {
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return http.DetectContentType(data)
}

// newAssets membaca semua berkas dari fsys. index.html tidak ikut: halaman utama disajikan server (meta mode API).
func newAssets(fsys fs.FS) (map[string]*asset, error) {
	assets := map[string]*asset{}
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == "index.html" {
			return err
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		assets[name] = newAsset(strings.ToLower(path.Ext(name)), data)
		return nil
	})
	return assets, err
}

// serve menulis berkas dengan gzip (bila klien mau), ETag, dan 304 untuk If-None-Match yang cocok.
// 304 hanya untuk status 200 (halaman 404 berisi index.html tidak boleh divalidasi sebagai cocok).
func (a *asset) serve(w http.ResponseWriter, r *http.Request, status int) {
	body, etag := a.raw, a.etag
	h := w.Header()
	if a.gz != nil {
		h.Add("Vary", "Accept-Encoding")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) {
			body, etag = a.gz, a.gzETag
			h.Set("Content-Encoding", "gzip")
		}
	}
	h.Set("Content-Type", a.ctype)
	h.Set("Cache-Control", cacheControl)
	if status == http.StatusOK {
		h.Set("ETag", etag)
		if etagMatches(r.Header.Get("If-None-Match"), etag) {
			h.Del("Content-Encoding")
			h.Del("Content-Type")
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// etagMatches: daftar If-None-Match (atau "*") memuat etag ini; awalan W/ diabaikan (perbandingan lemah).
func etagMatches(header, etag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == "*" || t == etag {
			return true
		}
	}
	return false
}

func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		if q, ok := strings.CutPrefix(strings.ReplaceAll(strings.TrimSpace(params), " ", ""), "q="); ok {
			if v, err := strconv.ParseFloat(q, 64); err == nil && v == 0 {
				return false
			}
		}
		return true
	}
	return false
}

// serveAsset menyajikan berkas statis dari cache bila ada; false berarti biarkan http.FileServer yang menangani
// (folder, index.html, Range, metode selain GET/HEAD, atau berkas tidak ada).
func (s *server) serveAsset(w http.ResponseWriter, r *http.Request) bool {
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || r.Header.Get("Range") != "" {
		return false
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	a := s.assets[name]
	if a == nil || path.Clean("/"+name) != r.URL.Path {
		return false
	}
	a.serve(w, r, http.StatusOK)
	return true
}

// noStoreAPI: respons /api/ tidak boleh disimpan cache (data seller, status kasus). Handler yang punya aturan
// sendiri (media dan thumb `private`, SSE `no-cache`) menimpa nilai bawaan ini.
func noStoreAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
