// Package auth menangani sesi cookie. Token acak hanya ada di cookie (HttpOnly, SameSite=Lax);
// database menyimpan HMAC-SHA256(SESSION_SECRET, token), jadi bocornya tabel sessions tidak membocorkan sesi.
// Masuk lewat Google OAuth belum ada; baru "toko contoh".
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"returjaga/internal/app/store"
)

const (
	CookieName = "rj_session"
	// SessionTTL: keputusan sementara, belum ada kebijakan dari PRD.
	SessionTTL = 24 * time.Hour

	DemoShopID = "shop_demo_1"
)

var ErrNoSession = errors.New("belum masuk")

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

// LoginDemo membuat (atau menyegarkan) toko contoh bersama dan membuka sesi untuk Dewi.
// shortcut: semua sesi demo berbagi satu toko dan satu set kasus; pisahkan per sesi bila juri perlu data sendiri-sendiri.
func (m *Manager) LoginDemo(ctx context.Context, w http.ResponseWriter, marketplaceShopID string) (Session, error) {
	q := store.New(m.Pool)
	shop, err := q.UpsertShop(ctx, store.UpsertShopParams{
		ID: DemoShopID, Name: "Rumah Rapi", Initials: "RR", Marketplace: "shopee",
		MarketplaceShopID: pgtype.Text{String: marketplaceShopID, Valid: marketplaceShopID != ""},
		Connected:         true, Demo: true,
	})
	if err != nil {
		return Session{}, err
	}
	_ = q.DeleteExpiredSessions(ctx, m.now())

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return Session{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	exp := m.now().Add(SessionTTL)
	if err := q.CreateSession(ctx, store.CreateSessionParams{
		TokenHash: m.hash(token), ShopID: DemoShopID,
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

type ctxKey struct{}

func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

func FromContext(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(ctxKey{}).(Session)
	return s, ok
}
