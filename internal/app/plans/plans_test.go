package plans

import "testing"

func TestChecksLimit(t *testing.T) {
	gratis := Get("gratis")
	for _, tc := range []struct {
		name      string
		demo      bool
		demoLimit int
		want      int64
	}{
		{"toko demo memakai batas demo", true, 20, 20},
		{"batas demo lebih kecil dari paket tetap dihormati", true, 3, 3},
		{"0 = ikut paket", true, 0, gratis.ChecksPerMonth},
		{"toko biasa mengabaikan batas demo", false, 20, gratis.ChecksPerMonth},
	} {
		if got := ChecksLimit(gratis, tc.demo, tc.demoLimit); got != tc.want {
			t.Errorf("%s: ChecksLimit = %d, want %d", tc.name, got, tc.want)
		}
	}
}
