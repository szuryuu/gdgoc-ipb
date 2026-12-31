package httpapi

import (
	"errors"
	"net/http"

	"saksiretur/internal/app/auth"
)

// googleStart memulai alur OAuth Google: cookie state + PKCE lalu alihkan ke Google.
func (s *server) googleStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	url, err := s.Google.Begin(w, s.SecureCookies)
	if err != nil {
		s.serverError(w, "mulai masuk google", err)
		return
	}
	http.Redirect(w, r, url, http.StatusFound)
}

// googleCallback menyelesaikan alur OAuth dan mengalihkan ke tujuan sesuai kontrak docs/API.md.
// Pesan galat sengaja dibatasi ke kode umum agar detail tidak bocor ke URL/riwayat browser.
func (s *server) googleCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sess, err := s.auth.LoginGoogle(r.Context(), w, r, s.Google, s.SecureCookies)
	if err != nil {
		code := "server_error"
		switch {
		case errors.Is(err, auth.ErrOAuthDenied):
			code = "access_denied"
		case errors.Is(err, auth.ErrAccountNotAllowed):
			code = "account_not_allowed"
		case errors.Is(err, auth.ErrOAuthState), errors.Is(err, auth.ErrOAuthServer), errors.Is(err, auth.ErrOAuthTokenInvalid):
			code = "server_error" // state kedaluwarsa / dipakai ulang = coba lagi, bukan akun dilarang
		default:
			s.serverError(w, "masuk google", err)
			return
		}
		http.Redirect(w, r, "/#/masuk?error="+code, http.StatusFound)
		return
	}
	target := "/#/antrean"
	if !sess.Shop.Connected {
		target = "/#/hubungkan"
	}
	http.Redirect(w, r, target, http.StatusFound)
}
