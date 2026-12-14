// Package agent berisi state machine agen pemeriksa retur dan klien Gemini (SDK google.golang.org/genai).
//
// Pembagian peran (PRD §9.1): model mengamati lewat tool baca dan menulis penjelasan, aturan Go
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

// ErrQuotaExhausted menandai 429/RESOURCE_EXHAUSTED yang sudah dicoba maksimal beberapa kali:
// kasus tetap checking dan dijadwalkan ulang, bukan gagal merah.
var ErrQuotaExhausted = errors.New("kuota model penuh, dicoba lagi nanti")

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

// maxRounds membatasi putaran tool model per kasus (PRD: paling banyak 8).
const maxRounds = 8

// modelCallTimeout membatasi satu panggilan model.
const modelCallTimeout = 90 * time.Second
