package httpapi

import (
	"net/http"

	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/store"
)

// connectShop adalah tiruan koneksi toko: toko langsung dianggap terhubung tanpa membuka halaman
// Shopee. authorize_url berawalan '#' berarti tujuan di dalam aplikasi, sama seperti mode fixture.
func (s *server) connectShop(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if err := store.New(s.Pool).ConnectShop(r.Context(), sess.Shop.ID); err != nil {
		s.serverError(w, "hubungkan toko", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"authorize_url": "#/hubungkan?status=ok"})
}

func (s *server) disconnectShop(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if err := store.New(s.Pool).DisconnectShop(r.Context(), sess.Shop.ID); err != nil {
		s.serverError(w, "putus koneksi toko", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
