// Package sign memeriksa tanda tangan HMAC-SHA256 gaya Shopee Open Platform v2.
package sign_test

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"returjaga/internal/mock/sign"
)

// TestShopIDIncludedInSigningString membuktikan bahwa shop_id memengaruhi nilai HMAC.
// Dua tanda tangan dengan shop_id yang berbeda harus berbeda dari satu sama lain
// dan dari tanda tangan yang dibuat tanpa shop_id.
func TestShopIDIncludedInSigningString(t *testing.T) {
	key, pid, path, ts := "rahasia", "partner1", "/api/v2/returns/get_return_list", "1700000000"

	signA := sign.Sign(key, pid, path, ts, "", "shopA")
	signB := sign.Sign(key, pid, path, ts, "", "shopB")
	signNone := sign.Sign(key, pid, path, ts, "", "")

	if signA == signNone {
		t.Error("shop_id 'shopA' dan '' menghasilkan tanda tangan yang sama")
	}
	if signB == signNone {
		t.Error("shop_id 'shopB' dan '' menghasilkan tanda tangan yang sama")
	}
	if signA == signB {
		t.Error("shop_id 'shopA' dan 'shopB' menghasilkan tanda tangan yang sama")
	}
}

// TestTamperedShopIDRejected membuktikan bahwa mengubah shop_id setelah penandatanganan
// membuat verifikasi gagal. Ini adalah jaminan bahwa shop_id terikat secara kriptografis
// ke tanda tangan dan tidak bisa diganti tanpa membatalkan tanda tangan.
func TestTamperedShopIDRejected(t *testing.T) {
	const (
		key       = "rahasia"
		pid       = "partner1"
		path      = "/api/v2/returns/get_return_list"
		ts        = "1700000000"
		origShop  = "shop_demo_abc123"
		tampShop  = "shop_demo_xyz999"
	)
	now := time.Unix(1700000000, 0)

	// Buat tanda tangan yang sah dengan origShop.
	goodSign := sign.Sign(key, pid, path, ts, "", origShop)

	// Request sah: shop_id = origShop, sign sesuai.
	qGood := url.Values{
		"partner_id": {pid},
		"timestamp":  {ts},
		"shop_id":    {origShop},
		"sign":       {goodSign},
	}
	if err := sign.Verify(key, pid, path, qGood, now); err != nil {
		t.Fatalf("request sah ditolak: %v", err)
	}

	// Ubah shop_id ke tampShop tanpa memperbarui tanda tangan.
	qTampered := url.Values{
		"partner_id": {pid},
		"timestamp":  {ts},
		"shop_id":    {tampShop}, // diubah
		"sign":       {goodSign}, // tanda tangan lama
	}
	err := sign.Verify(key, pid, path, qTampered, now)
	if err == nil {
		t.Fatal("shop_id yang diubah setelah penandatanganan harus ditolak")
	}
	if !errors.Is(err, sign.ErrBadSign) {
		t.Errorf("error = %v, want ErrBadSign", err)
	}
}

// TestVerifyShopIDAbsentVsPresent: sign tanpa shop_id tidak valid untuk request dengan shop_id.
func TestVerifyShopIDAbsentVsPresent(t *testing.T) {
	const (
		key  = "rahasia"
		pid  = "partner1"
		path = "/api/v2/returns/get_return_list"
		ts   = "1700000000"
	)
	now := time.Unix(1700000000, 0)

	// Tanda tangan dibuat tanpa shop_id.
	signNoShop := sign.Sign(key, pid, path, ts, "", "")

	// Dipakai pada request yang membawa shop_id → harus ditolak.
	q := url.Values{
		"partner_id": {pid},
		"timestamp":  {ts},
		"shop_id":    {"shop_xyz"}, // ada shop_id tapi tanda tangan dibuat tanpa
		"sign":       {signNoShop},
	}
	err := sign.Verify(key, pid, path, q, now)
	if err == nil {
		t.Fatal("tanda tangan tanpa shop_id harus ditolak untuk request yang membawa shop_id")
	}
	if !errors.Is(err, sign.ErrBadSign) {
		t.Errorf("error = %v, want ErrBadSign", err)
	}
}
