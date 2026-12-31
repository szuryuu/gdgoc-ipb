package api_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"saksiretur/internal/mock/api"
	"saksiretur/internal/mock/sign"
	"saksiretur/internal/mock/state"
	"saksiretur/seed"
)

const (
	listPath      = "/api/v2/returns/get_return_list"
	detailPath    = "/api/v2/returns/get_return_detail"
	evidencePath  = "/api/v2/returns/get_evidence_file"
	orderPath     = "/api/v2/order/get_order_detail"
	orderListPath = "/api/v2/order/get_order_list"
	demoPath      = "/api/v2/demo/create_return"
	partner       = "1000001"
	key           = "kunci-uji"
)

var now = time.Unix(1_800_000_000, 0)

func store(t *testing.T) *state.Store {
	t.Helper()
	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := state.Load(data, now)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func handler(s *state.Store) http.Handler {
	media := fstest.MapFS{"bottle.svg": {Data: []byte("<svg/>")}}
	return api.New(api.Config{PartnerID: partner, PartnerKey: key, Now: func() time.Time { return now }, Store: s, Media: media})
}

func call(h http.Handler, path string, q url.Values) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?"+q.Encode(), nil))
	return rec
}

func signedQuery(k, pid, path string, ts time.Time, extra url.Values) url.Values {
	t := strconv.FormatInt(ts.Unix(), 10)
	q := url.Values{"partner_id": {pid}, "timestamp": {t}, "sign": {sign.Sign(k, pid, path, t, "", "")}}
	for name, v := range extra {
		q[name] = v
	}
	return q
}

type listResp struct {
	Error    string `json:"error"`
	Message  string `json:"message"`
	Request  string `json:"request_id"`
	Response struct {
		More   bool           `json:"more"`
		Return []state.Return `json:"return"`
	} `json:"response"`
}

func signedShopQuery(k, pid, path, shopID string, ts time.Time, extra url.Values) url.Values {
	t := strconv.FormatInt(ts.Unix(), 10)
	q := url.Values{"partner_id": {pid}, "timestamp": {t}, "shop_id": {shopID}, "sign": {sign.Sign(k, pid, path, t, "", shopID)}}
	for name, v := range extra {
		q[name] = v
	}
	return q
}

func TestSignatureGate(t *testing.T) {
	bad := signedQuery(key, partner, listPath, now, nil)
	bad.Set("sign", strings.Repeat("0", 64))

	for _, tc := range []struct {
		name   string
		q      url.Values
		status int
		code   string
	}{
		{"tanda tangan benar", signedQuery(key, partner, listPath, now, nil), 200, ""},
		{"tanpa parameter", url.Values{}, 400, "error_param"},
		{"tanpa sign", url.Values{"partner_id": {partner}, "timestamp": {"1800000000"}}, 400, "error_param"},
		{"sign salah", bad, 403, "error_sign"},
		{"kunci salah", signedQuery("kunci-lain", partner, listPath, now, nil), 403, "error_sign"},
		{"partner salah", signedQuery(key, "999", listPath, now, nil), 403, "error_sign"},
		{"timestamp kedaluwarsa", signedQuery(key, partner, listPath, now.Add(-sign.MaxSkew-time.Second), nil), 403, "error_sign"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(handler(nil), listPath, tc.q)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.status, rec.Body)
			}
			var got listResp
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Error != tc.code || got.Request == "" {
				t.Fatalf("error = %q request_id = %q, want %q dan request_id terisi", got.Error, got.Request, tc.code)
			}
		})
	}
}

