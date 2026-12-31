package api_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/fstest"
	"time"

	"saksiretur/internal/mock/api"
	"saksiretur/internal/mock/state"
	"saksiretur/seed"
)

// postJSON mengirim POST bertanda tangan dengan body JSON.
func postJSON(h http.Handler, path string, q url.Values, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path+"?"+q.Encode(), &buf))
	return rec
}

func signedPostQuery(k, pid, path, shopID string, ts time.Time) url.Values {
	return signedShopQuery(k, pid, path, shopID, ts, nil)
}

// Retur pertama seed: 2612110187 (REQUESTED, klaim barang tidak lengkap).
const disputeSN = "2612110187"

func TestDisputeAndProofFlow(t *testing.T) {
	s := store(t)
	h := handler(s)

	// Banding dengan key baru berhasil dan mengubah status.
	rec := postJSON(h, "/api/v2/returns/dispute", signedPostQuery(key, partner, "/api/v2/returns/dispute", "", now),
		map[string]any{"return_sn": disputeSN, "reason": "barang dikirim sesuai pesanan", "idempotency_key": "apr_1"})
	if rec.Code != 200 {
		t.Fatalf("dispute: %d %s", rec.Code, rec.Body)
	}
	d, _ := s.Detail(disputeSN)
	if d.Status != "SELLER_DISPUTE" {
		t.Fatalf("status %s, want SELLER_DISPUTE", d.Status)
	}

	// Key sama = idempotent.
	rec = postJSON(h, "/api/v2/returns/dispute", signedPostQuery(key, partner, "/api/v2/returns/dispute", "", now),
		map[string]any{"return_sn": disputeSN, "reason": "barang dikirim sesuai pesanan", "idempotency_key": "apr_1"})
	if rec.Code != 200 {
		t.Fatalf("dispute ulang: %d %s", rec.Code, rec.Body)
	}

	// Key berbeda = banding ganda ditolak.
	rec = postJSON(h, "/api/v2/returns/dispute", signedPostQuery(key, partner, "/api/v2/returns/dispute", "", now),
		map[string]any{"return_sn": disputeSN, "reason": "alasan lain", "idempotency_key": "apr_2"})
	if rec.Code != 409 {
		t.Fatalf("dispute key beda: %d, want 409", rec.Code)
	}

	// Unggah bukti: multipart bertanda tangan.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("return_sn", disputeSN)
	_ = mw.WriteField("idempotency_key", "apr_1")
	fw, _ := mw.CreateFormFile("proof_files", "paket-bukti.pdf")
	_, _ = fw.Write([]byte("%PDF-1.4 bukti"))
	_ = mw.Close()
	rec2 := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v2/returns/upload_proof?"+
		signedPostQuery(key, partner, "/api/v2/returns/upload_proof", "", now).Encode(), &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	h.ServeHTTP(rec2, req)
	if rec2.Code != 200 {
		t.Fatalf("upload_proof: %d %s", rec2.Code, rec2.Body)
	}
}

// upload_proof tanpa banding ditolak; hasil banding hanya bisa ditetapkan setelah banding ada.
func TestProofAndResultRequireDispute(t *testing.T) {
	s := store(t)
	media := fstest.MapFS{"bottle.svg": {Data: []byte("<svg/>")}}
	h := api.New(api.Config{PartnerID: partner, PartnerKey: key, Now: func() time.Time { return now }, Store: s, Media: media, DemoMode: true})

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("return_sn", disputeSN)
	_ = mw.WriteField("idempotency_key", "apr_1")
	fw, _ := mw.CreateFormFile("proof_files", "paket-bukti.pdf")
	_, _ = fw.Write([]byte("%PDF-1.4"))
	_ = mw.Close()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v2/returns/upload_proof?"+
		signedPostQuery(key, partner, "/api/v2/returns/upload_proof", "", now).Encode(), &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	h.ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatalf("upload_proof tanpa banding: %d, want 400", rec.Code)
	}

	rec = postJSON(h, "/api/v2/demo/set_dispute_result", signedPostQuery(key, partner, "/api/v2/demo/set_dispute_result", "", now),
		map[string]any{"return_sn": disputeSN, "result": "won"})
	if rec.Code != 400 {
		t.Fatalf("hasil tanpa banding: %d, want 400", rec.Code)
	}
}

// Hasil banding menutup retur dan muncul di get_return_list untuk casesync.
func TestSetDisputeResultClosesAndExposesResult(t *testing.T) {
	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := state.Load(data, now)
	if err != nil {
		t.Fatal(err)
	}
	media := fstest.MapFS{"bottle.svg": {Data: []byte("<svg/>")}}
	h := api.New(api.Config{PartnerID: partner, PartnerKey: key, Now: func() time.Time { return now }, Store: s, Media: media, DemoMode: true})

	postJSON(h, "/api/v2/returns/dispute", signedPostQuery(key, partner, "/api/v2/returns/dispute", "", now),
		map[string]any{"return_sn": disputeSN, "reason": "alasan", "idempotency_key": "apr_1"})

	rec := postJSON(h, "/api/v2/demo/set_dispute_result", signedPostQuery(key, partner, "/api/v2/demo/set_dispute_result", "", now),
		map[string]any{"return_sn": disputeSN, "result": "won"})
	if rec.Code != 200 {
		t.Fatalf("hasil won: %d %s", rec.Code, rec.Body)
	}
	d, _ := s.Detail(disputeSN)
	if d.Status != "CLOSED" || d.DisputeResult != "won" {
		t.Fatalf("setelah won: status=%s result=%s, want CLOSED/won", d.Status, d.DisputeResult)
	}

	// Idempotent: hasil kedua tidak mengubah apa pun.
	rec = postJSON(h, "/api/v2/demo/set_dispute_result", signedPostQuery(key, partner, "/api/v2/demo/set_dispute_result", "", now),
		map[string]any{"return_sn": disputeSN, "result": "lost"})
	if rec.Code != 200 {
		t.Fatalf("hasil kedua: %d %s", rec.Code, rec.Body)
	}
	d, _ = s.Detail(disputeSN)
	if d.DisputeResult != "won" {
		t.Fatalf("hasil kedua mengubah keputusan: %s", d.DisputeResult)
	}

	// Terlihat di get_return_list dengan field dispute_result.
	rec = call(h, listPath, signedQuery(key, partner, listPath, now, url.Values{"page_no": {"0"}, "page_size": {"10"}}))
	var out listResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range out.Response.Return {
		if r.ReturnSN == disputeSN {
			found = r.DisputeResult == "won" && r.Status == "CLOSED"
		}
	}
	if !found {
		t.Error("get_return_list tidak memuat dispute_result/status CLOSED")
	}
}
