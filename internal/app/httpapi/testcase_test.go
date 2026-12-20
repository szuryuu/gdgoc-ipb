package httpapi_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"returjaga/internal/app/httpapi"
	"returjaga/internal/testdb"
	"returjaga/web"
)

func testCaseRequest(t *testing.T, cookies []*http.Cookie, buyer []byte) *http.Request {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	for k, v := range map[string]string{"item_name": "Botol uji", "order_sn": "UJIPESAN01", "reason": "ITEM_DAMAGED", "complaint": "Barang retak", "price": "89000"} {
		_ = m.WriteField(k, v)
	}
	p, _ := m.CreateFormFile("buyer_video", "asli.mp4")
	_, _ = p.Write(buyer)
	_ = m.Close()
	r := httptest.NewRequest(http.MethodPost, "/api/test-cases", &b)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.Header.Set("X-Requested-With", "returjaga")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r
}

func TestTestCaseDisabledUnlessDemoMode(t *testing.T) {
	e := newEnv(t, "http")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, e.login(t), []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 0, 0, 0, 0}))
	errorShape(t, rec, 404, "not_found")
}

func TestCreateTestCaseSniffsVideoAndMediaRange(t *testing.T) {
	pool := testdb.New(t)
	dir := t.TempDir()
	h, err := httpapi.New(httpapi.Deps{Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", DemoMode: true, MediaDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool}
	cookies := e.login(t)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, cookies, []byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}))
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var out map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	id := out["case_id"]
	if id == "" {
		t.Fatal("case_id kosong")
	}
	if _, err := os.Stat(filepath.Join(dir, "uploads", id, "buyer.mp4")); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/cases/"+id+"/media/buyer.mp4", nil)
	req.Header.Set("Range", "bytes=4-7")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	got := httptest.NewRecorder()
	e.h.ServeHTTP(got, req)
	if got.Code != 206 || got.Header().Get("Content-Range") != "bytes 4-7/12" {
		t.Fatalf("range: %d %q", got.Code, got.Header().Get("Content-Range"))
	}
	bad := httptest.NewRequest(http.MethodGet, "/api/cases/"+id+"/media/buyer.mp4", nil)
	bad.Header.Set("Range", "bytes=99-100")
	for _, c := range cookies {
		bad.AddCookie(c)
	}
	badRec := httptest.NewRecorder()
	e.h.ServeHTTP(badRec, bad)
	if badRec.Code != 416 {
		t.Fatalf("invalid range=%d", badRec.Code)
	}
}

func TestCaseFrameRequiresCaseSessionAndSupportsRange(t *testing.T) {
	pool := testdb.New(t)
	dir := t.TempDir()
	h, err := httpapi.New(httpapi.Deps{Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", DemoMode: true, MediaDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool}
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

func TestCreateTestCaseRejectsNonVideo(t *testing.T) {
	pool := testdb.New(t)
	h, err := httpapi.New(httpapi.Deps{Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "x", DemoMode: true, MediaDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, testCaseRequest(t, e.login(t), []byte("bukan video")))
	errorShape(t, rec, 415, "unsupported_media")
}
