package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"returjaga/internal/mock/api"
	"returjaga/internal/mock/sign"
	"returjaga/internal/mock/state"
	"returjaga/seed"
)

const (
	listPath  = "/api/v2/returns/get_return_list"
	orderPath = "/api/v2/order/get_order_detail"
	partner   = "1000001"
	key       = "kunci-uji"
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

func TestMediaAndHealthz(t *testing.T) {
	h := handler(nil)
	if rec := call(h, "/media/bottle.svg", nil); rec.Code != 200 || rec.Body.String() != "<svg/>" {
		t.Errorf("media: %d %q", rec.Code, rec.Body)
	}
	if rec := call(h, "/healthz", nil); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"ok":true}` {
		t.Errorf("healthz: %d %q", rec.Code, rec.Body)
	}
}