func TestEmptyKeyNeverVerifies(t *testing.T) {
	h := api.New(api.Config{PartnerID: partner, PartnerKey: "", Now: func() time.Time { return now }})
	rec := call(h, listPath, signedQuery("", partner, listPath, now, nil))
	if rec.Code != 403 {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestEmptyStoreReturnsEmptyList(t *testing.T) {
	rec := call(handler(nil), listPath, signedQuery(key, partner, listPath, now, nil))
	var got listResp
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || got.Response.Return == nil || len(got.Response.Return) != 0 || got.Response.More {
		t.Fatalf("got %d %s; want response.return = [] (bukan null)", rec.Code, rec.Body)
	}
}

func TestSeedReturnsAndPaging(t *testing.T) {
	h := handler(store(t))
	get := func(extra url.Values) listResp {
		rec := call(h, listPath, signedQuery(key, partner, listPath, now, extra))
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var l listResp
		if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}

	all := get(nil).Response.Return
	if len(all) != 8 {
		t.Fatalf("seed berisi %d retur, want 8", len(all))
	}
	first := all[0]
	if first.ReturnSN != "2612110187" || first.Status != "REQUESTED" || first.RefundAmount != 89000 || first.Currency != "IDR" {
		t.Errorf("retur pertama (padanan R-01) salah: %+v", first)
	}
	if first.DueDate != now.Add(320*time.Minute).Unix() || first.CreateTime != now.Add(-300*time.Minute).Unix() {
		t.Errorf("waktu relatif salah: due=%d create=%d", first.DueDate, first.CreateTime)
	}
	if len(first.Image) != 1 || !strings.HasPrefix(first.Image[0], "http://example.com/media/") {
		t.Errorf("image harus URL absolut ke mock: %v", first.Image)
	}
	if last := all[7]; last.Status != "ACCEPTED" || last.DueDate != 0 {
		t.Errorf("R-08 harus ACCEPTED tanpa tenggat: %+v", last)
	}

	p0 := get(url.Values{"page_no": {"0"}, "page_size": {"5"}})
	p1 := get(url.Values{"page_no": {"1"}, "page_size": {"5"}})
	if len(p0.Response.Return) != 5 || !p0.Response.More || len(p1.Response.Return) != 3 || p1.Response.More {
		t.Errorf("paginasi salah: %d/%v lalu %d/%v", len(p0.Response.Return), p0.Response.More, len(p1.Response.Return), p1.Response.More)
	}

	rec := call(h, listPath, signedQuery(key, partner, listPath, now, url.Values{"page_size": {"0"}}))
	if rec.Code != 400 {
		t.Errorf("page_size=0: status %d, want 400", rec.Code)
	}
}

func TestOrderDetail(t *testing.T) {
	h := handler(store(t))
	var got struct {
		Response struct {
			OrderList []state.Order `json:"order_list"`
		} `json:"response"`
	}
	rec := call(h, orderPath, signedQuery(key, partner, orderPath, now, url.Values{"order_sn_list": {"261209HC4P7R1D,NOPE"}}))
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	o := got.Response.OrderList
	if len(o) != 1 || o[0].OrderSN != "261209HC4P7R1D" || o[0].ActualShippingFee != 11000 || o[0].TotalAmount != 100000 ||
		len(o[0].ItemList) != 1 || o[0].ShipTime == 0 {
		t.Fatalf("order_list salah: %+v", o)
	}

	if rec := call(h, orderPath, signedQuery(key, partner, orderPath, now, nil)); rec.Code != 400 {
		t.Errorf("tanpa order_sn_list: status %d, want 400", rec.Code)
	}
	if rec := call(h, orderPath, url.Values{"order_sn_list": {"x"}}); rec.Code != 400 {
		t.Errorf("tanpa tanda tangan: status %d, want 400", rec.Code)
	}
}

func TestOrderListPagingAndFields(t *testing.T) {
	h := handler(store(t))
	type orderListPage struct {
		More  bool
		Items []state.Order
	}
	get := func(extra url.Values) orderListPage {
		var got struct {
			Response struct {
				More  bool          `json:"more"`
				Items []state.Order `json:"order_list"`
			} `json:"response"`
		}
		rec := call(h, orderListPath, signedQuery(key, partner, orderListPath, now, extra))
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return orderListPage{More: got.Response.More, Items: got.Response.Items}
	}

	all := get(nil)
	if all.More || len(all.Items) != 8 {
		t.Fatalf("daftar pesanan: more=%v len=%d", all.More, len(all.Items))
	}
	if all.Items[0].OrderSN != "261210GL8Q1N4S" || all.Items[0].ShipTime == 0 || len(all.Items[0].ItemList) != 1 {
		t.Fatalf("pesanan terbaru tidak sesuai: %+v", all.Items[0])
	}
	page := get(url.Values{"page_size": {"3"}})
	if !page.More || len(page.Items) != 3 {
		t.Fatalf("paginasi daftar pesanan: more=%v len=%d", page.More, len(page.Items))
	}
}

func TestOrderListIsolatedPerShop(t *testing.T) {
	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	reg := state.NewRegistry(data, nil, func() time.Time { return now })
	shopA, shopB := "shop-order-a", "shop-order-b"
	if err := reg.StoreFor(shopA).RegisterDemo(state.Return{
		ReturnSN: "DEMO-RET-UJI", OrderSN: "PESAN-UJI-01", Status: "REQUESTED",
		Item: []state.Item{{Name: "Barang uji", ItemPrice: 89000, Amount: 1}},
	}, state.Order{
		OrderSN: "PESAN-UJI-01", OrderStatus: "COMPLETED", ShipTime: now.Unix() - 60,
		ItemList: []state.OrderItem{{ItemName: "Barang uji", ModelQuantityPurchased: 1, ModelOriginalPrice: 89000}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	h := api.New(api.Config{PartnerID: partner, PartnerKey: key, Now: func() time.Time { return now }, Registry: reg})
	list := func(shopID string) []state.Order {
		var got struct {
			Response struct {
				Items []state.Order `json:"order_list"`
			} `json:"response"`
		}
		rec := call(h, orderListPath, signedShopQuery(key, partner, orderListPath, shopID, now, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("shop %s: %d %s", shopID, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got.Response.Items
	}
	if got := list(shopA); len(got) != 9 || got[0].OrderSN != "PESAN-UJI-01" {
		t.Fatalf("pesanan toko A: len=%d first=%v", len(got), got)
	}
	if got := list(shopB); len(got) != 8 {
		t.Fatalf("pesanan toko B ikut mendapat pesanan uji: len=%d", len(got))
	}
}

func TestDemoCreateReturnIsSignedAndGated(t *testing.T) {
	makeReq := func(path string, q url.Values) *http.Request {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		for key, value := range map[string]string{"item_name": "Botol uji", "order_sn": "PESAN-UJI-01", "reason": "ITEM_DAMAGED", "complaint": "Barang retak", "price": "89000"} {
			_ = w.WriteField(key, value)
		}
		part, _ := w.CreateFormFile("buyer_video", "buyer.mp4")
		_, _ = part.Write([]byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'})
		_ = w.Close()
		r := httptest.NewRequest(http.MethodPost, path+"?"+q.Encode(), &body)
		r.Header.Set("Content-Type", w.FormDataContentType())
		return r
	}
	st := store(t)
	disabled := api.New(api.Config{PartnerID: partner, PartnerKey: key, Now: func() time.Time { return now }, Store: st, MediaDir: t.TempDir()})
	rec := httptest.NewRecorder()
	disabled.ServeHTTP(rec, makeReq(demoPath, signedShopQuery(key, partner, demoPath, "shop-uji", now, nil)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("demo nonaktif status %d", rec.Code)
	}

	dir := t.TempDir()
	h := api.New(api.Config{PartnerID: partner, PartnerKey: key, Now: func() time.Time { return now }, Store: st, MediaDir: dir, DemoMode: true})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(demoPath, signedShopQuery(key, partner, demoPath, "shop-uji", now, nil)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create demo: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Response struct {
			ReturnSN string `json:"return_sn"`
		} `json:"response"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.Response.ReturnSN, "DEMO-MOCK-") {
		t.Fatalf("return_sn %q", out.Response.ReturnSN)
	}
	mediaQ := signedShopQuery(key, partner, evidencePath, "shop-uji", now, url.Values{"return_sn": {out.Response.ReturnSN}, "name": {"buyer.mp4"}})
	media := call(h, evidencePath, mediaQ)
	if media.Code != http.StatusOK || media.Body.Len() != 12 {
		t.Fatalf("media demo: %d %q", media.Code, media.Body)
	}
	bad := httptest.NewRecorder()
	h.ServeHTTP(bad, makeReq(demoPath, url.Values{"shop_id": {"shop-uji"}}))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("tanpa tanda tangan: %d", bad.Code)
	}
}

func TestMediaAndHealthz(t *testing.T) {
	h := handler(nil)
	if rec := call(h, "/media/bottle.svg", nil); rec.Code != 200 || rec.Body.String() != "<svg/>" {
		t.Errorf("media: %d %q", rec.Code, rec.Body)
	}
	if rec := call(h, "/healthz", nil); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"ok":true}` {
		t.Errorf("healthz: %d %q", rec.Code, rec.Body)
	}
}

func TestReturnDetail(t *testing.T) {
	h := handler(store(t))
	var got struct {
		Error    string `json:"error"`
		Response struct {
			state.ReturnDetail
		} `json:"response"`
	}
	rec := call(h, detailPath, signedQuery(key, partner, detailPath, now, url.Values{"return_sn": {"2612110187"}}))
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	d := got.Response.ReturnDetail
	if d.ReturnSN != "2612110187" || d.TextReason != "Tutup botolnya tidak ada" || d.RefundAmount != 89000 || d.DueDate == 0 {
		t.Errorf("detail salah: %+v", d)
	}
	if len(d.Evidence) != 1 || d.Evidence[0].Name != "bottle.svg" || d.Evidence[0].Type != "image" {
		t.Errorf("evidence = %+v, want [bottle.svg image]", d.Evidence)
	}
	if len(d.Image) != 1 || !strings.HasPrefix(d.Image[0], "http://example.com/media/") {
		t.Errorf("image detail harus URL absolut: %v", d.Image)
	}

	// R-05 (paket tidak sampai): pembeli tidak melampirkan bukti, daftar tetap [] bukan null.
	rec = call(h, detailPath, signedQuery(key, partner, detailPath, now, url.Values{"return_sn": {"2612090133"}}))
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Response.Evidence == nil || len(got.Response.Evidence) != 0 {
		t.Errorf("evidence R-05 = %#v, want []", got.Response.Evidence)
	}

	for _, tc := range []struct {
		name   string
		q      url.Values
		status int
		code   string
	}{
		{"tanpa return_sn", signedQuery(key, partner, detailPath, now, nil), 400, "error_param"},
		{"return_sn tak dikenal", signedQuery(key, partner, detailPath, now, url.Values{"return_sn": {"NOPE"}}), 400, "error_param"},
		{"tanpa tanda tangan", url.Values{"return_sn": {"2612110187"}}, 400, "error_param"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(h, detailPath, tc.q)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.status, rec.Body)
			}
			var env struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &env)
			if env.Error != tc.code {
				t.Errorf("error = %q, want %q", env.Error, tc.code)
			}
		})
	}
}

// get_return_detail tidak boleh mengubah state: slice Image pada salinan berbagi larik dengan
// store, jadi menulis di tempat menyambung base berulang kali tiap panggilan (URL ganda).
func TestReturnDetailImageStableAcrossCalls(t *testing.T) {
	h := handler(store(t))
	q := signedQuery(key, partner, detailPath, now, url.Values{"return_sn": {"2612110187"}})
	var got struct {
		Response struct {
			state.ReturnDetail
		} `json:"response"`
	}
	for i := 0; i < 3; i++ {
		rec := call(h, detailPath, q)
		if rec.Code != 200 {
			t.Fatalf("panggilan ke-%d: status %d: %s", i, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := "http://example.com/media/bottle.svg"
		if len(got.Response.Image) != 1 || got.Response.Image[0] != want {
			t.Fatalf("panggilan ke-%d: image = %v, want [%s] (URL menumpuk di state)", i, got.Response.Image, want)
		}
	}
	// get_return_list sesudahnya juga tidak boleh ikut tercemar.
	rec := call(h, listPath, signedQuery(key, partner, listPath, now, nil))
	var l listResp
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	if len(l.Response.Return) == 0 || l.Response.Return[0].Image[0] != "http://example.com/media/bottle.svg" {
		t.Errorf("list setelah detail: image = %v", l.Response.Return[0].Image)
	}
}

func TestSeedVideoEvidenceSupportsRange(t *testing.T) {
	data := seedData(t)
	data = bytes.Replace(data, []byte(`"name": "bottle.svg",
        "type": "image"`), []byte(`"name": "packing.mp4",
        "type": "video"`), 1)
	st, err := state.Load(data, now)
	if err != nil {
		t.Fatal(err)
	}
	h := api.New(api.Config{
		PartnerID: partner, PartnerKey: key, Now: func() time.Time { return now }, Store: st,
		Media: fstest.MapFS{"packing.mp4": {Data: []byte("0123456789ab")}},
	})
	q := signedQuery(key, partner, evidencePath, now, url.Values{"return_sn": {"2612110187"}, "name": {"packing.mp4"}})
	req := httptest.NewRequest(http.MethodGet, evidencePath+"?"+q.Encode(), nil)
	req.Header.Set("Range", "bytes=4-7")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "4567" || rec.Header().Get("Content-Range") != "bytes 4-7/12" {
		t.Fatalf("seed video range: status=%d body=%q range=%q", rec.Code, rec.Body, rec.Header().Get("Content-Range"))
	}
	if rec.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("seed video Content-Type = %q", rec.Header().Get("Content-Type"))
	}
}

func seedData(t *testing.T) []byte {
	t.Helper()
	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEvidenceFile(t *testing.T) {
	h := handler(store(t))
	okQ := func(sn, name string) url.Values {
		return signedQuery(key, partner, evidencePath, now, url.Values{"return_sn": {sn}, "name": {name}})
	}

	rec := call(h, evidencePath, okQ("2612110187", "bottle.svg"))
	if rec.Code != 200 || rec.Body.String() != "<svg/>" {
		t.Fatalf("status %d body %q", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Errorf("Content-Type = %q", ct)
	}

	for _, tc := range []struct {
		name   string
		q      url.Values
		status int
		code   string
	}{
		{"nama bukan bukti retur itu", okQ("2612110187", "sandal.svg"), 404, "error_not_found"},
		{"retur tak dikenal", okQ("NOPE", "bottle.svg"), 404, "error_not_found"},
		{"tanpa bukti di retur", okQ("2612090133", "bottle.svg"), 404, "error_not_found"},
		{"lintas jalur ditolak", okQ("2612110187", "../cases.json"), 404, "error_not_found"},
		{"tanpa parameter", signedQuery(key, partner, evidencePath, now, nil), 400, "error_param"},
		{"tanpa tanda tangan", url.Values{"return_sn": {"2612110187"}, "name": {"bottle.svg"}}, 400, "error_param"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(h, evidencePath, tc.q)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.status, rec.Body)
			}
			var env struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &env)
			if env.Error != tc.code {
				t.Errorf("error = %q, want %q", env.Error, tc.code)
			}
		})
	}
}
