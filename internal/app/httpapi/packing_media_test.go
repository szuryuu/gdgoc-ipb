package httpapi_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestCasePackingMediaRangeAndShopOwnership(t *testing.T) {
	e, _ := newPackingEnv(t)
	cookiesA := e.login(t)
	syncPackingCases(t, e, cookiesA)
	data := syntheticPackingVideo(t, ".mp4")
	if rec := uploadPacking(t, e, cookiesA, packingOrder, "packing.mp4", data); rec.Code != http.StatusCreated {
		t.Fatalf("unggah: %d %s", rec.Code, rec.Body)
	}
	detail := decode(t, e.do(http.MethodGet, "/api/cases/R-01", cookiesA, false))
	seller := detail["evidence"].(map[string]any)["seller"].(map[string]any)
	if seller["media"] != "/api/cases/R-01/media/packing.mp4" {
		t.Fatalf("media packing netral: %v", seller["media"])
	}
	request := httptest.NewRequest(http.MethodGet, "/api/cases/R-01/media/packing.mp4", nil)
	request.Header.Set("Range", "bytes=4-15")
	for _, cookie := range cookiesA {
		request.AddCookie(cookie)
	}
	media := httptest.NewRecorder()
	e.h.ServeHTTP(media, request)
	if media.Code != http.StatusPartialContent || media.Header().Get("Content-Range") != "bytes 4-15/"+strconv.Itoa(len(data)) || !bytes.Equal(media.Body.Bytes(), data[4:16]) {
		t.Fatalf("media range: status=%d range=%q body=%d", media.Code, media.Header().Get("Content-Range"), media.Body.Len())
	}
	cookiesB := e.login(t)
	other := e.do(http.MethodGet, "/api/cases/R-01/media/packing.mp4", cookiesB, false)
	errorShape(t, other, http.StatusNotFound, "not_found")
}
