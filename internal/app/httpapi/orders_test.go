package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func orderItems(t *testing.T, e *env, cookies []*http.Cookie, path string) []map[string]any {
	t.Helper()
	rec := e.do(http.MethodGet, path, cookies, false)
	if rec.Code != http.StatusOK {
		t.Fatalf("daftar pesanan: %d %s", rec.Code, rec.Body)
	}
	body := decode(t, rec)
	items, ok := body["orders"].([]any)
	if !ok {
		t.Fatalf("orders bukan array: %v", body)
	}
	out := make([]map[string]any, len(items))
	for i, raw := range items {
		out[i] = raw.(map[string]any)
	}
	return out
}

func TestListOrdersSearchOrderAndMetadata(t *testing.T) {
	e, _ := newPackingEnv(t)
	cookies := e.login(t)
	items := orderItems(t, e, cookies, "/api/orders")
	if len(items) != 8 {
		t.Fatalf("jumlah pesanan: %d", len(items))
	}
	if items[0]["order_sn"] != "261210GL8Q1N4S" || items[0]["has_packing"] != false {
		t.Fatalf("urutan default: %v", items[0])
	}
	first := items[0]
	if first["case_id"] != "R-07" || first["decision_sent"] != false || first["item_name"] != "Set gelas kaca isi 6" || first["ship_time"] == "" {
		t.Fatalf("metadata pesanan pertama: %v", first)
	}

	found := orderItems(t, e, cookies, "/api/orders?q=botol&limit=1")
	if len(found) != 1 || found[0]["order_sn"] != packingOrder {
		t.Fatalf("pencarian nama barang: %v", found)
	}
	if got := orderItems(t, e, cookies, "/api/orders?q=261209HC4P7R1D"); len(got) != 1 || got[0]["item_name"] != "Botol minum 1 L + tutup" {
		t.Fatalf("pencarian nomor pesanan: %v", got)
	}
}

func TestListOrdersPackingDecisionAndShopIsolation(t *testing.T) {
	e, _ := newPackingEnv(t)
	shopA := e.login(t)
	shopAID := e.shopID(t, shopA)
	_ = orderItems(t, e, shopA, "/api/orders") // sinkronkan kasus seed ke toko A
	if _, err := e.pool.Exec(t.Context(), `
		INSERT INTO packing_videos (shop_id, order_sn, filename, size_bytes, duration_s, storage_path)
		VALUES ($1, $2, 'packing.mp4', 1, 1, 'packing/' || $1 || '/' || $2 || '/packing.mp4')`, shopAID, "261210MK5R2V7J"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `
		INSERT INTO audit_entries (id, shop_id, at, case_id, item, action, endpoints, approved_by, result, payload_hash)
		VALUES ('sent-order-picker', $1, now(), 'R-01', 'Botol uji', 'Terima retur', ARRAY['returns.confirm'], 'Dewi', 'sent', 'hash')`, shopAID); err != nil {
		t.Fatal(err)
	}

	got := orderItems(t, e, shopA, "/api/orders?q=261209HC4P7R1D")
	if len(got) != 1 || got[0]["has_packing"] != false || got[0]["decision_sent"] != true || got[0]["case_id"] != "R-01" {
		t.Fatalf("metadata pesanan toko A: %v", got)
	}

	shopB := e.login(t)
	got = orderItems(t, e, shopB, "/api/orders?q=261210MK5R2V7J")
	if len(got) != 1 || got[0]["has_packing"] != false || got[0]["decision_sent"] != false {
		t.Fatalf("metadata toko B bocor dari toko A: %v", got)
	}

	all := orderItems(t, e, shopA, "/api/orders")
	if all[0]["order_sn"] == "261210MK5R2V7J" {
		t.Fatalf("pesanan dengan video tetap berada di kelompok awal: %v", all[0])
	}
}

func TestListOrdersNeedsSessionAndLimitValidation(t *testing.T) {
	e, _ := newPackingEnv(t)
	errorShape(t, e.do(http.MethodGet, "/api/orders", nil, false), http.StatusUnauthorized, "unauthenticated")
	cookies := e.login(t)
	rec := e.do(http.MethodGet, "/api/orders?limit=0", cookies, false)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("limit invalid: %d %s", rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] == nil {
		t.Fatalf("respons limit invalid: %s", rec.Body)
	}
}
