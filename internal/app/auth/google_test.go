package auth_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"saksiretur/internal/app/auth"
	"saksiretur/internal/platform"
	"saksiretur/internal/testdb"
)

const testClientID = "client-uji.apps.googleusercontent.com"

type fakeGoogle struct {
	key     *rsa.PrivateKey
	kid     string
	idToken string
	token   *httptest.Server
	jwks    *httptest.Server
}

func newFakeGoogle(t *testing.T, claims map[string]any) *fakeGoogle {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeGoogle{key: key, kid: "kunci-uji"}
	f.token = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("client_secret") != "rahasia-klien" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": f.idToken})
	}))
	f.jwks = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": f.kid, "kty": "RSA",
			"n": base64.RawURLEncoding.EncodeToString(f.key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(f.key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(f.token.Close)
	t.Cleanup(f.jwks.Close)
	f.setClaims(t, claims)
	return f
}

func (f *fakeGoogle) setClaims(t *testing.T, claims map[string]any) {
	t.Helper()
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": f.kid})
	body, _ := json.Marshal(claims)
	signing := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	digest := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	f.idToken = signing + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func (f *fakeGoogle) oauth(cfg *auth.Google, allowedEmails string) *auth.Google {
	cfg.ClientID = testClientID
	cfg.ClientSecret = "rahasia-klien"
	cfg.RedirectURL = "http://localhost:8080/auth/google/callback"
	cfg.AllowedEmails = platform.ParseAllowedEmails(allowedEmails)
	cfg.Endpoints = auth.GoogleEndpoints{Auth: "https://accounts.google.com/o/oauth2/v2/auth", Token: f.token.URL, JWKS: f.jwks.URL}
	return cfg
}

func validClaims(nonce string) map[string]any {
	now := time.Now().Unix()
	return map[string]any{
		"iss": "https://accounts.google.com", "aud": testClientID,
		"sub": "google-sub-123", "email": "seller@toko.test", "email_verified": true,
		"name": "Seller Toko", "nonce": nonce, "exp": now + 3600, "iat": now,
	}
}

func cookieValue(t *testing.T, rec *httptest.ResponseRecorder, name string) string {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c.Value
		}
	}
	t.Fatalf("cookie %q tidak ada", name)
	return ""
}

type decodedState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
}

func decodeState(t *testing.T, c *http.Cookie) decodedState {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		t.Fatal(err)
	}
	var st decodedState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func beginState(t *testing.T, g *auth.Google) (string, url.Values, *http.Cookie) {
	t.Helper()
	rec := httptest.NewRecorder()
	loc, err := g.Begin(rec, false)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	var stateCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.OAuthCookieName {
			stateCookie = c
		}
	}
	if stateCookie == nil {
		t.Fatal("cookie state tidak dibuat")
	}
	if !stateCookie.HttpOnly || stateCookie.SameSite != http.SameSiteLaxMode || stateCookie.MaxAge != 600 {
		t.Fatalf("atribut cookie state tidak aman: %+v", stateCookie)
	}
	return q.Get("state"), q, stateCookie
}

func callbackReq(stateCookie *http.Cookie, state string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=kode-satu&state="+url.QueryEscape(state), nil)
	r.AddCookie(stateCookie)
	return r
}

func TestBeginUsesPKCEAndNonce(t *testing.T) {
	f := newFakeGoogle(t, validClaims("x"))
	g := f.oauth(&auth.Google{}, "seller@toko.test")
	state, q, c := beginState(t, g)
	if state == "" || q.Get("nonce") == "" || q.Get("code_challenge_method") != "S256" || q.Get("response_type") != "code" {
		t.Fatalf("parameter otorisasi tidak lengkap: %v", q)
	}
	st := decodeState(t, c)
	sum := sha256.Sum256([]byte(st.Verifier))
	if q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) || st.State != state || st.Nonce != q.Get("nonce") {
		t.Fatal("PKCE/state/nonce tidak konsisten")
	}
}

func TestExchangeSuccessAndSingleUseState(t *testing.T) {
	f := newFakeGoogle(t, nil)
	g := f.oauth(&auth.Google{}, "seller@toko.test")
	state, _, c := beginState(t, g)
	st := decodeState(t, c)
	f.setClaims(t, validClaims(st.Nonce))

	rec := httptest.NewRecorder()
	id, err := g.Exchange(t.Context(), rec, callbackReq(c, state), false)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if id.Sub != "google-sub-123" || id.Email != "seller@toko.test" {
		t.Fatalf("identitas: %+v", id)
	}
	var cleared *http.Cookie
	for _, cc := range rec.Result().Cookies() {
		if cc.Name == auth.OAuthCookieName && cc.MaxAge < 0 {
			cleared = cc
		}
	}
	if cleared == nil {
		t.Fatal("cookie state tidak dihapus setelah dipakai")
	}
	// Replay dengan cookie yang sudah dikosongkan browser harus gagal.
	if _, err := g.Exchange(t.Context(), httptest.NewRecorder(), callbackReq(cleared, state), false); !errors.Is(err, auth.ErrOAuthState) {
		t.Fatalf("replay state harus ditolak, dapat %v", err)
	}
}

func TestExchangeRejectsBadStateAndDenied(t *testing.T) {
	f := newFakeGoogle(t, validClaims("x"))
	g := f.oauth(&auth.Google{}, "seller@toko.test")
	_, _, c := beginState(t, g)
	if _, err := g.Exchange(t.Context(), httptest.NewRecorder(), callbackReq(c, "state-lain"), false); !errors.Is(err, auth.ErrOAuthState) {
		t.Fatalf("state salah: %v", err)
	}
	denied := httptest.NewRequest(http.MethodGet, "/auth/google/callback?error=access_denied", nil)
	denied.AddCookie(c)
	if _, err := g.Exchange(t.Context(), httptest.NewRecorder(), denied, false); !errors.Is(err, auth.ErrOAuthDenied) {
		t.Fatalf("access_denied: %v", err)
	}
}

