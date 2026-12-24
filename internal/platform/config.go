// Package platform berisi hal lintas-layanan: konfigurasi dari env, logger, koneksi DB, dan server HTTP.
package platform

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config dibaca dari variabel lingkungan; daftar lengkapnya ada di .env.example.
type Config struct {
	DatabaseURL string

	GeminiAPIKey         string
	GeminiModel          string
	GeminiVideoModel     string
	GeminiVideoThinking  string   // level ThinkingConfig untuk observe_video; default LOW
	GeminiMaxConcurrency int      // batas panggilan model serentak (hormati RPM model)
	AnalyzeOnly          []string // daftar ID kasus yang boleh dianalisis; kosong = semua
	GeminiPriceInPerM    float64  // perkiraan harga per 1 juta token masuk (USD)
	GeminiPriceOutPerM   float64  // perkiraan harga per 1 juta token keluar (USD)

	MarketplaceBaseURL    string
	MarketplacePartnerID  string
	MarketplacePartnerKey string
	MarketplaceShopID     string

	WebhookSecret      string
	SessionSecret      string
	ApprovalTokenTTL   time.Duration
	AppBaseURL         string
	GoogleClientID     string
	GoogleClientSecret string

	TelegramBotToken   string
	MediaDir           string
	DemoMode           bool // enables browser-only test case creation
	DemoUploadDailyCap int  // global daily cap for accepted demo test-case uploads

	// WebAPIMode menentukan isi <meta name="clockwork-api"> pada index.html: "http" (backend) atau "fixture" (data contoh).
	WebAPIMode string

	// Batas toko demo.
	DemoMaxPerHour int          // batas pembuatan toko demo per IP per jam (default 10)
	DemoMaxShops   int          // batas total toko demo aktif (default 200)
	TrustedProxies []*net.IPNet // CIDR proxy tepercaya untuk XFF (env TRUSTED_PROXIES)
}

// SecureCookies: cookie sesi hanya dikirim lewat HTTPS bila aplikasi diakses lewat HTTPS.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.AppBaseURL, "https://") }

// Load tidak mewajibkan variabel apa pun; tiap layanan memeriksa sendiri yang ia butuhkan.
func Load() (Config, error) {
	ttl, err := strconv.Atoi(env("APPROVAL_TOKEN_TTL_MINUTES", "30"))
	if err != nil || ttl <= 0 {
		return Config{}, fmt.Errorf("APPROVAL_TOKEN_TTL_MINUTES harus bilangan bulat positif")
	}
	mode := env("WEB_API_MODE", "http")
	if mode != "http" && mode != "fixture" {
		return Config{}, fmt.Errorf("WEB_API_MODE harus http atau fixture, bukan %q", mode)
	}
	maxConc, err := strconv.Atoi(env("GEMINI_MAX_CONCURRENCY", "1"))
	if err != nil || maxConc < 1 {
		return Config{}, fmt.Errorf("GEMINI_MAX_CONCURRENCY harus bilangan bulat positif")
	}
	priceIn, err := strconv.ParseFloat(env("GEMINI_PRICE_IN_PER_M", "0"), 64)
	if err != nil || priceIn < 0 {
		return Config{}, fmt.Errorf("GEMINI_PRICE_IN_PER_M harus angka >= 0")
	}
	priceOut, err := strconv.ParseFloat(env("GEMINI_PRICE_OUT_PER_M", "0"), 64)
	if err != nil || priceOut < 0 {
		return Config{}, fmt.Errorf("GEMINI_PRICE_OUT_PER_M harus angka >= 0")
	}
	videoThinking := strings.ToUpper(strings.TrimSpace(env("GEMINI_VIDEO_THINKING", "LOW")))
	switch videoThinking {
	case "MINIMAL", "LOW", "MEDIUM", "HIGH", "XHIGH":
	default:
		return Config{}, fmt.Errorf("GEMINI_VIDEO_THINKING harus MINIMAL, LOW, MEDIUM, HIGH, atau XHIGH")
	}
	var analyzeOnly []string
	for _, id := range strings.Split(env("ANALYZE_ONLY", ""), ",") {
		id = strings.ToUpper(strings.TrimSpace(id))
		if id != "" {
			analyzeOnly = append(analyzeOnly, id)
		}
	}
	return Config{
		DatabaseURL: env("DATABASE_URL", ""),

		GeminiAPIKey:         env("GEMINI_API_KEY", ""),
		GeminiModel:          env("GEMINI_MODEL", ""),
		GeminiVideoModel:     env("GEMINI_VIDEO_MODEL", ""),
		GeminiVideoThinking:  videoThinking,
		GeminiMaxConcurrency: maxConc,
		AnalyzeOnly:          analyzeOnly,
		GeminiPriceInPerM:    priceIn,
		GeminiPriceOutPerM:   priceOut,

		MarketplaceBaseURL:    env("MARKETPLACE_BASE_URL", "http://localhost:8081"),
		MarketplacePartnerID:  env("MARKETPLACE_PARTNER_ID", ""),
		MarketplacePartnerKey: env("MARKETPLACE_PARTNER_KEY", ""),
		MarketplaceShopID:     env("MARKETPLACE_SHOP_ID", ""),

		WebhookSecret:      env("WEBHOOK_SECRET", ""),
		SessionSecret:      env("SESSION_SECRET", ""),
		ApprovalTokenTTL:   time.Duration(ttl) * time.Minute,
		AppBaseURL:         env("APP_BASE_URL", "http://localhost:8080"),
		GoogleClientID:     env("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: env("GOOGLE_CLIENT_SECRET", ""),

		TelegramBotToken:   env("TELEGRAM_BOT_TOKEN", ""),
		MediaDir:           env("MEDIA_DIR", "var/media"),
		DemoMode:           env("DEMO_MODE", "false") == "true",
		DemoUploadDailyCap: envInt("DEMO_UPLOAD_DAILY_CAP", 10),

		WebAPIMode: mode,

		DemoMaxPerHour: envInt("DEMO_MAX_PER_HOUR", 10),
		DemoMaxShops:   envInt("DEMO_MAX_SHOPS", 200),
		TrustedProxies: parseCIDRList(env("TRUSTED_PROXIES", "")),
	}, nil
}

// parseCIDRList mengurai daftar CIDR yang dipisah koma. Entri kosong diabaikan.
// Nilai yang tidak valid diabaikan (tidak fatal: konfigurasi proxy tidak wajib ada).
func parseCIDRList(s string) []*net.IPNet {
	var out []*net.IPNet
	for _, cidr := range strings.Split(s, ",") {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			continue
		}
		_, ipNet, err := net.ParseCIDR(cidr)
		if err != nil {
			continue // abaikan entri tidak valid
		}
		out = append(out, ipNet)
	}
	return out
}

func envInt(key string, def int) int {
	v := env(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	return n
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
