package auth

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"returjaga/internal/app/store"
)

// Google mengimplementasikan OAuth 2.0 Authorization Code + PKCE (S256) untuk Google Identity.
// State, nonce, dan code_verifier disimpan di cookie HttpOnly berumur pendek (double-submit CSRF);
// cookie dihapus segera setelah callback dibaca sehingga state tidak bisa dipakai ulang.
// ID token diverifikasi secara lokal terhadap JWKS Google (RS256), termasuk iss, aud, exp, nonce,
// email_verified, dan daftar izin akun. Tidak ada token atau rahasia klien yang disimpan di database.
type Google struct {
	ClientID      string
	ClientSecret  string
	RedirectURL   string
	AllowedEmails map[string]bool // email lowercase
	AllowedDomain string          // domain lowercase, tanpa '@'
	Endpoints     GoogleEndpoints // kosong = endpoint Google produksi
	HTTP          *http.Client    // default: tanpa redirect, timeout 10 detik
	Now           func() time.Time

	mu      sync.Mutex
	jwks    map[string]*rsa.PublicKey
	jwksExp time.Time
}

type GoogleEndpoints struct {
	Auth  string
	Token string
	JWKS  string
}

func (g *Google) endpoints() GoogleEndpoints {
	e := g.Endpoints
	if e.Auth == "" {
		e.Auth = "https://accounts.google.com/o/oauth2/v2/auth"
	}
	if e.Token == "" {
		e.Token = "https://oauth2.googleapis.com/token"
	}
	if e.JWKS == "" {
		e.JWKS = "https://www.googleapis.com/oauth2/v3/certs"
	}
	return e
}

func (g *Google) client() *http.Client {
	if g.HTTP != nil {
		return g.HTTP
	}
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (g *Google) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// Enabled bernilai true hanya bila kredensial lengkap dan ada pembatasan akun (allowlist email atau domain).
// Tanpa allowlist, Google login sengaja mati: tidak boleh ada akun Google sembarangan yang masuk.
func (g *Google) Enabled() bool {
	return g != nil && g.ClientID != "" && g.ClientSecret != "" && g.RedirectURL != "" &&
		(len(g.AllowedEmails) > 0 || g.AllowedDomain != "")
}

const (
	OAuthCookieName = "rj_oauth"
	OAuthTTL        = 10 * time.Minute
)

var (
	ErrOAuthState        = errors.New("state OAuth tidak cocok atau kedaluwarsa")
	ErrOAuthDenied       = errors.New("akses Google dibatalkan")
	ErrAccountNotAllowed = errors.New("akun Google tidak diizinkan")
	ErrOAuthServer       = errors.New("layanan Google tidak bisa dihubungi")
	ErrOAuthTokenInvalid = errors.New("ID token Google tidak valid")
)

type oauthCookie struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
}

type GoogleIdentity struct {
	Sub, Email, Name string
}

