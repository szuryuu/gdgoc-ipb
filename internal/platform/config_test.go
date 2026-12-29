package platform

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLoadTTL(t *testing.T) {
	for _, tc := range []struct {
		val     string
		want    time.Duration
		wantErr bool
	}{
		{"", 30 * time.Minute, false},
		{"5", 5 * time.Minute, false},
		{"0", 0, true},
		{"abc", 0, true},
	} {
		t.Setenv("APPROVAL_TOKEN_TTL_MINUTES", tc.val)
		cfg, err := Load()
		if (err != nil) != tc.wantErr {
			t.Fatalf("ttl %q: err = %v, wantErr %v", tc.val, err, tc.wantErr)
		}
		if err == nil && cfg.ApprovalTokenTTL != tc.want {
			t.Errorf("ttl %q: got %v, want %v", tc.val, cfg.ApprovalTokenTTL, tc.want)
		}
	}
}

func TestLoadWebAPIMode(t *testing.T) {
	for _, tc := range []struct {
		val     string
		want    string
		wantErr bool
	}{
		{"", "http", false},
		{"fixture", "fixture", false},
		{"https", "", true},
	} {
		t.Setenv("WEB_API_MODE", tc.val)
		cfg, err := Load()
		if (err != nil) != tc.wantErr || cfg.WebAPIMode != tc.want {
			t.Errorf("WEB_API_MODE %q: got %q, %v", tc.val, cfg.WebAPIMode, err)
		}
	}
}

func TestSecureCookies(t *testing.T) {
	if (Config{AppBaseURL: "http://localhost:8080"}).SecureCookies() || !(Config{AppBaseURL: "https://x.test"}).SecureCookies() {
		t.Fatal("SecureCookies harus mengikuti skema APP_BASE_URL")
	}
}

func TestLoadVideoThinking(t *testing.T) {
	t.Setenv("GEMINI_VIDEO_THINKING", "low")
	cfg, err := Load()
	if err != nil || cfg.GeminiVideoThinking != "LOW" {
		t.Fatalf("GEMINI_VIDEO_THINKING low: cfg=%q err=%v", cfg.GeminiVideoThinking, err)
	}
	t.Setenv("GEMINI_VIDEO_THINKING", "not-a-level")
	if _, err := Load(); err == nil {
		t.Fatal("level thinking tidak sah harus ditolak")
	}
}

var demoLimitVars = []string{
	"DEMO_UPLOAD_DAILY_CAP", "DEMO_UPLOAD_SESSION_DAILY_CAP", "DEMO_MAX_PER_HOUR", "DEMO_MAX_SHOPS", "DEMO_CHECKS_PER_MONTH",
}

func demoLimits(c Config) [5]int {
	return [5]int{c.DemoUploadDailyCap, c.DemoUploadSessionDailyCap, c.DemoMaxPerHour, c.DemoMaxShops, c.DemoChecksPerMonth}
}

func TestLoadDemoLimitsDefaults(t *testing.T) {
	for _, k := range demoLimitVars {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := demoLimits(cfg), [5]int{10, 2, 30, 200, 10}; got != want {
		t.Errorf("default = %v, want %v (unggah global, unggah per toko, masuk per IP per jam, toko maks, pemeriksaan per bulan)", got, want)
	}
}

// Tiap variabel dibaca sendiri-sendiri: nilai berbeda supaya salah sambung terlihat.
func TestLoadDemoLimitsHonorsEnv(t *testing.T) {
	for i, k := range demoLimitVars {
		t.Setenv(k, strconv.Itoa(51+i))
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := demoLimits(cfg), [5]int{51, 52, 53, 54, 55}; got != want {
		t.Errorf("env = %v, want %v", got, want)
	}
}

// 0 adalah nilai sah (arti tiap batas ada di README), bukan "tidak diisi".
func TestLoadDemoLimitsZeroAndSpacesAreHonored(t *testing.T) {
	for _, k := range demoLimitVars {
		t.Setenv(k, " 0 ")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := demoLimits(cfg); got != [5]int{} {
		t.Errorf("env 0 = %v, want semua 0", got)
	}
}

func TestLoadDemoLimitsRejectsBadValues(t *testing.T) {
	for _, k := range demoLimitVars {
		for _, bad := range []string{"abc", "-1", "1.5", "10x"} {
			for _, other := range demoLimitVars {
				t.Setenv(other, "")
			}
			t.Setenv(k, bad)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), k) {
				t.Errorf("%s=%q: err = %v, want galat yang menyebut %s", k, bad, err, k)
			}
		}
	}
}
