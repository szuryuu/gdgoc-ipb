package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"saksiretur/internal/mock/api"
)

func TestAskBuyerPostsAuthenticatedCallbackByShopAndReturn(t *testing.T) {
	type callback struct {
		shopID        string
		returnSN      string
		body          string
		source        string
		externalID    string
		at            string
		authorization string
	}
	got := make(chan callback, 1)
	callbackServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			ShopID     string `json:"shop_id"`
			ReturnSN   string `json:"return_sn"`
			Body       string `json:"body"`
			Source     string `json:"source"`
			ExternalID string `json:"external_id"`
			At         string `json:"at"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		got <- callback{payload.ShopID, payload.ReturnSN, payload.Body, payload.Source, payload.ExternalID, payload.At, r.Header.Get("Authorization")}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer callbackServer.Close()

	h := api.New(api.Config{
		PartnerID: partner, PartnerKey: key, Now: func() time.Time { return now }, Store: store(t),
		AppInternalURL: callbackServer.URL, InternalIngressToken: "internal-test-token",
	})
	shopID, returnSN := "app-shop-1", "2612110187"
	path := "/api/v2/returns/ask"
	q := signedShopQuery(key, partner, path, "market-shop-1", now, nil)
	payload := `{"shop_id":"` + shopID + `","return_sn":"` + returnSN + `","question":"Boleh kirim foto detail?","idempotency_key":"g4-` + returnSN + `"}`
	req := httptest.NewRequest(http.MethodPost, path+"?"+q.Encode(), strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ask: %d %s", rec.Code, rec.Body)
	}
	select {
	case result := <-got:
		if result.shopID != shopID || result.returnSN != returnSN || result.source != "mock" || result.externalID != "mock-reply-g4-"+returnSN || result.authorization != "Bearer internal-test-token" || result.at == "" {
			t.Fatalf("callback = %#v", result)
		}
		if !strings.Contains(result.body, "Kerusakan") {
			t.Fatalf("reply body = %q", result.body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("callback internal tidak diterima")
	}
}