func randomURLSafe(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func challengeS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Begin menyiapkan state + PKCE + nonce dan mengembalikan URL otorisasi Google.
func (g *Google) Begin(w http.ResponseWriter, secure bool) (string, error) {
	if !g.Enabled() {
		return "", ErrOAuthServer
	}
	state, err := randomURLSafe(32)
	if err != nil {
		return "", err
	}
	nonce, err := randomURLSafe(32)
	if err != nil {
		return "", err
	}
	verifier, err := randomURLSafe(32)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(oauthCookie{State: state, Nonce: nonce, Verifier: verifier})
	if err != nil {
		return "", err
	}
	http.SetCookie(w, &http.Cookie{
		Name: OAuthCookieName, Value: base64.RawURLEncoding.EncodeToString(raw),
		Path: "/", MaxAge: int(OAuthTTL.Seconds()), Expires: g.now().Add(OAuthTTL),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure,
	})

	q := url.Values{
		"client_id":             {g.ClientID},
		"redirect_uri":          {g.RedirectURL},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {challengeS256(verifier)},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"},
	}
	return g.endpoints().Auth + "?" + q.Encode(), nil
}

// Exchange memvalidasi state cookie (sekali pakai), menukar code memakai PKCE, dan memverifikasi ID token.
func (g *Google) Exchange(ctx context.Context, w http.ResponseWriter, r *http.Request, secure bool) (GoogleIdentity, error) {
	clearOAuthCookie := func() {
		http.SetCookie(w, &http.Cookie{
			Name: OAuthCookieName, Value: "", Path: "/", MaxAge: -1,
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure,
		})
	}
	// Selalu hapus cookie state, termasuk saat gagal, agar tidak bisa dipakai ulang.
	defer clearOAuthCookie()

	if err := r.URL.Query().Get("error"); err != "" {
		if err == "access_denied" {
			return GoogleIdentity{}, ErrOAuthDenied
		}
		return GoogleIdentity{}, ErrOAuthServer
	}
	c, err := r.Cookie(OAuthCookieName)
	if err != nil || c.Value == "" {
		return GoogleIdentity{}, ErrOAuthState
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return GoogleIdentity{}, ErrOAuthState
	}
	var st oauthCookie
	if err := json.Unmarshal(raw, &st); err != nil || st.State == "" || st.Nonce == "" || st.Verifier == "" {
		return GoogleIdentity{}, ErrOAuthState
	}
	want := r.URL.Query().Get("state")
	if want == "" || subtle.ConstantTimeCompare([]byte(want), []byte(st.State)) != 1 {
		return GoogleIdentity{}, ErrOAuthState
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		return GoogleIdentity{}, ErrOAuthServer
	}

	form := url.Values{
		"code":          {code},
		"client_id":     {g.ClientID},
		"client_secret": {g.ClientSecret},
		"redirect_uri":  {g.RedirectURL},
		"grant_type":    {"authorization_code"},
		"code_verifier": {st.Verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoints().Token, strings.NewReader(form.Encode()))
	if err != nil {
		return GoogleIdentity{}, ErrOAuthServer
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := g.client().Do(req)
	if err != nil {
		return GoogleIdentity{}, ErrOAuthServer
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil || res.StatusCode != http.StatusOK {
		return GoogleIdentity{}, ErrOAuthServer
	}
	var tok struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.IDToken == "" {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	id, err := g.verifyIDToken(ctx, tok.IDToken, st.Nonce)
	if err != nil {
		return GoogleIdentity{}, err
	}
	if !g.allowed(id) {
		return GoogleIdentity{}, ErrAccountNotAllowed
	}
	return id, nil
}

func (g *Google) allowed(id GoogleIdentity) bool {
	email := strings.ToLower(id.Email)
	if len(g.AllowedEmails) > 0 && !g.AllowedEmails[email] {
		return false
	}
	if g.AllowedDomain != "" {
		at := strings.LastIndex(email, "@")
		if at < 0 || email[at+1:] != g.AllowedDomain {
			return false
		}
	}
	return true
}

type idTokenClaims struct {
	Iss           string      `json:"iss"`
	Aud           string      `json:"aud"`
	Sub           string      `json:"sub"`
	Email         string      `json:"email"`
	EmailVerified bool        `json:"email_verified"`
	HD            string      `json:"hd"`
	Name          string      `json:"name"`
	Nonce         string      `json:"nonce"`
	Exp           json.Number `json:"exp"`
	Iat           json.Number `json:"iat"`
	Nbf           json.Number `json:"nbf,omitempty"`
}

func (g *Google) verifyIDToken(ctx context.Context, raw, nonce string) (GoogleIdentity, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	headBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headBytes, &head); err != nil || head.Alg != "RS256" || head.Kid == "" {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	pub, err := g.publicKey(ctx, head.Kid, false)
	if errors.Is(err, ErrOAuthTokenInvalid) {
		// Rotasi kunci sebelum cache kedaluwarsa: coba muat ulang JWKS sekali.
		pub, err = g.publicKey(ctx, head.Kid, true)
	}
	if err != nil {
		return GoogleIdentity{}, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	claimBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	dec := json.NewDecoder(strings.NewReader(string(claimBytes)))
	dec.UseNumber()
	var c idTokenClaims
	if err := dec.Decode(&c); err != nil {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	now := g.now().Unix()
	if c.Iss != "accounts.google.com" && c.Iss != "https://accounts.google.com" {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	if c.Aud != g.ClientID || c.Sub == "" || !c.EmailVerified || c.Email == "" {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	if c.Nonce == "" || subtle.ConstantTimeCompare([]byte(c.Nonce), []byte(nonce)) != 1 {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	exp, err := c.Exp.Int64()
	if err != nil || exp <= now-30 {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	iat, err := c.Iat.Int64()
	if err != nil || iat > now+30 {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	if c.Nbf != "" {
		nbf, err := c.Nbf.Int64()
		if err != nil || nbf > now+30 {
			return GoogleIdentity{}, ErrOAuthTokenInvalid
		}
	}
	if c.HD != "" && g.AllowedDomain != "" && c.HD != g.AllowedDomain {
		return GoogleIdentity{}, ErrOAuthTokenInvalid
	}
	return GoogleIdentity{Sub: c.Sub, Email: c.Email, Name: c.Name}, nil
}

func (g *Google) publicKey(ctx context.Context, kid string, refresh bool) (*rsa.PublicKey, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !refresh && g.jwks != nil && g.now().Before(g.jwksExp) {
		if key, ok := g.jwks[kid]; ok {
			return key, nil
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.endpoints().JWKS, nil)
	if err != nil {
		return nil, ErrOAuthServer
	}
	res, err := g.client().Do(req)
	if err != nil {
		return nil, ErrOAuthServer
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil || res.StatusCode != http.StatusOK {
		return nil, ErrOAuthServer
	}
	var jwks struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &jwks); err != nil {
		return nil, ErrOAuthServer
	}
	keys := make(map[string]*rsa.PublicKey)
	for _, k := range jwks.Keys {
		if k.Kty != "RSA" || k.Kid == "" {
			continue
		}
		nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil || len(eBytes) == 0 || len(eBytes) > 4 {
			continue
		}
		e := 0
		for _, b := range eBytes {
			e = e<<8 | int(b)
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: e}
	}
	ttl := time.Hour
	if cc := res.Header.Get("Cache-Control"); cc != "" {
		for _, part := range strings.Split(cc, ",") {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(part, "max-age=") {
				if secs, err := strconv.Atoi(strings.TrimPrefix(part, "max-age=")); err == nil && secs > 0 {
					ttl = time.Duration(secs) * time.Second
				}
			}
		}
	}
	g.jwks = keys
	g.jwksExp = g.now().Add(ttl)
	if key, ok := keys[kid]; ok {
		return key, nil
	}
	return nil, ErrOAuthTokenInvalid
}

// GoogleShopID menghasilkan ID toko stabil dari sub Google tanpa membocorkan sub mentah.
func (m *Manager) GoogleShopID(secret []byte, sub string) string {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(sub))
	return "shop_g_" + hex.EncodeToString(h.Sum(nil))[:16]
}

// LoginGoogle mengikat identitas Google ke satu toko (bukan demo) dan membuat sesi baru.
func (m *Manager) LoginGoogle(ctx context.Context, w http.ResponseWriter, r *http.Request, g *Google, secure bool) (Session, error) {
	id, err := g.Exchange(ctx, w, r, secure)
	if err != nil {
		return Session{}, err
	}
	q := store.New(m.Pool)
	shopID := m.GoogleShopID(m.Secret, id.Sub)
	initials := accountInitials(id.Name, id.Email)
	name := strings.TrimSpace(id.Name)
	if name == "" {
		name = strings.Split(id.Email, "@")[0]
	}
	if _, err := q.EnsureGoogleShop(ctx, store.EnsureGoogleShopParams{
		ID: shopID, Name: name, Initials: initials, Marketplace: "shopee",
		GoogleSub: pgtype.Text{String: id.Sub, Valid: true},
	}); err != nil {
		return Session{}, fmt.Errorf("toko google: %w", err)
	}
	shop, err := q.GetShopByGoogleSub(ctx, pgtype.Text{String: id.Sub, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, fmt.Errorf("toko google tidak ditemukan setelah dibuat")
	}
	if err != nil {
		return Session{}, fmt.Errorf("cari toko google: %w", err)
	}
	tb := make([]byte, 32)
	if _, err := rand.Read(tb); err != nil {
		return Session{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(tb)
	now := m.now()
	exp := now.Add(SessionTTL)
	_ = q.DeleteExpiredSessions(ctx, now)
	if err := q.CreateSession(ctx, store.CreateSessionParams{
		TokenHash: m.hash(token), ShopID: shop.ID,
		UserName: name, UserEmail: id.Email, UserInitials: initials, ExpiresAt: exp,
	}); err != nil {
		return Session{}, err
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: token, Path: "/", Expires: exp, MaxAge: int(SessionTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure,
	})
	return Session{
		User: User{Name: name, Email: id.Email, Initials: initials},
		Shop: Shop{
			ID: shop.ID, Name: shop.Name, Initials: shop.Initials,
			Marketplace: shop.Marketplace, Connected: shop.Connected, Demo: shop.Demo,
		},
	}, nil
}

func accountInitials(name, email string) string {
	words := strings.Fields(strings.TrimSpace(name))
	if len(words) >= 2 {
		return strings.ToUpper(string([]rune(words[0])[0]) + string([]rune(words[len(words)-1])[0]))
	}
	if len(words) == 1 {
		r := []rune(words[0])
		if len(r) >= 2 {
			return strings.ToUpper(string(r[0]) + string(r[1]))
		}
		return strings.ToUpper(string(r[0]))
	}
	local := strings.Split(email, "@")[0]
	r := []rune(local)
	if len(r) >= 2 {
		return strings.ToUpper(string(r[0]) + string(r[1]))
	}
	return "P"
}
