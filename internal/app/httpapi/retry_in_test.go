package httpapi

import (
	"testing"
	"time"
)

func TestRetryIn(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 37, 0, 0, time.UTC) // 17.37 WIB
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{0, "dalam 1 menit (sekitar pukul 17.38 WIB)"},
		{30 * time.Second, "dalam 1 menit (sekitar pukul 17.38 WIB)"},
		{23 * time.Minute, "dalam 23 menit (sekitar pukul 18.00 WIB)"},
		{23*time.Minute + time.Second, "dalam 24 menit (sekitar pukul 18.01 WIB)"}, // dibulatkan ke atas
		{time.Hour, "dalam 1 jam (sekitar pukul 18.37 WIB)"},
		{61 * time.Minute, "dalam 1 jam 1 menit (sekitar pukul 18.38 WIB)"},
		{6*time.Hour + 23*time.Minute, "dalam 6 jam 23 menit (sekitar pukul 00.00 WIB)"},
		{24 * time.Hour, "dalam 24 jam (sekitar pukul 17.37 WIB)"},
	} {
		if got := retryIn(tc.d, now); got != tc.want {
			t.Errorf("retryIn(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}
