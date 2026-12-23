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
	c *genai.Client
}

func NewGemini(ctx context.Context, apiKey string) (*Gemini, error) {
	c, err := genai.NewClient(ctx, &genai.ClientConfig{APIKey: apiKey})
	if err != nil {
		return nil, err
	}
	return &Gemini{c: c}, nil
}

func (g *Gemini) Generate(ctx context.Context, model string, contents []*genai.Content, config *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	return g.c.Models.GenerateContent(ctx, model, contents, config)
}

// ErrRetryExhausted menandai 429/503 dari layanan model yang sudah dicoba maksimal beberapa kali.
// Kasus tetap checking dan dijadwalkan ulang, bukan gagal merah.
var ErrRetryExhausted = errors.New("layanan model sementara tidak tersedia, dicoba lagi nanti")

// ErrQuotaExhausted dipertahankan untuk pemanggil lama; 429 dan 503 kini punya perlakuan netral yang sama.
var ErrQuotaExhausted = ErrRetryExhausted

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

// IsRetryableModelError mengenali kuota (429) dan gangguan sementara (503) pada semua tahap model,
// termasuk Files API untuk video. Keduanya harus memakai backoff dan tidak boleh membuat kasus macet.
func IsRetryableModelError(err error) bool {
	if IsQuotaError(err) {
		return true
	}
	if err == nil {
		return false
	}
	var apiErr *genai.APIError
	if errors.As(err, &apiErr) && (apiErr.Code == 503 || strings.Contains(apiErr.Status, "UNAVAILABLE")) {
		return true
	}
	s := err.Error()
	return strings.Contains(s, "Error 503") || strings.Contains(s, "status 503") || strings.Contains(s, "UNAVAILABLE")
}

// retryState mengubah gangguan sementara menjadi state seller dan waktu percobaan berikutnya.
func retryState(now time.Time, err error) (string, time.Time) {
	text := ""
	if err != nil {
		text = strings.ToLower(err.Error())
	}
	if strings.Contains(text, "per day") || strings.Contains(text, "perday") || strings.Contains(text, "daily") || strings.Contains(text, "harian") {
		loc, locErr := time.LoadLocation("Asia/Jakarta")
		if locErr != nil {
			return "waiting_quota_daily", now.Add(24 * time.Hour)
		}
		local := now.In(loc)
		next := time.Date(local.Year(), local.Month(), local.Day(), 15, 0, 0, 0, loc)
		if !local.Before(next) {
			next = next.Add(24 * time.Hour)
		}
		return "waiting_quota_daily", next
	}
	d := retryAfter(err)
	if d < time.Minute {
		d = time.Minute
	}
	return "waiting_quota_minute", now.Add(d)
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

// modelCallTimeout membatasi satu panggilan model.
const modelCallTimeout = 90 * time.Second
