// Package auth menangani sesi cookie. Token acak hanya ada di cookie (HttpOnly, SameSite=Lax);
// database menyimpan HMAC-SHA256(SESSION_SECRET, token), jadi bocornya tabel sessions tidak membocorkan sesi.
// Masuk tersedia lewat Google OAuth (lihat google.go) dan "toko contoh".
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/store"
)

const (
	CookieName     = "rj_session"
	DemoShopPrefix = "shop_demo_"
	// SessionTTL: keputusan sementara, belum ada kebijakan baku.
	SessionTTL = 24 * time.Hour
)

var ErrNoSession = errors.New("belum masuk")

// ErrRateLimited dikembalikan oleh LoginDemo bila IP melampaui batas pembuatan toko demo per jam.
// RetryAfter: sisa waktu sampai jendela jam berikutnya.
type ErrRateLimited struct {
	Limit      int
	RetryAfter time.Duration
}

func (e *ErrRateLimited) Error() string { return "batas toko contoh per IP per jam tercapai" }

// ErrShopsAtCapacity dikembalikan bila DEMO_MAX_SHOPS tercapai dan tidak ada toko idle
// yang bisa dihapus (semua toko aktif dalam 2 jam terakhir atau masih punya sesi).
// RetryAfter: perkiraan sampai ada toko yang bisa dihapus.
type ErrShopsAtCapacity struct {
	Limit      int
	RetryAfter time.Duration
}

func (e *ErrShopsAtCapacity) Error() string { return "batas total toko contoh tercapai" }

type User struct{ Name, Email, Initials string }

type Shop struct {
	ID, Name, Initials, Marketplace string
	Connected, Demo                 bool
}

type Session struct {
	User              User
	Shop              Shop
	TelegramConnected bool
}

// Akun contoh. Rekaan; domain .test tidak pernah dipakai di internet.
var demoUser = User{Name: "Dewi Wulandari", Email: "dewi@rumahrapi.test", Initials: "DW"}

type Manager struct {
	Pool   *pgxpool.Pool
	Secret []byte
	Secure bool             // atribut Secure pada cookie
	Now    func() time.Time // default time.Now
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Manager) hash(token string) string {
	h := hmac.New(sha256.New, m.Secret)
	h.Write([]byte(token))
	return hex.EncodeToString(h.Sum(nil))
}

// ClientIP mengekstrak IP klien dari request.
//
// X-Forwarded-For hanya dipercaya kalau RemoteAddr termasuk dalam trustedProxies.
// Kalau dipercaya, IP diambil dari XFF dari kanan, melewati proxy tepercaya.
// Kalau tidak ada proxy tepercaya (nil atau kosong), selalu pakai RemoteAddr.
func ClientIP(r *http.Request, trustedProxies []*net.IPNet) string {
	remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteHost = r.RemoteAddr
	}
	// Tanpa proxy tepercaya, abaikan XFF.
	if len(trustedProxies) == 0 || !ipInNets(net.ParseIP(remoteHost), trustedProxies) {
		return remoteHost
	}
	// RemoteAddr adalah proxy tepercaya: cari IP klien dari XFF dari kanan.
	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return remoteHost
	}
	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := strings.TrimSpace(parts[i])
		parsed := net.ParseIP(ip)
		if parsed == nil {
			continue
		}
		if !ipInNets(parsed, trustedProxies) {
			return ip // IP pertama yang bukan proxy tepercaya
		}
	}
	// Semua IP di XFF adalah proxy tepercaya: kembalikan RemoteAddr.
	return remoteHost
}

