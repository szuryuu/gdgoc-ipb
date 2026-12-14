// Package api berisi endpoint Returns dan Order v2 pada marketplace tiruan.
//
// Bentuk respons (pembungkus error/message/request_id/response, nama field) meniru Shopee dari ingatan dan BELUM
// dicocokkan dengan dokumentasi resmi; daftar bagian yang masih tebakan ada di docs/MOCK_API.md.
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"returjaga/internal/mock/sign"
	"returjaga/internal/mock/state"
)

type Config struct {
	PartnerID  string
	PartnerKey string
	Now        func() time.Time // default time.Now
	Store      *state.Store     // nil = marketplace kosong
	Media      fs.FS            // berisi <nama>.svg, disajikan di /media/; nil = tidak disajikan
}

type envelope struct {
	Error     string `json:"error"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Response  any    `json:"response,omitempty"`
}

func requestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, response any) {
	writeJSON(w, http.StatusOK, envelope{RequestID: requestID(), Response: response})
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, envelope{Error: code, Message: msg, RequestID: requestID()})
}

// signed menolak request yang tanda tangannya tidak sah.
// Kode error (error_param, error_sign) meniru Shopee dari ingatan; belum dicocokkan dengan dokumentasi resmi.
func signed(c Config, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := sign.Verify(c.PartnerKey, c.PartnerID, r.URL.Path, r.URL.Query(), c.Now())
		switch {
		case err == nil:
			next(w, r)
		case errors.Is(err, sign.ErrMissingParam):
			fail(w, http.StatusBadRequest, "error_param", err.Error())
		default:
			fail(w, http.StatusForbidden, "error_sign", err.Error())
		}
	})
}

func baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func New(c Config) http.Handler {
	if c.Now == nil {
		c.Now = time.Now
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.Handle("GET /api/v2/returns/get_return_list", signed(c, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, size := 0, 20
		var err error
		if v := q.Get("page_no"); v != "" {
			if page, err = strconv.Atoi(v); err != nil || page < 0 {
				fail(w, http.StatusBadRequest, "error_param", "page_no harus bilangan bulat >= 0")
				return
			}
		}
		if v := q.Get("page_size"); v != "" {
			if size, err = strconv.Atoi(v); err != nil || size < 1 || size > 100 {
				fail(w, http.StatusBadRequest, "error_param", "page_size harus 1 sampai 100")
				return
			}
		}
		list, more := c.Store.Returns(page, size)
		base := baseURL(r)
		for i := range list {
			imgs := make([]string, len(list[i].Image))
			for j, p := range list[i].Image {
				imgs[j] = base + p
			}
			list[i].Image = imgs
		}
		ok(w, map[string]any{"more": more, "return": list})
	}))

	mux.Handle("GET /api/v2/order/get_order_detail", signed(c, func(w http.ResponseWriter, r *http.Request) {
		raw := r.URL.Query().Get("order_sn_list")
		if raw == "" {
			fail(w, http.StatusBadRequest, "error_param", "order_sn_list wajib ada")
			return
		}
		sns := strings.Split(raw, ",")
		if len(sns) > 50 {
			fail(w, http.StatusBadRequest, "error_param", "order_sn_list maksimal 50")
			return
		}
		orders := []state.Order{}
		for _, sn := range sns {
			if o, found := c.Store.Order(strings.TrimSpace(sn)); found {
				orders = append(orders, o)
			}
		}
		ok(w, map[string]any{"order_list": orders})
	}))

	// Detail retur: sama dengan entri daftar, ditambah daftar bukti foto/video pembeli.
	mux.Handle("GET /api/v2/returns/get_return_detail", signed(c, func(w http.ResponseWriter, r *http.Request) {
		sn := r.URL.Query().Get("return_sn")
		if sn == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn wajib ada")
			return
		}
		d, found := c.Store.Detail(sn)
		if !found {
			fail(w, http.StatusBadRequest, "error_param", "return_sn tidak dikenal")
			return
		}
		base := baseURL(r)
		for i := range d.Image {
			d.Image[i] = base + d.Image[i]
		}
		ok(w, d)
	}))

	// Isi satu berkas bukti (bukan JSON). Nama harus tercatat di daftar bukti retur itu.
	mux.Handle("GET /api/v2/returns/get_evidence_file", signed(c, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		sn, name := q.Get("return_sn"), q.Get("name")
		if sn == "" || name == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn dan name wajib ada")
			return
		}
		if !c.Store.HasEvidence(sn, name) {
			fail(w, http.StatusNotFound, "error_not_found", "berkas bukti tidak ada")
			return
		}
		f, err := c.Media.Open(name)
		if err != nil {
			fail(w, http.StatusNotFound, "error_not_found", "berkas bukti tidak ada")
			return
		}
		defer f.Close()
		if info, err := f.Stat(); err == nil {
			w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		}
		if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, f)
	}))

	// Konfirmasi retur (terima): dana dikembalikan ke pembeli.
	mux.Handle("POST /api/v2/returns/confirm", signed(c, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ReturnSN       string `json:"return_sn"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ReturnSN == "" || body.IdempotencyKey == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn dan idempotency_key wajib ada")
			return
		}
		_, found := c.Store.Detail(body.ReturnSN)
		if !found {
			fail(w, http.StatusBadRequest, "error_param", "return_sn tidak dikenal")
			return
		}
		_, err := c.Store.Confirm(body.ReturnSN, body.IdempotencyKey)
		if errors.Is(err, state.ErrAlreadyDone) {
			fail(w, http.StatusConflict, "already_done", "retur sudah diproses dengan aksi berbeda")
			return
		}
		ok(w, map[string]string{"result": "SUCCESS"})
	}))

	// Tawaran refund sebagian: menunggu balasan pembeli.
	mux.Handle("POST /api/v2/returns/offer", signed(c, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ReturnSN       string `json:"return_sn"`
			Amount         int64  `json:"amount"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ReturnSN == "" || body.IdempotencyKey == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn, amount, dan idempotency_key wajib ada")
			return
		}
		if body.Amount <= 0 {
			fail(w, http.StatusBadRequest, "error_param", "amount harus > 0")
			return
		}
		_, found := c.Store.Detail(body.ReturnSN)
		if !found {
			fail(w, http.StatusBadRequest, "error_param", "return_sn tidak dikenal")
			return
		}
		_, err := c.Store.Offer(body.ReturnSN, body.Amount, body.IdempotencyKey)
		if errors.Is(err, state.ErrAlreadyDone) {
			fail(w, http.StatusConflict, "already_done", "retur sudah diproses dengan aksi berbeda")
			return
		}
		ok(w, map[string]string{"result": "SUCCESS"})
	}))

	if c.Media != nil {
		mux.Handle("GET /media/", http.StripPrefix("/media/", http.FileServerFS(c.Media)))
	}
	return mux
}
