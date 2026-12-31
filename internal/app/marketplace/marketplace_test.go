package marketplace_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"saksiretur/internal/app/marketplace"
)

func TestSignedURL(t *testing.T) {
	cr := marketplace.Credentials{PartnerID: "10", PartnerKey: "k", ShopID: "20", AccessToken: "tok"}
	now := time.Unix(1_800_000_000, 0)
	raw := marketplace.SignedURL("http://x/", "/api/v2/a/b", cr, now, url.Values{"page_no": {"0"}})
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	want := marketplace.Sign("k", "10", "/api/v2/a/b", "1800000000", "tok", "20")
	if u.Path != "/api/v2/a/b" || q.Get("sign") != want || q.Get("shop_id") != "20" || q.Get("access_token") != "tok" || q.Get("page_no") != "0" {
		t.Fatalf("URL salah: %s", raw)
	}
	// tanpa shop_id/access_token, keduanya tidak dikirim dan tidak ikut ditandatangani
	q2, _ := url.Parse(marketplace.SignedURL("http://x", "/p", marketplace.Credentials{PartnerID: "10", PartnerKey: "k"}, now, nil))
	if q2.Query().Has("shop_id") || q2.Query().Has("access_token") || q2.Query().Get("sign") != marketplace.Sign("k", "10", "/p", "1800000000", "", "") {
		t.Fatalf("URL tanpa shop salah: %s", q2)
	}
}

func TestGetFileRangePreserves416Headers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Range", "bytes */12")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	}))
	defer srv.Close()
	_, err := marketplace.NewClient(srv.URL, marketplace.Credentials{}).GetFileRange(context.Background(), "/media", nil, "bytes=99-100")
	var me *marketplace.Error
	if !errors.As(err, &me) || me.Status != http.StatusRequestedRangeNotSatisfiable || me.Header.Get("Content-Range") != "bytes */12" {
		t.Fatalf("err = %#v, want 416 with Content-Range", err)
	}
}

func TestGetFailureModes(t *testing.T) {
	respond := func(status int, body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	}
	var out struct{ N int }
	for _, tc := range []struct {
		name       string
		status     int
		body       string
		wantStatus int
		wantCode   string
	}{
		{"HTTP 403 dengan pembungkus", 403, `{"error":"error_sign","message":"salah"}`, 403, "error_sign"},
		{"HTTP 200 tetapi error terisi", 200, `{"error":"error_busy","message":"sibuk"}`, 200, "error_busy"},
		{"HTTP 502 bukan JSON", 502, `<html>`, 502, ""},
		{"HTTP 200 bukan JSON", 200, `<html>`, 200, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := respond(tc.status, tc.body)
			defer srv.Close()
			err := marketplace.NewClient(srv.URL, marketplace.Credentials{PartnerID: "1", PartnerKey: "k"}).Get(context.Background(), "/p", nil, &out)
			var me *marketplace.Error
			if !errors.As(err, &me) || me.Status != tc.wantStatus || me.Code != tc.wantCode {
				t.Fatalf("err = %#v, want *Error status %d code %q", err, tc.wantStatus, tc.wantCode)
			}
		})
	}

	t.Run("sukses", func(t *testing.T) {
		srv := respond(200, `{"error":"","response":{"N":7}}`)
		defer srv.Close()
		if err := marketplace.NewClient(srv.URL, marketplace.Credentials{}).Get(context.Background(), "/p", nil, &out); err != nil || out.N != 7 {
			t.Fatalf("out = %+v, err = %v", out, err)
		}
	})
	t.Run("server mati", func(t *testing.T) {
		srv := respond(200, `{}`)
		srv.Close()
		err := marketplace.NewClient(srv.URL, marketplace.Credentials{}).Get(context.Background(), "/p", nil, &out)
		var me *marketplace.Error
		if !errors.As(err, &me) || me.Status != 0 {
			t.Fatalf("err = %v, want *Error status 0", err)
		}
	})
}
