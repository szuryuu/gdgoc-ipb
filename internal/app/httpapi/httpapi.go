// Package httpapi berisi handler HTTP aplikasi. Bentuk data dan kode error mengikuti docs/API.md.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"mime"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/agent"
	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/casesync"
	"saksiretur/internal/app/events"
	"saksiretur/internal/app/notify"
	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
)

// Go dan image alpine tidak punya tipe MIME bawaan untuk berkas ini.
func init() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	_ = mime.AddExtensionType(".woff2", "font/woff2")
}

// indexMeta adalah penanda mode API pada web/index.html; New menggantinya sesuai Deps.WebAPIMode.
// Nama meta harus sama dengan pemilih di web/js/api.js dan tag bawaan di web/index.html.
const indexMeta = `<meta name="saksiretur-api" content="fixture">`

// xRequestedWith adalah nilai header anti-CSRF yang dikirim web (web/js/api-http.js) dan diverifikasi di sini.
const xRequestedWith = "saksiretur"

type Deps struct {
	Static               fs.FS // berisi index.html di akarnya
	Pool                 *pgxpool.Pool
	ReturnsFor           func(marketplaceShopID string) returns.Client // klien marketplace per toko
	OrdersFor            func(marketplaceShopID string) orders.Client  // validasi nomor pesanan per toko
	MarketplaceBaseURL   string                                        // thumb hanya diambil dari host ini
	MarketplaceShopID    string                                        // tidak dipakai lagi untuk demo; tetap ada untuk compat
	WebAPIMode           string                                        // "http" atau "fixture"
	SessionSecret        string
	WebhookSecret        string
	InternalIngressToken string
	SecureCookies        bool
	Google               *auth.Google // opsional; Google login aktif bila Enabled()
	Log                  *slog.Logger
	Now                  func() time.Time // default time.Now
	HTTP                 *http.Client     // untuk mengambil thumb; default timeout 10 detik
	Analyzer             *agent.Queue     // pekerja analisis kasus; kasus baru masuk antrean lewat Enqueue
	Syncer               *casesync.Syncer // opsional: dibagi dengan penjadwal latar; default dibuat di New
	Telegram             *notify.Service  // nil bila TELEGRAM_BOT_TOKEN kosong
	Events               *events.Hub      // pembaruan langsung (SSE) per kasus
	ApprovalTTL          time.Duration    // masa berlaku token persetujuan; default 30 menit
	ApprovalVerifier     approvalIssuer   // opsional: dipakai di approve untuk menerbitkan token
	// Batas demo; nilai dari env lewat platform.Config.
	DemoMaxPerHour            int          // batas pembuatan toko demo per IP per jam (0 = tanpa batas)
	DemoMaxShops              int          // batas total toko demo aktif (0 = tanpa batas)
	TrustedProxies            []*net.IPNet // CIDR proxy tepercaya untuk XFF; nil = abaikan XFF
	MediaDir                  string
	DemoMode                  bool
	DemoUploadDailyCap        int // unggahan diterima per hari, semua toko demo (<1 = ditutup)
	DemoUploadSessionDailyCap int // unggahan diterima per hari per toko demo (<1 = ditutup)
	DemoChecksPerMonth        int // pemeriksaan per bulan per toko demo (0 = ikut paket)
}

// approvalIssuer adalah subset approval.Store yang dipakai handler approve.
type approvalIssuer interface {
	// StartSendingAndIssue: satu UPDATE atomic pending/failed→sending + terbit token.
	// 0 baris → pgx.ErrNoRows: harus berhenti SEBELUM memanggil marketplace.
	StartSendingAndIssue(ctx context.Context, shopID, approvalID string) (token string, row approvalSendRow, err error)
	RollbackConsume(ctx context.Context, approvalID, endpoint string) error
}

