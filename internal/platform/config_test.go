package platform

import (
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
