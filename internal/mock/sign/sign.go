// Package sign memeriksa tanda tangan HMAC-SHA256 gaya Shopee Open Platform v2.
package sign

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strconv"
	"time"
)

// MaxSkew adalah selisih waktu terbesar yang diterima antara timestamp request dan jam server.
const MaxSkew = 5 * time.Minute

var (
	ErrMissingParam = errors.New("partner_id, timestamp, dan sign wajib ada dan timestamp berupa detik Unix")
	ErrBadSign      = errors.New("tanda tangan salah")
	ErrExpired      = errors.New("timestamp kedaluwarsa")
)

// Sign menghitung HMAC-SHA256(key, partner_id+api_path+timestamp+access_token+shop_id) dalam hex.
// access_token dan shop_id boleh kosong (API tingkat partner).
func Sign(key, partnerID, path, timestamp, accessToken, shopID string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(partnerID + path + timestamp + accessToken + shopID))
	return hex.EncodeToString(m.Sum(nil))
}

// Verify memeriksa query request terhadap key dan partnerID yang diharapkan.
func Verify(key, partnerID, path string, q url.Values, now time.Time) error {
	pid, ts, got := q.Get("partner_id"), q.Get("timestamp"), q.Get("sign")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if pid == "" || got == "" || err != nil {
		return ErrMissingParam
	}
	if d := now.Sub(time.Unix(sec, 0)); d > MaxSkew || d < -MaxSkew {
		return ErrExpired
	}
	// Kunci kosong tidak pernah sah: HMAC dengan kunci kosong bisa dihitung siapa saja.
	if key == "" || pid != partnerID {
		return ErrBadSign
	}
	want := Sign(key, pid, path, ts, q.Get("access_token"), q.Get("shop_id"))
	if !hmac.Equal([]byte(got), []byte(want)) {
		return ErrBadSign
	}
	return nil
}