// approvalSendRow adalah bagian dari store.StartSendingRow yang dipakai handler.
// Duplikasi kecil untuk menghindari impor store di httpapi.go (interface).
type approvalSendRow = store.StartSendingRow

type server struct {
	Deps
	auth   *auth.Manager
	syncer *casesync.Syncer
	index  *asset            // index.html dengan meta mode API
	assets map[string]*asset // berkas statis lain, kunci: path tanpa "/" di depan
}

func New(d Deps) (http.Handler, error) {
	if d.WebAPIMode != "http" && d.WebAPIMode != "fixture" {
		return nil, fmt.Errorf("WebAPIMode harus http atau fixture, bukan %q", d.WebAPIMode)
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.HTTP == nil {
		// Tidak mengikuti redirect: pemeriksaan host pada thumb tidak boleh dilewati lewat pengalihan.
		d.HTTP = &http.Client{
			Timeout:       10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	if d.Events == nil {
		d.Events = events.NewHub()
	}
	raw, err := fs.ReadFile(d.Static, "index.html")
	if err != nil {
		return nil, fmt.Errorf("baca index.html: %w", err)
	}
	if !bytes.Contains(raw, []byte(indexMeta)) {
		return nil, errors.New("index.html tidak memuat " + indexMeta + "; mode API tidak bisa diatur")
	}
	if d.Syncer == nil {
		d.Syncer = &casesync.Syncer{Pool: d.Pool, ReturnsFor: d.ReturnsFor, Now: d.Now}
	}
	assets, err := newAssets(d.Static)
	if err != nil {
		return nil, fmt.Errorf("baca berkas statis: %w", err)
	}
	s := &server{
		Deps:   d,
		auth:   &auth.Manager{Pool: d.Pool, Secret: []byte(d.SessionSecret), Secure: d.SecureCookies, Now: d.Now},
		syncer: d.Syncer,
		index:  newAsset(".html", bytes.Replace(raw, []byte(indexMeta), []byte(`<meta name="saksiretur-api" content="`+d.WebAPIMode+`">`), 1)),
		assets: assets,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/capabilities", s.capabilities)
	mux.HandleFunc("GET /api/plans", s.listPlans)
	mux.HandleFunc("GET /{$}", s.serveIndex)

	mux.HandleFunc("GET /api/session", s.getSession)
	mux.HandleFunc("POST /api/session/demo", s.demoLogin)
	mux.HandleFunc("POST /api/session/logout", s.logout)
	if d.Google.Enabled() {
		mux.HandleFunc("GET /auth/google/start", s.googleStart)
		mux.HandleFunc("GET /auth/google/callback", s.googleCallback)
	}
	mux.Handle("POST /api/shop/connect", s.authed(s.connectShop))
	mux.Handle("POST /api/shop/disconnect", s.authed(s.disconnectShop))
	mux.Handle("POST /api/telegram/link", s.authed(s.telegramLink))
	mux.Handle("GET /api/telegram/status", s.authed(s.telegramStatus))

	mux.Handle("GET /api/cases", s.authed(s.listCases))
	mux.Handle("GET /api/orders", s.authed(s.listOrders))
	mux.Handle("GET /api/cases/{id}", s.authed(s.getCase))
	mux.Handle("GET /api/cases/{id}/thumb", s.authed(s.caseThumb))
	mux.Handle("GET /api/cases/{id}/media/{name}", s.authed(s.caseMedia))
	mux.Handle("GET /api/cases/{id}/frames/{name}", s.authed(s.caseFrame))
	mux.Handle("GET /api/cases/{id}/events", s.authed(s.caseEvents))
	mux.Handle("GET /api/cases/{id}/trace", s.authed(s.caseTrace))
	mux.Handle("GET /api/cases/{id}/proof", s.authed(s.caseProof))
	mux.Handle("POST /api/cases/{id}/recheck", s.authed(s.recheckCase))
	mux.Handle("POST /api/cases/{id}/ask", s.authed(s.askBuyer))
	mux.Handle("POST /api/cases/{id}/cancel-ask", s.authed(s.cancelBuyerAsk))
	mux.HandleFunc("POST /internal/buyer-reply", s.receiveBuyerReply)
	mux.Handle("POST /api/cases/{id}/dev-dispute-result", s.authed(s.devDisputeResult))
	mux.Handle("POST /api/test-cases", s.authed(s.createTestCase))
	mux.Handle("POST /api/uploads", s.authed(s.uploadPacking))
	// Persetujuan G1 (slice 4)
	mux.Handle("POST /api/cases/{id}/approvals", s.authed(s.createApproval))
	mux.Handle("POST /api/approvals/{id}/approve", s.authed(s.approveAction))
	mux.Handle("POST /api/approvals/{id}/cancel", s.authed(s.cancelApproval))
	mux.Handle("GET /api/audit", s.authed(s.listAudit))
	notReady := append([]string{}, notImplemented...)
	if !d.Google.Enabled() {
		notReady = append(notReady, "GET /auth/google/start")
	}
	for _, route := range notReady {
		mux.Handle(route, s.authed(func(w http.ResponseWriter, _ *http.Request, _ auth.Session) {
			writeError(w, http.StatusNotImplemented, "not_implemented", "Fitur ini belum tersedia.", false)
		}))
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "Alamat tidak dikenal.", false)
	})
	static := http.FileServerFS(d.Static)
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.serveAsset(w, r) {
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if _, err := fs.Stat(d.Static, name); err == nil {
				static.ServeHTTP(w, r)
				return
			}
		}
		if isAssetPath(r.URL.Path) {
			static.ServeHTTP(w, r)
			return
		}
		s.serveIndexStatus(w, r, http.StatusNotFound)
	}))

	return noStoreAPI(requireXHR(mux)), nil
}

