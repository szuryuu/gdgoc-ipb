package platform

import "testing"

func TestResolveMediaURL(t *testing.T) {
	const base = "http://mock:8081"
	for _, tc := range []struct {
		name, base, ref, want string
		ok                    bool
	}{
		{"path absolut relatif", base, "/img/a.jpg", "http://mock:8081/img/a.jpg", true},
		{"URL absolut dibiarkan", base, "http://mock:8081/img/a.jpg", "http://mock:8081/img/a.jpg", true},
		{"path relatif disambung", base, "img/a.jpg", "http://mock:8081/img/a.jpg", true},
		{"host asing tidak ditulis ulang", base, "http://169.254.169.254/latest/meta-data", "http://169.254.169.254/latest/meta-data", true},
		{"ref kosong", base, "", "", true},
		{"base tanpa scheme", "mock:8081", "/img/a.jpg", "", false},
		{"base tidak sah", "://", "/img/a.jpg", "", false},
		{"ref tidak sah", base, "http://%zz/", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ResolveMediaURL(tc.base, tc.ref)
			if ok != tc.ok || got != tc.want {
				t.Errorf("ResolveMediaURL(%q, %q) = %q, %v; want %q, %v", tc.base, tc.ref, got, ok, tc.want, tc.ok)
			}
		})
	}
}
