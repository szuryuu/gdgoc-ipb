package platform

import (
	"fmt"
	"net/url"
	"strings"
)

// ParseAllowedEmails mengurai daftar email yang dipisah koma menjadi map lowercase.
func ParseAllowedEmails(s string) map[string]bool {
	out := make(map[string]bool)
	for _, part := range strings.Split(s, ",") {
		email := strings.ToLower(strings.TrimSpace(part))
		if email != "" {
			out[email] = true
		}
	}
	return out
}

// RedirectURLFromBase membentuk URL callback dari APP_BASE_URL bila GOOGLE_REDIRECT_URL kosong.
func RedirectURLFromBase(base string) string {
	return strings.TrimRight(strings.TrimSpace(base), "/") + "/auth/google/callback"
}

// ValidateRedirectURL menolak redirect_uri plaintext di luar localhost.
func ValidateRedirectURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Fragment != "" || u.RawQuery != "" {
		return fmt.Errorf("GOOGLE_REDIRECT_URL tidak valid")
	}
	if u.Scheme == "https" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1") {
		return nil
	}
	return fmt.Errorf("GOOGLE_REDIRECT_URL wajib https (atau http di localhost)")
}
