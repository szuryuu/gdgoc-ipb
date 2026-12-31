// Package api berisi endpoint Returns dan Order v2 pada marketplace tiruan.
//
// Bentuk respons (pembungkus error/message/request_id/response, nama field) meniru Shopee dari ingatan dan BELUM
// dicocokkan dengan dokumentasi resmi; daftar bagian yang masih tebakan ada di docs/MOCK_API.md.
package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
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

	"saksiretur/internal/mock/sign"
	"saksiretur/internal/mock/state"
	"saksiretur/internal/platform"
)

type Config struct {
	PartnerID            string
	PartnerKey           string
	Now                  func() time.Time // default time.Now
	Store                *state.Store     // nil = marketplace kosong; dipakai bila Registry nil (tes)
	Registry             *state.Registry  // per-toko; diutamakan atas Store; ambil shopID dari query
	Media                fs.FS            // berisi <nama>.svg, disajikan di /media/; nil = tidak disajikan
	MediaDir             string           // akar media lokal bersama app untuk unggahan demo mock
	DemoMode             bool             // mengaktifkan endpoint pendaftaran retur demo bertanda tangan
	AppInternalURL       string
	InternalIngressToken string
}

// storeFor mengembalikan store untuk shopID. Bila Registry ada, delegasi ke sana;
// bila tidak, kembalikan Store global (backward compat untuk tes).
func (c Config) storeFor(shopID string) *state.Store {
	if c.Registry != nil {
		return c.Registry.StoreFor(shopID)
	}
	return c.Store
}

// confirm mengonfirmasi retur: pakai Registry (dengan persistensi) atau Store global.
func (c Config) confirm(shopID, returnSN, idempotencyKey string) (bool, error) {
	if c.Registry != nil {
		return c.Registry.Confirm(shopID, returnSN, idempotencyKey)
	}
	return c.Store.Confirm(returnSN, idempotencyKey)
}

// askBuyer mencatat pertanyaan G4: pakai Registry (dengan persistensi) atau Store global.
func (c Config) askBuyer(shopID, returnSN, question, idempotencyKey string) (bool, error) {
	if c.Registry != nil {
		return c.Registry.AskBuyer(shopID, returnSN, question, idempotencyKey)
	}
	return c.Store.AskBuyer(returnSN, question, idempotencyKey)
}

