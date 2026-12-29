// Package agent berisi state machine agen pemeriksa retur dan klien Gemini (SDK google.golang.org/genai).
//
// Pembagian peran: model mengamati lewat tool baca dan menulis penjelasan, aturan Go
// (internal/app/rules) memutuskan, seller menyetujui di gerbang. Model tidak pernah diberi tool tulis.
package agent

import (
	"context"
	"errors"
	"math/rand"
	"strings"
	"time"

	"google.golang.org/genai"
)

// ModelClient adalah permukaan model yang dipakai agen; implementasi asli membungkus SDK Gemini,
// test memakai palsu. Tidak ada test yang memanggil API asli kecuali test integrasi REQUIRE_GEMINI=1.
type ModelClient interface {
	Generate(ctx context.Context, model string, contents []*genai.Content, config *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error)
}

// Gemini membungkus SDK resmi google.golang.org/genai.
type Gemini struct {
	c     *genai.Client
	files videoFilesAPI
}

func NewGemini(ctx context.Context, apiKey string) (*Gemini, error) {
	c, err := genai.NewClient(ctx, &genai.ClientConfig{APIKey: apiKey})
	if err != nil {
		return nil, err
	}
	return &Gemini{c: c, files: c.Files}, nil
}

func (g *Gemini) Generate(ctx context.Context, model string, contents []*genai.Content, config *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	return g.c.Models.GenerateContent(ctx, model, contents, config)
}

// ErrRetryExhausted menandai gangguan sementara yang harus dijadwalkan ulang.
var ErrRetryExhausted = errors.New("layanan model sementara tidak tersedia, dicoba lagi nanti")

// ErrRetryLimit menandai gangguan sementara yang sudah melewati batas percobaan.
var ErrRetryLimit = errors.New("batas percobaan layanan model terlampaui")

// ErrQuotaExhausted dipertahankan untuk pemanggil lama; retry sementara tetap netral.
var ErrQuotaExhausted = ErrRetryExhausted

const (
	fastRetryDelay     = 2 * time.Second
	modelCallTimeout   = 90 * time.Second
	videoCallTimeout   = 180 * time.Second
	videoUploadTimeout = 120 * time.Second
)

type retryError struct {
	cause    error
	retries  int
	daily    bool
	terminal bool
}

func (e *retryError) Error() string { return e.cause.Error() }
func (e *retryError) Unwrap() []error {
	if e.terminal {
		return []error{ErrRetryLimit, e.cause}
	}
	return []error{ErrRetryExhausted, e.cause}
}

func retryErrorInfo(err error) (retries int, daily bool, ok bool) {
	var retryErr *retryError
	if !errors.As(err, &retryErr) {
		return 0, false, false
	}
	return retryErr.retries, retryErr.daily, true
}

func retryCount(r *runner) int {
	if r == nil || r.attempt < 1 {
		return 0
	}
	return r.attempt - 1
}

func busyFailureMessage() string {
	return "Pemeriksa sedang sibuk setelah beberapa percobaan. Bukti tidak bisa diperiksa. Coba periksa ulang nanti."
}

func busyRetryMessage(next time.Time) string {
	return "Pemeriksa sedang sibuk. Dicoba lagi otomatis sekitar pukul " + next.In(jakartaLocation).Format("15.04") + "."
}

// IsQuotaError mengenali 429/RESOURCE_EXHAUSTED dari SDK Gemini. SDK bisa mengembalikan APIError
// sebagai nilai (bukan penunjuk) di jalur tertentu, yang tidak dikenali errors.As — jadi teks juga diperiksa.
func IsQuotaError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *genai.APIError
	if errors.As(err, &apiErr) {
		if apiErr.Code == 429 || strings.Contains(apiErr.Status, "RESOURCE_EXHAUSTED") {
			return true
		}
	}
	s := err.Error()
	return strings.Contains(s, "RESOURCE_EXHAUSTED") || strings.Contains(s, "Error 429")
}

// IsRetryableModelError mengenali kuota (429) dan gangguan sementara (503/504) pada semua tahap model,
// termasuk Files API untuk video. Batas waktu lokal juga diperlakukan sebagai gangguan sementara.
func IsRetryableModelError(err error) bool {
	if IsQuotaError(err) {
		return true
	}
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var apiErr *genai.APIError
	if errors.As(err, &apiErr) && (apiErr.Code == 503 || apiErr.Code == 504 ||
		strings.Contains(apiErr.Status, "UNAVAILABLE") || strings.Contains(apiErr.Status, "DEADLINE_EXCEEDED")) {
		return true
	}
	s := err.Error()
	return strings.Contains(s, "Error 503") || strings.Contains(s, "status 503") || strings.Contains(s, "UNAVAILABLE") ||
		strings.Contains(s, "Error 504") || strings.Contains(s, "status 504") || strings.Contains(s, "DEADLINE_EXCEEDED")
}

// retryState mengubah gangguan sementara menjadi state seller dan waktu percobaan berikutnya.
func retryState(now time.Time, err error) (string, time.Time) {
	if isDailyQuotaError(err) {
		local := now.In(jakartaLocation)
		next := time.Date(local.Year(), local.Month(), local.Day(), 15, 0, 0, 0, jakartaLocation)
		if !local.Before(next) {
			next = next.Add(24 * time.Hour)
		}
		return "waiting_quota_daily", next
	}
	d := retryAfter(err)
	if d < time.Minute {
		d = time.Minute
	}
	return "waiting_model", now.Add(d)
}

func isDailyQuotaError(err error) bool {
	text := ""
	if err != nil {
		text = strings.ToLower(err.Error())
	}
	return strings.Contains(text, "per day") || strings.Contains(text, "perday") || strings.Contains(text, "daily") || strings.Contains(text, "harian")
}

// retryAfter membaca Retry-After dari detail error Gemini (google.rpc.RetryInfo retryDelay, mis. "22s").
func retryAfter(err error) time.Duration {
	var apiErr *genai.APIError
	if !errors.As(err, &apiErr) {
		return 0
	}
	for _, d := range apiErr.Details {
		if t, _ := d["@type"].(string); !strings.Contains(t, "RetryInfo") {
			continue
		}
		if rd, ok := d["retryDelay"].(string); ok {
			if dur, err := time.ParseDuration(rd); err == nil && dur > 0 {
				return dur
			}
		}
	}
	return 0
}

// quotaDelay menghitung jadwal ulang setelah kuota habis: 1, 2, 4, 8 menit ... maksimal 10 menit, dengan jitter.
func quotaDelay(attempt int, base time.Duration) time.Duration {
	cap := 10 * time.Minute
	n := int64(1) << uint(attempt)
	if n > 8 {
		n = 8
	}
	d := base * time.Duration(n)
	if d > cap {
		d = cap
	}
	j := time.Duration(rand.Int63n(int64(d) / 4)) // jitter ±25%
	return d + j
}

// MaxQuotaRetries: banyaknya percobaan ulang untuk 429 sebelum kasus dijadwalkan ulang (maksimal 3).
const MaxQuotaRetries = 3

// maxRounds membatasi putaran tool model per kasus (paling banyak 8).
const maxRounds = 8

var jakartaLocation = time.FixedZone("Asia/Jakarta", 7*60*60)