func TestExchangeVerifiesIDTokenAndAllowlist(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(map[string]any)
		emails  string
		domain  string
		wantErr error
	}{
		{"email tidak diizinkan", nil, "lain@toko.test", "", auth.ErrAccountNotAllowed},
		{"domain tidak cocok", nil, "", "perusahaan.id", auth.ErrAccountNotAllowed},
		{"email belum terverifikasi", func(c map[string]any) { c["email_verified"] = false }, "seller@toko.test", "", auth.ErrOAuthTokenInvalid},
		{"audience salah", func(c map[string]any) { c["aud"] = "lain" }, "seller@toko.test", "", auth.ErrOAuthTokenInvalid},
		{"issuer salah", func(c map[string]any) { c["iss"] = "https://evil.test" }, "seller@toko.test", "", auth.ErrOAuthTokenInvalid},
		{"kedaluwarsa", func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }, "seller@toko.test", "", auth.ErrOAuthTokenInvalid},
		{"nonce salah", func(c map[string]any) { c["nonce"] = "lain" }, "seller@toko.test", "", auth.ErrOAuthTokenInvalid},
		{"hd tidak cocok", func(c map[string]any) { c["hd"] = "lain.id" }, "seller@toko.test", "toko.test", auth.ErrOAuthTokenInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeGoogle(t, nil)
			g := f.oauth(&auth.Google{AllowedDomain: tc.domain}, tc.emails)
			state, _, c := beginState(t, g)
			st := decodeState(t, c)
			claims := validClaims(st.Nonce)
			if tc.mutate != nil {
				tc.mutate(claims)
			}
			f.setClaims(t, claims)
			_, err := g.Exchange(t.Context(), httptest.NewRecorder(), callbackReq(c, state), false)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("mau %v, dapat %v", tc.wantErr, err)
			}
		})
	}
}

func TestGoogleEnabledWithoutAllowlistAndDisabledWithoutCredentials(t *testing.T) {
	f := newFakeGoogle(t, validClaims("x"))
	g := f.oauth(&auth.Google{}, "")
	if !g.Enabled() {
		t.Fatal("Google login tanpa allowlist harus aktif selama kredensial lengkap")
	}
	if _, err := g.Begin(httptest.NewRecorder(), false); err != nil {
		t.Fatalf("Begin gagal: %v", err)
	}
	empty := &auth.Google{RedirectURL: "http://localhost:8080/auth/google/callback"}
	if empty.Enabled() {
		t.Fatal("Google login tanpa kredensial harus mati")
	}
}

func TestRedirectURLValidation(t *testing.T) {
	for _, raw := range []string{"http://localhost:8080/auth/google/callback", "https://app.example.com/auth/google/callback"} {
		if err := platform.ValidateRedirectURL(raw); err != nil {
			t.Errorf("%s harus valid: %v", raw, err)
		}
	}
	for _, raw := range []string{"", "http://app.example.com/auth/google/callback", "https://app.example.com/cb#frag", "://rusak"} {
		if err := platform.ValidateRedirectURL(raw); err == nil {
			t.Errorf("%s harus ditolak", raw)
		}
	}
}

func TestLoginGooglePersistsShopAndSession(t *testing.T) {
	pool := testdb.New(t)
	f := newFakeGoogle(t, nil)
	g := f.oauth(&auth.Google{}, "seller@toko.test")
	m := &auth.Manager{Pool: pool, Secret: []byte("rahasia-sesi")}
	state, _, c := beginState(t, g)
	st := decodeState(t, c)
	f.setClaims(t, validClaims(st.Nonce))

	rec := httptest.NewRecorder()
	sess, err := m.LoginGoogle(context.Background(), rec, callbackReq(c, state), g, false)
	if err != nil {
		t.Fatalf("LoginGoogle: %v", err)
	}
	if sess.Shop.Demo || sess.Shop.Connected || sess.User.Email != "seller@toko.test" {
		t.Fatalf("sesi: %+v", sess)
	}
	sessionCookie := cookieValue(t, rec, auth.CookieName)
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: sessionCookie})
	lookup, err := m.Lookup(t.Context(), req)
	if err != nil || lookup.Shop.ID != sess.Shop.ID {
		t.Fatalf("Lookup: %+v %v", lookup, err)
	}

	// Login ulang untuk akun Google yang sama memakai toko yang sama, bukan toko baru.
	state2, _, c2 := beginState(t, g)
	st2 := decodeState(t, c2)
	f.setClaims(t, validClaims(st2.Nonce))
	sess2, err := m.LoginGoogle(t.Context(), httptest.NewRecorder(), callbackReq(c2, state2), g, false)
	if err != nil || sess2.Shop.ID != sess.Shop.ID {
		t.Fatalf("login ulang bukan idempoten: %+v %v", sess2, err)
	}
	var shops int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM shops WHERE google_sub = $1", "google-sub-123").Scan(&shops); err != nil || shops != 1 {
		t.Fatalf("jumlah toko google = %d, mau 1 (%v)", shops, err)
	}
	if !strings.HasPrefix(sess.Shop.ID, "shop_g_") {
		t.Fatalf("ID toko google tidak sesuai: %s", sess.Shop.ID)
	}
}
