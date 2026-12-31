package httpapi_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/platform"
	"saksiretur/internal/testdb"
	"saksiretur/web"
)

type googleIdP struct {
	key     *rsa.PrivateKey
	kid     string
	idToken string
	token   *httptest.Server
	jwks    *httptest.Server
}

func newGoogleIdP(t *testing.T, nonce string) *googleIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	g := &googleIdP{key: key, kid: "uji"}
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": g.kid})
	now := time.Now().Unix()
	claims, _ := json.Marshal(map[string]any{
		"iss": "https://accounts.google.com", "aud": "client-uji", "sub": "sub-uji",
		"email": "pemilik@toko.test", "email_verified": true, "name": "Pemilik Toko",
		"nonce": nonce, "exp": now + 3600, "iat": now,
	})
	signing := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	g.idToken = signing + "." + base64.RawURLEncoding.EncodeToString(sig)
	g.token = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": g.idToken})
	}))
	g.jwks = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": g.kid, "kty": "RSA",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(g.token.Close)
	t.Cleanup(g.jwks.Close)
	return g
}

func newGoogleEnv(t *testing.T, g *googleIdP) *env {
	t.Helper()
	pool := testdb.New(t)
	m := mockServer(t, nil)
	google := &auth.Google{
		ClientID:      "client-uji",
		ClientSecret:  "rahasia-uji",
		RedirectURL:   "http://localhost:8080/auth/google/callback",
		AllowedEmails: platform.ParseAllowedEmails("pemilik@toko.test"),
		Endpoints:     auth.GoogleEndpoints{Auth: "https://accounts.google.com/o/oauth2/v2/auth", Token: g.token.URL, JWKS: g.jwks.URL},
	}
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		MarketplaceBaseURL: m.URL, WebAPIMode: "http", SessionSecret: "rahasia-sesi", Google: google,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &env{h: h, pool: pool, mock: m}
}

func TestGoogleEnabledWithoutAllowlist(t *testing.T) {
	pool := testdb.New(t)
	m := mockServer(t, nil)
	google := &auth.Google{
		ClientID: "client-uji", ClientSecret: "rahasia-uji",
		RedirectURL: "http://localhost:8080/auth/google/callback",
	}
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		MarketplaceBaseURL: m.URL, WebAPIMode: "http", SessionSecret: "rahasia-sesi", Google: google,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool, mock: m}
	rec := e.do("GET", "/api/capabilities", nil, false)
	if v := decode(t, rec)["google_login"]; v != true {
		t.Fatalf("google_login harus true tanpa allowlist, dapat %v", v)
	}
	start := httptest.NewRecorder()
	e.h.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/auth/google/start", nil))
	if start.Code != http.StatusFound || !strings.Contains(start.Header().Get("Location"), "accounts.google.com") {
		t.Fatalf("start tanpa allowlist: %d %q", start.Code, start.Header().Get("Location"))
	}
}

func TestGoogleLoginFlowEndToEnd(t *testing.T) {
	// Nonce belum diketahui sebelum /start; IdP membaca nonce dari state cookie yang dibuat /start.
	pool := testdb.New(t)
	m := mockServer(t, nil)
	var idp *googleIdP
	var holder *auth.Google
	holder = &auth.Google{
		ClientID: "client-uji", ClientSecret: "rahasia-uji",
		RedirectURL:   "http://localhost:8080/auth/google/callback",
		AllowedEmails: platform.ParseAllowedEmails("pemilik@toko.test"),
	}
	h, err := httpapi.New(httpapi.Deps{
		Static: web.FS, Pool: pool,
		ReturnsFor: func(shopID string) returns.Client {
			return returns.NewMockClient(m.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: shopID}, nil)
		},
		MarketplaceBaseURL: m.URL, WebAPIMode: "http", SessionSecret: "rahasia-sesi", Google: holder,
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool, mock: m}

	rec := e.do("GET", "/api/capabilities", nil, false)
	if v := decode(t, rec)["google_login"]; v != true {
		t.Fatalf("google_login harus true, dapat %v", v)
	}

	start := httptest.NewRecorder()
	e.h.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/auth/google/start", nil))
	if start.Code != http.StatusFound {
		t.Fatalf("start: %d", start.Code)
	}
	loc, err := url.Parse(start.Header().Get("Location"))
	if err != nil || loc.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("Location start: %q %v", start.Header().Get("Location"), err)
	}
	var stateCookie *http.Cookie
	for _, c := range start.Result().Cookies() {
		if c.Name == auth.OAuthCookieName {
			stateCookie = c
		}
	}
	if stateCookie == nil {
		t.Fatal("cookie state tidak ada")
	}
	raw, _ := base64.RawURLEncoding.DecodeString(stateCookie.Value)
	var st struct {
		Nonce string `json:"n"`
	}
	_ = json.Unmarshal(raw, &st)
	idp = newGoogleIdP(t, st.Nonce)
	holder.Endpoints = auth.GoogleEndpoints{Token: idp.token.URL, JWKS: idp.jwks.URL}

	cb := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=kode&state="+url.QueryEscape(loc.Query().Get("state")), nil)
	cb.AddCookie(stateCookie)
	done := httptest.NewRecorder()
	e.h.ServeHTTP(done, cb)
	if done.Code != http.StatusFound || done.Header().Get("Location") != "/#/hubungkan" {
		t.Fatalf("callback: %d %q", done.Code, done.Header().Get("Location"))
	}
	var sessionCookie *http.Cookie
	for _, c := range done.Result().Cookies() {
		if c.Name == auth.CookieName {
			sessionCookie = c
		}
	}
	if sessionCookie == nil || sessionCookie.Value == "" || !sessionCookie.HttpOnly {
		t.Fatalf("cookie sesi tidak aman: %+v", sessionCookie)
	}
	sess := e.do("GET", "/api/session", []*http.Cookie{sessionCookie}, false)
	if sess.Code != http.StatusOK {
		t.Fatalf("session setelah google login: %d %s", sess.Code, sess.Body)
	}
	body := decode(t, sess)
	shop := body["shop"].(map[string]any)
	user := body["user"].(map[string]any)
	if shop["demo"] != false || user["email"] != "pemilik@toko.test" {
		t.Fatalf("sesi google: %v", body)
	}
}

func TestGoogleCallbackErrorRedirects(t *testing.T) {
	idp := newGoogleIdP(t, "nonce-apapun")
	e := newGoogleEnv(t, idp)

	denied := e.do("GET", "/auth/google/callback?error=access_denied", nil, false)
	if denied.Code != http.StatusFound || denied.Header().Get("Location") != "/#/masuk?error=access_denied" {
		t.Fatalf("denied: %d %q", denied.Code, denied.Header().Get("Location"))
	}
	badState := e.do("GET", "/auth/google/callback?code=kode&state=asal", []*http.Cookie{{Name: auth.OAuthCookieName, Value: "x"}}, false)
	if badState.Code != http.StatusFound || badState.Header().Get("Location") != "/#/masuk?error=server_error" {
		t.Fatalf("state salah: %d %q", badState.Code, badState.Header().Get("Location"))
	}
	if ct := badState.Header().Get("Cache-Control"); !strings.Contains(ct, "no-store") {
		t.Fatalf("callback tidak no-store: %q", ct)
	}
}

var _ fs.FS = web.FS
