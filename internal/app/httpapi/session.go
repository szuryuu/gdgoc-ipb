package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"saksiretur/internal/app/auth"
)

type sessionBody struct {
	User struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Initials string `json:"initials"`
	} `json:"user"`
	Shop struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Initials    string `json:"initials"`
		Marketplace string `json:"marketplace"`
		Connected   bool   `json:"connected"`
		Demo        bool   `json:"demo"`
	} `json:"shop"`
	Telegram struct {
		Connected bool `json:"connected"`
	} `json:"telegram"`
}

func newSessionBody(s auth.Session) sessionBody {
	var b sessionBody
	b.User.Name, b.User.Email, b.User.Initials = s.User.Name, s.User.Email, s.User.Initials
	b.Shop.ID, b.Shop.Name, b.Shop.Initials, b.Shop.Marketplace = s.Shop.ID, s.Shop.Name, s.Shop.Initials, s.Shop.Marketplace
	b.Shop.Connected, b.Shop.Demo = s.Shop.Connected, s.Shop.Demo
	b.Telegram.Connected = s.TelegramConnected
	return b
}

func (s *server) getSession(w http.ResponseWriter, r *http.Request) {
	sess, err := s.auth.Lookup(r.Context(), r)
	if errors.Is(err, auth.ErrNoSession) {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Belum masuk.", false)
		return
	}
	if err != nil {
		s.serverError(w, "cari sesi", err)
		return
	}
	writeJSON(w, http.StatusOK, newSessionBody(sess))
}

func (s *server) demoLogin(w http.ResponseWriter, r *http.Request) {
	sess, err := s.auth.LoginDemo(r.Context(), w, r, s.TrustedProxies, s.DemoMaxPerHour, s.DemoMaxShops)
	if err != nil {
		var rateLimited *auth.ErrRateLimited
		if errors.As(err, &rateLimited) {
			writeLimit(w, "rate_limited", fmt.Sprintf("Terlalu banyak toko contoh dibuka dari jaringan ini (maksimal %d per jam). Coba lagi %s.",
				rateLimited.Limit, retryIn(rateLimited.RetryAfter, s.nowUTC())), rateLimited.RetryAfter)
			return
		}
		var atCap *auth.ErrShopsAtCapacity
		if errors.As(err, &atCap) {
			writeLimit(w, "rate_limited", fmt.Sprintf("Semua %d slot toko contoh sedang dipakai. Coba lagi %s.",
				atCap.Limit, retryIn(atCap.RetryAfter, s.nowUTC())), atCap.RetryAfter)
			return
		}
		s.serverError(w, "masuk toko contoh", err)
		return
	}
	writeJSON(w, http.StatusOK, newSessionBody(sess))
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.Logout(r.Context(), w, r); err != nil {
		s.serverError(w, "keluar", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
