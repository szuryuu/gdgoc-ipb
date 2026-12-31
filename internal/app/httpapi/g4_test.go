package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func postJSON(t *testing.T, h http.Handler, path string, cookies []*http.Cookie, body any, xhr bool) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if xhr {
		req.Header.Set("X-Requested-With", "saksiretur")
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestG4AskReplyAndOneRound(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false)
	shopID := e.shopID(t, cookies)
	var returnSN string
	if err := e.pool.QueryRow(context.Background(), `SELECT return_sn FROM cases WHERE shop_id = $1 AND id = 'R-01'`, shopID).Scan(&returnSN); err != nil {
		t.Fatal(err)
	}
	analysis := `{"ask":{"reason":"Video tidak cukup memastikan klaim 'barang retak'. Yang kurang: foto detail.","draft_question":"Boleh kirim foto detail?","max_chars":500},"model_observation":{"claim_status":"unverifiable_from_video","missing_evidence":"foto detail","suggested_question":"Boleh kirim foto detail?"},"verdict":{"title":"Belum jelas","text":"Bukti belum cukup.","confidence":"low"},"options":[{"key":"accept","title":"Terima retur","loss":89000}],"findings":[],"rule_context":{"reason_code":"BROKEN","item_price":89000,"qty":1,"video_available":false,"buyer_video_available":false}}`
	if _, err := e.pool.Exec(context.Background(), `UPDATE cases SET status = 'needs_decision', revision = 4, analysis = $1, suggestion = NULL, buyer_thread = '[]', buyer_reply_status = 'none' WHERE shop_id = $2 AND id = 'R-01'`, analysis, shopID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE cases SET analysis = jsonb_set(analysis, '{model_observation,claim_status}', '"supported"') WHERE shop_id = $1 AND id = 'R-01'`, shopID); err != nil {
		t.Fatal(err)
	}
	if hidden := decode(t, e.do("GET", "/api/cases/R-01", cookies, false)); hidden["ask"] != nil {
		t.Fatalf("claim yang bisa diperiksa tidak boleh memperlihatkan ask: %v", hidden["ask"])
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE cases SET analysis = jsonb_set(analysis, '{model_observation,claim_status}', '"unverifiable_from_video"') WHERE shop_id = $1 AND id = 'R-01'`, shopID); err != nil {
		t.Fatal(err)
	}

	initial := decode(t, e.do("GET", "/api/cases/R-01", cookies, false))
	if initial["ask"] == nil || initial["buyer_reply_status"] != "none" {
		t.Fatalf("detail awal G4 = %v", initial)
	}
	if rec := postJSON(t, e.h, "/api/cases/R-01/ask", cookies, map[string]string{"question": "   "}, true); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("pertanyaan kosong: %d %s", rec.Code, rec.Body)
	}
	if rec := postJSON(t, e.h, "/api/cases/R-01/ask", cookies, map[string]string{"question": strings.Repeat("x", 501)}, true); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("pertanyaan terlalu panjang: %d %s", rec.Code, rec.Body)
	}
	if rec := postJSON(t, e.h, "/api/cases/R-01/ask", cookies, map[string]string{"question": "Boleh kirim foto detail?"}, true); rec.Code != http.StatusOK {
		t.Fatalf("kirim pertanyaan: %d %s", rec.Code, rec.Body)
	}
	waiting := decode(t, e.do("GET", "/api/cases/R-01", cookies, false))
	if waiting["status"] != "awaiting_buyer" || waiting["buyer_reply_status"] != "waiting" || waiting["ask"] != nil {
		t.Fatalf("detail menunggu = %v", waiting)
	}
	thread := waiting["buyer_thread"].([]any)
	if len(thread) != 1 || thread[0].(map[string]any)["direction"] != "to_buyer" {
		t.Fatalf("thread pertanyaan = %v", thread)
	}

	payload := map[string]string{
		"shop_id": shopID, "return_sn": returnSN, "body": "Ada retak <script>alert(1)</script> setelah dibuka.",
		"source": "mock", "external_id": "reply-01",
	}
	unauth := postJSON(t, e.h, "/internal/buyer-reply", nil, payload, false)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("ingress tanpa token: %d %s", unauth.Code, unauth.Body)
	}
	postReply := func() *httptest.ResponseRecorder {
		data, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/internal/buyer-reply", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer test-ingress-token")
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		return rec
	}
	if rec := postReply(); rec.Code != http.StatusAccepted {
		t.Fatalf("ingress balasan: %d %s", rec.Code, rec.Body)
	}
	if rec := postReply(); rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"duplicate":true`) {
		t.Fatalf("balasan duplikat: %d %s", rec.Code, rec.Body)
	}
	answered := decode(t, e.do("GET", "/api/cases/R-01", cookies, false))
	if answered["status"] != "needs_decision" || answered["buyer_reply_status"] != "answered" || answered["ask"] != nil {
		t.Fatalf("detail terjawab = %v", answered)
	}
	thread = answered["buyer_thread"].([]any)
	if len(thread) != 2 || thread[1].(map[string]any)["direction"] != "from_buyer" || thread[1].(map[string]any)["body"] != payload["body"] {
		t.Fatalf("thread balasan = %v", thread)
	}
	var kind, status string
	if err := e.pool.QueryRow(context.Background(), `SELECT kind, status FROM agent_runs WHERE shop_id = $1 AND case_id = 'R-01'`, shopID).Scan(&kind, &status); err != nil {
		t.Fatal(err)
	}
	if kind != "reeval_after_reply" || status != "queued" {
		t.Fatalf("reevaluation tidak mengantre: kind=%q status=%q", kind, status)
	}
	if rec := postJSON(t, e.h, "/api/cases/R-01/ask", cookies, map[string]string{"question": "Satu pertanyaan lagi?"}, true); rec.Code != http.StatusConflict {
		t.Fatalf("putaran kedua: %d %s", rec.Code, rec.Body)
	}
	if rec := postJSON(t, e.h, "/api/cases/R-01/cancel-ask", cookies, map[string]string{}, true); rec.Code != http.StatusConflict {
		t.Fatalf("batalkan saat tidak menunggu: %d %s", rec.Code, rec.Body)
	}
}

func TestG4CancelAskConsumesRoundAndRejectsLateReply(t *testing.T) {
	e := newEnv(t, "http")
	cookies := e.login(t)
	e.do("GET", "/api/cases", cookies, false)
	shopID := e.shopID(t, cookies)
	var returnSN string
	if err := e.pool.QueryRow(context.Background(), `SELECT return_sn FROM cases WHERE shop_id = $1 AND id = 'R-02'`, shopID).Scan(&returnSN); err != nil {
		t.Fatal(err)
	}
	analysis := `{"ask":{"draft_question":"Boleh kirim foto?"},"model_observation":{"claim_status":"unverifiable_from_video","missing_evidence":"foto","suggested_question":"Boleh kirim foto?"}}`
	if _, err := e.pool.Exec(context.Background(), `UPDATE cases SET status = 'awaiting_buyer', buyer_reply_status = 'waiting', analysis = $2,
		buyer_thread = jsonb_build_array(jsonb_build_object('direction', 'to_buyer', 'body', 'Boleh kirim foto?', 'at', '2026-12-25T10:00:00Z')),
		pending_question = 'Boleh kirim foto?', buyer_question_sent_at = now()
		WHERE shop_id = $1 AND id = 'R-02'`, shopID, analysis); err != nil {
		t.Fatal(err)
	}
	if rec := postJSON(t, e.h, "/api/cases/R-02/cancel-ask", cookies, map[string]string{}, true); rec.Code != http.StatusOK {
		t.Fatalf("batalkan pertanyaan: %d %s", rec.Code, rec.Body)
	}
	caseDetail := decode(t, e.do("GET", "/api/cases/R-02", cookies, false))
	if caseDetail["status"] != "needs_decision" || caseDetail["buyer_reply_status"] != "cancelled" || caseDetail["ask"] != nil {
		t.Fatalf("detail setelah batal = %v", caseDetail)
	}
	var cleared bool
	if err := e.pool.QueryRow(context.Background(), `SELECT pending_question IS NULL AND buyer_question_sent_at IS NULL FROM cases WHERE shop_id = $1 AND id = 'R-02'`, shopID).Scan(&cleared); err != nil || !cleared {
		t.Fatalf("pertanyaan tertunda tidak dibersihkan: cleared=%v err=%v", cleared, err)
	}
	if rec := postJSON(t, e.h, "/api/cases/R-02/cancel-ask", cookies, map[string]string{}, true); rec.Code != http.StatusConflict {
		t.Fatalf("batalkan di luar status menunggu: %d %s", rec.Code, rec.Body)
	}
	if rec := postJSON(t, e.h, "/api/cases/R-02/ask", cookies, map[string]string{"question": "Pertanyaan kedua?"}, true); rec.Code != http.StatusConflict {
		t.Fatalf("putaran kedua setelah batal: %d %s", rec.Code, rec.Body)
	}

	payload := map[string]string{"shop_id": shopID, "return_sn": returnSN, "body": "Balasan terlambat", "source": "mock", "external_id": "late-reply"}
	data, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/internal/buyer-reply", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-ingress-token")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "buyer_reply_unavailable") {
		t.Fatalf("balasan setelah batal: %d %s", rec.Code, rec.Body)
	}
}