// capabilities mengembalikan daftar fitur yang sudah diimplementasikan.
// Fitur true = semua rute-nya sudah punya handler sungguhan (tidak ada di notImplemented).
func (s *server) capabilityValues() map[string]bool {
	ni := make(map[string]bool, len(notImplemented))
	for _, r := range notImplemented {
		ni[r] = true
	}
	caps := make(map[string]bool, len(featureRoutes)+2)
	for name, routes := range featureRoutes {
		active := true
		for _, r := range routes {
			if ni[r] {
				active = false
				break
			}
		}
		caps[name] = active
	}
	caps["google_login"] = s.Google.Enabled()
	caps["telegram"] = s.Telegram != nil
	caps["test_cases"] = s.DemoMode
	caps["multi_store"] = false
	caps["mobile_recording"] = false
	return caps
}

func (s *server) capabilities(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.capabilityValues())
}

func (s *server) serveIndex(w http.ResponseWriter, r *http.Request) {
	s.serveIndexStatus(w, r, http.StatusOK)
}

func (s *server) serveIndexStatus(w http.ResponseWriter, r *http.Request, status int) {
	s.index.serve(w, r, status)
}

func isAssetPath(p string) bool {
	clean := path.Clean(p)
	return path.Ext(clean) != "" || clean == "/css" || clean == "/js" || clean == "/fonts" || clean == "/assets" ||
		strings.HasPrefix(clean, "/css/") || strings.HasPrefix(clean, "/js/") || strings.HasPrefix(clean, "/fonts/") || strings.HasPrefix(clean, "/assets/")
}