func (c Config) sendBuyerReply(shopID, returnSN, idempotencyKey string) {
	if c.AppInternalURL == "" || c.InternalIngressToken == "" || shopID == "" {
		return
	}
	go func() {
		time.Sleep(time.Second)
		payload, _ := json.Marshal(map[string]string{
			"shop_id": shopID, "return_sn": returnSN,
			"body":   "Kerusakan ada di sudut kiri bawah dan terlihat setelah paket dibuka.",
			"source": "mock", "external_id": "mock-reply-" + idempotencyKey,
			"at": c.now().UTC().Format(time.RFC3339),
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.AppInternalURL, "/")+"/internal/buyer-reply", bytes.NewReader(payload))
		if err != nil {
			return
		}
		req.Header.Set("Authorization", "Bearer "+c.InternalIngressToken)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
}

func (c Config) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// offer mencatat tawaran: pakai Registry (dengan persistensi) atau Store global.
func (c Config) offer(shopID, returnSN string, amount int64, idempotencyKey string) (bool, error) {
	if c.Registry != nil {
		return c.Registry.Offer(shopID, returnSN, amount, idempotencyKey)
	}
	return c.Store.Offer(returnSN, amount, idempotencyKey)
}

// dispute mencatat banding: pakai Registry (dengan persistensi) atau Store global.
func (c Config) dispute(shopID, returnSN, reason, idempotencyKey string) (bool, error) {
	if c.Registry != nil {
		return c.Registry.Dispute(shopID, returnSN, reason, idempotencyKey)
	}
	return c.Store.Dispute(returnSN, reason, idempotencyKey)
}

// uploadProof mencatat berkas bukti: pakai Registry (dengan persistensi) atau Store global.
func (c Config) uploadProof(shopID, returnSN, idempotencyKey string, files []state.ProofFile) (bool, error) {
	if c.Registry != nil {
		return c.Registry.UploadProof(shopID, returnSN, idempotencyKey, files)
	}
	return c.Store.UploadProof(returnSN, idempotencyKey, files)
}

func (c Config) registerDemo(shopID string, ret state.Return, order state.Order, evidence []state.Evidence) error {
	if c.Registry != nil {
		return c.Registry.RegisterDemo(shopID, ret, order, evidence)
	}
	return c.Store.RegisterDemo(ret, order, evidence)
}

// setDisputeResult menetapkan hasil banding: pakai Registry (dengan persistensi) atau Store global.
func (c Config) setDisputeResult(shopID, returnSN, result string) (bool, error) {
	if c.Registry != nil {
		return c.Registry.SetDisputeResult(shopID, returnSN, result)
	}
	return c.Store.SetDisputeResult(returnSN, result)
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
		shopID := q.Get("shop_id")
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
		list, more := c.storeFor(shopID).Returns(page, size)
		base := baseURL(r)
		for i := range list {
			imgs := make([]string, len(list[i].Image))
			for j, p := range list[i].Image {
				imgs[j], _ = platform.ResolveMediaURL(base, p)
			}
			list[i].Image = imgs
		}
		ok(w, map[string]any{"more": more, "return": list})
	}))

	mux.Handle("GET /api/v2/order/get_order_detail", signed(c, func(w http.ResponseWriter, r *http.Request) {
		q2 := r.URL.Query()
		shopID := q2.Get("shop_id")
		raw := q2.Get("order_sn_list")
		if raw == "" {
			fail(w, http.StatusBadRequest, "error_param", "order_sn_list wajib ada")
			return
		}
		sns := strings.Split(raw, ",")
		if len(sns) > 50 {
			fail(w, http.StatusBadRequest, "error_param", "order_sn_list maksimal 50")
			return
		}
		st := c.storeFor(shopID)
		orders := []state.Order{}
		for _, sn := range sns {
			if o, found := st.Order(strings.TrimSpace(sn)); found {
				orders = append(orders, o)
			}
		}
		ok(w, map[string]any{"order_list": orders})
	}))

	mux.Handle("GET /api/v2/order/get_order_list", signed(c, func(w http.ResponseWriter, r *http.Request) {
		q2 := r.URL.Query()
		page, size := 0, 100
		var err error
		if v := q2.Get("page_no"); v != "" {
			if page, err = strconv.Atoi(v); err != nil || page < 0 {
				fail(w, http.StatusBadRequest, "error_param", "page_no harus bilangan bulat >= 0")
				return
			}
		}
		if v := q2.Get("page_size"); v != "" {
			if size, err = strconv.Atoi(v); err != nil || size < 1 || size > 100 {
				fail(w, http.StatusBadRequest, "error_param", "page_size harus 1 sampai 100")
				return
			}
		}
		list, more := c.storeFor(q2.Get("shop_id")).Orders(page, size)
		ok(w, map[string]any{"more": more, "order_list": list})
	}))

	// Detail retur: sama dengan entri daftar, ditambah daftar bukti foto/video pembeli.
	mux.Handle("GET /api/v2/returns/get_return_detail", signed(c, func(w http.ResponseWriter, r *http.Request) {
		q3 := r.URL.Query()
		shopID := q3.Get("shop_id")
		sn := q3.Get("return_sn")
		if sn == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn wajib ada")
			return
		}
		d, found := c.storeFor(shopID).Detail(sn)
		if !found {
			fail(w, http.StatusBadRequest, "error_param", "return_sn tidak dikenal")
			return
		}
		// Salinan baru, bukan menulis ke slice milik store: d.Image berbagi larik dengan
		// state, jadi menulis di tempat akan menyambung base setiap panggilan.
		base := baseURL(r)
		imgs := make([]string, len(d.Image))
		for i, p := range d.Image {
			imgs[i], _ = platform.ResolveMediaURL(base, p)
		}
		d.Image = imgs
		ok(w, d)
	}))

	// Isi satu berkas bukti (bukan JSON). Nama harus tercatat di daftar bukti retur itu.
	mux.Handle("GET /api/v2/returns/get_evidence_file", signed(c, func(w http.ResponseWriter, r *http.Request) {
		q4 := r.URL.Query()
		shopID := q4.Get("shop_id")
		sn, name := q4.Get("return_sn"), q4.Get("name")
		if sn == "" || name == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn dan name wajib ada")
			return
		}
		if !safeEvidencePathPart(sn) || !safeEvidenceName(name) || !c.storeFor(shopID).HasEvidence(sn, name) {
			fail(w, http.StatusNotFound, "error_not_found", "berkas bukti tidak ada")
			return
		}
		f, err := c.openEvidence(shopID, sn, name)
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
		if rs, ok := f.(io.ReadSeeker); ok {
			modTime := time.Time{}
			if info, statErr := f.Stat(); statErr == nil {
				modTime = info.ModTime()
			}
			http.ServeContent(w, r, name, modTime, rs)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, f)
	}))

	mux.Handle("POST /api/v2/demo/create_return", signed(c, c.createDemoReturn))

	// Konfirmasi retur (terima): dana dikembalikan ke pembeli.
	mux.Handle("POST /api/v2/returns/confirm", signed(c, func(w http.ResponseWriter, r *http.Request) {
		shopID := r.URL.Query().Get("shop_id")
		var body struct {
			ReturnSN       string `json:"return_sn"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ReturnSN == "" || body.IdempotencyKey == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn dan idempotency_key wajib ada")
			return
		}
		_, found := c.storeFor(shopID).Detail(body.ReturnSN)
		if !found {
			fail(w, http.StatusBadRequest, "error_param", "return_sn tidak dikenal")
			return
		}
		_, err := c.confirm(shopID, body.ReturnSN, body.IdempotencyKey)
		if errors.Is(err, state.ErrDeadlinePassed) {
			fail(w, http.StatusConflict, "deadline_passed", "batas waktu respons sudah lewat")
			return
		}
		if errors.Is(err, state.ErrAlreadyDone) {
			fail(w, http.StatusConflict, "already_done", "retur sudah diproses dengan aksi berbeda")
			return
		}
		ok(w, map[string]string{"result": "SUCCESS"})
	}))

	// Tawaran refund sebagian: menunggu balasan pembeli.
	mux.Handle("POST /api/v2/returns/offer", signed(c, func(w http.ResponseWriter, r *http.Request) {
		shopID := r.URL.Query().Get("shop_id")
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
		_, found := c.storeFor(shopID).Detail(body.ReturnSN)
		if !found {
			fail(w, http.StatusBadRequest, "error_param", "return_sn tidak dikenal")
			return
		}
		_, err := c.offer(shopID, body.ReturnSN, body.Amount, body.IdempotencyKey)
		if errors.Is(err, state.ErrDeadlinePassed) {
			fail(w, http.StatusConflict, "deadline_passed", "batas waktu respons sudah lewat")
			return
		}
		if errors.Is(err, state.ErrAlreadyDone) {
			fail(w, http.StatusConflict, "already_done", "retur sudah diproses dengan aksi berbeda")
			return
		}
		ok(w, map[string]string{"result": "SUCCESS"})
	}))

	// Tanya pembeli satu ronde: menunggu balasan tanpa mengubah keputusan marketplace.
	mux.Handle("POST /api/v2/returns/ask", signed(c, func(w http.ResponseWriter, r *http.Request) {
		shopID := r.URL.Query().Get("shop_id")
		var body struct {
			ShopID         string `json:"shop_id"`
			ReturnSN       string `json:"return_sn"`
			Question       string `json:"question"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ReturnSN == "" || body.Question == "" || body.IdempotencyKey == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn, question, dan idempotency_key wajib ada")
			return
		}
		if len([]rune(body.Question)) > 500 {
			fail(w, http.StatusBadRequest, "error_param", "question maksimal 500 karakter")
			return
		}
		if _, found := c.storeFor(shopID).Detail(body.ReturnSN); !found {
			fail(w, http.StatusBadRequest, "error_param", "return_sn tidak dikenal")
			return
		}
		created, err := c.askBuyer(shopID, body.ReturnSN, body.Question, body.IdempotencyKey)
		if errors.Is(err, state.ErrAlreadyDone) {
			fail(w, http.StatusConflict, "already_done", "pertanyaan pembeli sudah dikirim")
			return
		}
		if err != nil {
			fail(w, http.StatusInternalServerError, "error_server", "pertanyaan tidak bisa dicatat")
			return
		}
		if created {
			c.sendBuyerReply(body.ShopID, body.ReturnSN, body.IdempotencyKey)
		}
		ok(w, map[string]string{"result": "SUCCESS"})
	}))

	// Ajukan banding: retur masuk status SELLER_DISPUTE.
	mux.Handle("POST /api/v2/returns/dispute", signed(c, func(w http.ResponseWriter, r *http.Request) {
		shopID := r.URL.Query().Get("shop_id")
		var body struct {
			ReturnSN       string `json:"return_sn"`
			Reason         string `json:"reason"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ReturnSN == "" || body.IdempotencyKey == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn dan idempotency_key wajib ada")
			return
		}
		if _, found := c.storeFor(shopID).Detail(body.ReturnSN); !found {
			fail(w, http.StatusBadRequest, "error_param", "return_sn tidak dikenal")
			return
		}
		_, err := c.dispute(shopID, body.ReturnSN, body.Reason, body.IdempotencyKey)
		if errors.Is(err, state.ErrDeadlinePassed) {
			fail(w, http.StatusConflict, "deadline_passed", "batas waktu respons sudah lewat")
			return
		}
		if errors.Is(err, state.ErrAlreadyDone) {
			fail(w, http.StatusConflict, "already_done", "retur sudah diproses dengan aksi berbeda")
			return
		}
		if err != nil {
			fail(w, http.StatusInternalServerError, "error_server", "banding tidak bisa dicatat")
			return
		}
		ok(w, map[string]string{"result": "SUCCESS"})
	}))

	// Unggah berkas bukti banding (multipart): nama dan hash berkas tercatat.
	mux.Handle("POST /api/v2/returns/upload_proof", signed(c, func(w http.ResponseWriter, r *http.Request) {
		shopID := r.URL.Query().Get("shop_id")
		if err := r.ParseMultipartForm(20 << 20); err != nil {
			fail(w, http.StatusBadRequest, "error_param", "body multipart tidak sah")
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()
		returnSN := r.FormValue("return_sn")
		idempotencyKey := r.FormValue("idempotency_key")
		if returnSN == "" || idempotencyKey == "" {
			fail(w, http.StatusBadRequest, "error_param", "return_sn dan idempotency_key wajib ada")
			return
		}
		if _, found := c.storeFor(shopID).Detail(returnSN); !found {
			fail(w, http.StatusBadRequest, "error_param", "return_sn tidak dikenal")
			return
		}
		var files []state.ProofFile
		for _, fh := range r.MultipartForm.File["proof_files"] {
			f, err := fh.Open()
			if err != nil {
				fail(w, http.StatusBadRequest, "error_param", "berkas bukti tidak bisa dibaca")
				return
			}
			data, err := io.ReadAll(io.LimitReader(f, 10<<20))
			f.Close()
			if err != nil || len(data) == 0 {
				fail(w, http.StatusBadRequest, "error_param", "berkas bukti kosong atau terlalu besar")
				return
			}
			sum := sha256.Sum256(data)
			files = append(files, state.ProofFile{Name: fh.Filename, Size: int64(len(data)), Sha256: hex.EncodeToString(sum[:])})
		}
		if len(files) == 0 {
			fail(w, http.StatusBadRequest, "error_param", "setidaknya satu berkas bukti wajib ada")
			return
		}
		_, err := c.uploadProof(shopID, returnSN, idempotencyKey, files)
		if errors.Is(err, state.ErrNoDispute) {
			fail(w, http.StatusBadRequest, "error_param", "banding belum diajukan")
			return
		}
		if err != nil {
			fail(w, http.StatusInternalServerError, "error_server", "bukti tidak bisa dicatat")
			return
		}
		ok(w, map[string]string{"result": "SUCCESS"})
	}))

	if c.DemoMode {
		// Endpoint khusus demo: menetapkan hasil banding (won/lost) untuk kasus yang sedang ditinjau.
		mux.Handle("POST /api/v2/demo/set_dispute_result", signed(c, func(w http.ResponseWriter, r *http.Request) {
			shopID := r.URL.Query().Get("shop_id")
			var body struct {
				ReturnSN string `json:"return_sn"`
				Result   string `json:"result"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ReturnSN == "" {
				fail(w, http.StatusBadRequest, "error_param", "return_sn wajib ada")
				return
			}
			_, err := c.setDisputeResult(shopID, body.ReturnSN, body.Result)
			if errors.Is(err, state.ErrNoDispute) {
				fail(w, http.StatusBadRequest, "error_param", "banding belum diajukan")
				return
			}
			if err != nil {
				fail(w, http.StatusBadRequest, "error_param", "hasil banding harus won atau lost")
				return
			}
			ok(w, map[string]string{"result": "SUCCESS"})
		}))
	}

	if c.Media != nil {
		mux.Handle("GET /media/", http.StripPrefix("/media/", http.FileServerFS(c.Media)))
	}
	return mux
}
