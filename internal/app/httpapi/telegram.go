package httpapi

import (
	"errors"
	"net/http"

	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/notify"
)

func (s *server) telegramLink(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if s.Telegram == nil {
		writeError(w, http.StatusServiceUnavailable, "telegram_unavailable", "Notifikasi Telegram belum dikonfigurasi.", true)
		return
	}
	link, err := s.Telegram.CreateLink(r.Context(), sess.Shop.ID)
	if errors.Is(err, notify.ErrBotUnavailable) {
		writeError(w, http.StatusServiceUnavailable, "telegram_unavailable", "Telegram belum bisa dihubungi. Coba lagi sebentar lagi.", true)
		return
	}
	if err != nil {
		s.serverError(w, "buat tautan Telegram", err)
		return
	}
	writeJSON(w, http.StatusOK, link)
}

func (s *server) telegramStatus(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if s.Telegram == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"connected": false})
		return
	}
	connected, err := s.Telegram.Connected(r.Context(), sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca status Telegram", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"connected": connected})
}
