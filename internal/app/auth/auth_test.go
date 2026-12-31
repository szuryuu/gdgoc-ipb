package auth_test

import (
	"net"
	"net/http/httptest"
	"testing"

	"saksiretur/internal/app/auth"
)

func cidr(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

func req(remoteAddr, xff string) *httptest.ResponseRecorder {
	_ = xff
	return nil // unused; we build requests below
}

func TestClientIPNoTrustedProxies(t *testing.T) {
	// Tanpa trusted proxies, XFF selalu diabaikan.
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "1.2.3.4:50000"
	r.Header.Set("X-Forwarded-For", "9.9.9.9")

	got := auth.ClientIP(r, nil)
	if got != "1.2.3.4" {
		t.Errorf("ClientIP = %q, want 1.2.3.4 (XFF harus diabaikan)", got)
	}
}

func TestClientIPXFFSpoofFromDirectClient(t *testing.T) {
	// Klien langsung (bukan proxy) menyertakan XFF palsu → diabaikan.
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "5.6.7.8:12345"
	r.Header.Set("X-Forwarded-For", "1.1.1.1") // klien palsu mencoba nyamar jadi 1.1.1.1

	trustedProxies := []*net.IPNet{cidr("10.0.0.0/8")} // 5.6.7.8 bukan proxy tepercaya
	got := auth.ClientIP(r, trustedProxies)
	if got != "5.6.7.8" {
		t.Errorf("ClientIP = %q, want 5.6.7.8 (XFF palsu harus diabaikan)", got)
	}
}

func TestClientIPXFFTrustedProxy(t *testing.T) {
	// RemoteAddr adalah proxy tepercaya → ambil IP klien dari XFF.
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "10.0.0.1:8080" // proxy tepercaya
	r.Header.Set("X-Forwarded-For", "203.0.113.5, 10.0.0.2")
	// 10.0.0.2 (kanan) = trusted proxy; 203.0.113.5 = IP klien sesungguhnya

	trustedProxies := []*net.IPNet{cidr("10.0.0.0/8")}
	got := auth.ClientIP(r, trustedProxies)
	if got != "203.0.113.5" {
		t.Errorf("ClientIP = %q, want 203.0.113.5", got)
	}
}

func TestClientIPXFFAllTrusted(t *testing.T) {
	// Semua IP di XFF adalah proxy tepercaya → pakai RemoteAddr.
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "10.0.0.1:0"
	r.Header.Set("X-Forwarded-For", "10.0.0.3, 10.0.0.2")

	trustedProxies := []*net.IPNet{cidr("10.0.0.0/8")}
	got := auth.ClientIP(r, trustedProxies)
	if got != "10.0.0.1" {
		t.Errorf("ClientIP = %q, want 10.0.0.1 (semua XFF trusted → fallback ke RemoteAddr)", got)
	}
}

func TestClientIPNoXFF(t *testing.T) {
	// Ada proxy tepercaya tapi tidak ada XFF header → pakai RemoteAddr.
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "10.0.0.1:0"

	trustedProxies := []*net.IPNet{cidr("10.0.0.0/8")}
	got := auth.ClientIP(r, trustedProxies)
	if got != "10.0.0.1" {
		t.Errorf("ClientIP = %q, want 10.0.0.1", got)
	}
}