// ipInNets mengembalikan true bila ip terdapat dalam salah satu jaringan.
func ipInNets(ip net.IP, nets []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// LoginDemo membuat toko demo baru per sesi, atau mengembalikan sesi yang sudah ada.
// trustedProxies dipakai untuk memvalidasi X-Forwarded-For sebelum mengambil IP klien.
// maxPerHour=0 menonaktifkan batas per IP. maxShops=0 menonaktifkan batas total toko demo.
// Kalau batas IP terlampaui, mengembalikan *ErrRateLimited.
func (m *Manager) LoginDemo(ctx context.Context, w http.ResponseWriter, r *http.Request, trustedProxies []*net.IPNet, maxPerHour, maxShops int) (Session, error) {
	ip := ClientIP(r, trustedProxies)
	// 1. Kalau sudah punya sesi yang valid, kembalikan tanpa membuat toko baru.
	if c, err := r.Cookie(CookieName); err == nil && c.Value != "" {
		if sess, err := m.Lookup(ctx, r); err == nil {
			return sess, nil
		}
	}

	q := store.New(m.Pool)
	now := m.now()

	// 2. Batas laju per IP.
	if maxPerHour > 0 && ip != "" {
		count, err := q.IncrDemoRateLimit(ctx, ip, now)
		if err != nil {
			return Session{}, fmt.Errorf("rate limit: %w", err)
		}
		if count > maxPerHour {
			return Session{}, &ErrRateLimited{
				Limit:      maxPerHour,
				RetryAfter: now.UTC().Truncate(time.Hour).Add(time.Hour).Sub(now),
			}
		}
		// Bersihkan window lama (best-effort, gagal tidak apa-apa).
		_ = q.DeleteOldRateLimits(ctx, now)
	}

	// 3. Batas total toko demo: hapus toko idle terlama bila di batas.
	if maxShops > 0 {
		count, err := q.CountDemoShops(ctx)
		if err != nil {
			return Session{}, fmt.Errorf("hitung toko: %w", err)
		}
		for count >= maxShops {
			deleted, err := q.DeleteOldestIdleDemoShop(ctx, now)
			if err != nil {
				return Session{}, fmt.Errorf("hapus toko idle: %w", err)
			}
			if deleted == "" {
				// Tidak ada toko idle yang bisa dihapus (semua aktif dalam 2 jam terakhir).
				freeAt, err := q.NextDemoShopFreeAt(ctx)
				if err != nil {
					return Session{}, fmt.Errorf("cari slot toko: %w", err)
				}
				retry := freeAt.Sub(now)
				if freeAt.IsZero() || retry < time.Minute {
					retry = time.Minute // slot baru terbuka saat pembersihan berikutnya
				}
				return Session{}, &ErrShopsAtCapacity{Limit: maxShops, RetryAfter: retry}
			}
			count--
		}
	}

	// 4. Buat toko demo baru dengan ID unik.
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return Session{}, err
	}
	shopID := DemoShopPrefix + hex.EncodeToString(b)

	_ = q.DeleteExpiredSessions(ctx, now)

	shop, err := q.UpsertShop(ctx, store.UpsertShopParams{
		ID: shopID, Name: "Rumah Rapi", Initials: "RR", Marketplace: "shopee",
		MarketplaceShopID: pgtype.Text{String: shopID, Valid: true},
		Connected:         true, Demo: true,
	})
	if err != nil {
		return Session{}, err
	}

	// 5. Buat sesi.
	tb := make([]byte, 32)
	if _, err := rand.Read(tb); err != nil {
		return Session{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(tb)
	exp := now.Add(SessionTTL)
	if err := q.CreateSession(ctx, store.CreateSessionParams{
		TokenHash: m.hash(token), ShopID: shopID,
		UserName: demoUser.Name, UserEmail: demoUser.Email, UserInitials: demoUser.Initials, ExpiresAt: exp,
	}); err != nil {
		return Session{}, err
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: token, Path: "/", Expires: exp, MaxAge: int(SessionTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: m.Secure,
	})
	return Session{
		User: demoUser,
		Shop: Shop{ID: shop.ID, Name: shop.Name, Initials: shop.Initials, Marketplace: shop.Marketplace, Connected: shop.Connected, Demo: shop.Demo},
	}, nil
}

// Lookup mengembalikan sesi dari cookie request, atau ErrNoSession.
func (m *Manager) Lookup(ctx context.Context, r *http.Request) (Session, error) {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return Session{}, ErrNoSession
	}
	row, err := store.New(m.Pool).GetSession(ctx, store.GetSessionParams{TokenHash: m.hash(c.Value), Now: m.now()})
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, err
	}
	return Session{
		User:              User{Name: row.UserName, Email: row.UserEmail, Initials: row.UserInitials},
		Shop:              Shop{ID: row.ShopID, Name: row.ShopName, Initials: row.ShopInitials, Marketplace: row.Marketplace, Connected: row.Connected, Demo: row.Demo},
		TelegramConnected: row.TelegramConnected,
	}, nil
}

// Logout menghapus sesi di database dan mengosongkan cookie. Tanpa sesi pun tidak error.
func (m *Manager) Logout(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(CookieName); err == nil && c.Value != "" {
		if err := store.New(m.Pool).DeleteSession(ctx, m.hash(c.Value)); err != nil {
			return err
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: m.Secure,
	})
	return nil
}