// requireXHR: semua permintaan pengubah ke /api/ wajib membawa X-Requested-With: saksiretur. Form lintas-situs
// tidak bisa menambahkan header itu tanpa preflight CORS, jadi ini menutup CSRF bersama SameSite=Lax pada cookie.
func requireXHR(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-Requested-With") != xRequestedWith {
				// "forbidden" tidak ada di tabel error docs/API.md; antarmuka menampilkannya sebagai galat umum.
				writeError(w, http.StatusForbidden, "forbidden", "Akses ditolak. Muat ulang halaman, lalu coba lagi.", false)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// authed menjalankan h hanya untuk pemanggil yang sudah masuk; selain itu 401 unauthenticated.
func (s *server) authed(h func(http.ResponseWriter, *http.Request, auth.Session)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.auth.Lookup(r.Context(), r)
		if errors.Is(err, auth.ErrNoSession) {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Belum masuk.", false)
			return
		}
		if err != nil {
			s.serverError(w, "cari sesi", err)
			return
		}
		s.syncer.Touch(sess.Shop.ID) // penjadwal latar hanya menyinkronkan toko yang sedang dipakai
		h(w, r, sess)
	})
}

func (s *server) serverError(w http.ResponseWriter, what string, err error) {
	if errors.Is(err, context.Canceled) {
		// Klien memutuskan koneksi (pindah halaman atau menutup tab) di tengah request:
		// bukan kesalahan server, jadi bukan error di log.
		s.Log.Debug(what, "err", err)
		return
	}
	s.Log.Error(what, "err", err)
	writeError(w, http.StatusInternalServerError, "server_error", "Ada gangguan sementara. Coba lagi.", true)
}

type apiError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
	Field     string `json:"field,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string, retryable bool) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: msg, Retryable: retryable}})
}

// writeLimit menjawab 429 karena batas demo. Kapan dibuka lagi ada di msg (untuk seller) dan
// header Retry-After (untuk klien lain); retryAfter <= 0 berarti tidak ada waktu buka lagi.
func writeLimit(w http.ResponseWriter, code, msg string, retryAfter time.Duration) {
	if secs := int(math.Ceil(retryAfter.Seconds())); secs > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(secs))
	}
	writeError(w, http.StatusTooManyRequests, code, msg, false)
}

var wib = time.FixedZone("WIB", 7*60*60)

// retryIn: "dalam 23 menit (sekitar pukul 15.00 WIB)"; pembulatan ke atas ke menit penuh.
func retryIn(d time.Duration, now time.Time) string {
	m := max(int((d+time.Minute-1)/time.Minute), 1)
	span := fmt.Sprintf("%d menit", m%60)
	switch {
	case m < 60:
	case m%60 == 0:
		span = fmt.Sprintf("%d jam", m/60)
	default:
		span = fmt.Sprintf("%d jam %s", m/60, span)
	}
	return fmt.Sprintf("dalam %s (sekitar pukul %s WIB)", span, now.Add(time.Duration(m)*time.Minute).In(wib).Format("15.04"))
}

// featureRoutes: nama fitur → rute yang perlu ada agar fitur itu aktif.
// Satu tempat untuk semua; saat slice mengimplementasikan suatu fitur, hapus rute-rutenya dari sini
// dan daftarkan handler sungguhan. Endpoint GET /api/capabilities membaca map ini.
var featureRoutes = map[string][]string{
	"connect":    {"POST /api/shop/connect", "POST /api/shop/disconnect"},
	"telegram":   {"POST /api/telegram/link", "GET /api/telegram/status"},
	"approvals":  {"POST /api/cases/{id}/approvals", "POST /api/approvals/{id}/approve", "POST /api/approvals/{id}/cancel"},
	"history":    {"GET /api/audit"},
	"upload":     {"POST /api/uploads"},
	"test_cases": {"POST /api/test-cases"},
}

// notImplemented: rute yang belum punya handler sungguhan.
// google_login ditambahkan secara dinamis di New bila kredensial OAuth belum dikonfigurasi.
var notImplemented = func() []string {
	order := []string{} // connect, Telegram, approvals, history, dan upload sudah ada
	seen := make(map[string]bool)
	var routes []string
	for _, k := range order {
		for _, r := range featureRoutes[k] {
			if !seen[r] {
				seen[r] = true
				routes = append(routes, r)
			}
		}
	}
	return routes
}()
