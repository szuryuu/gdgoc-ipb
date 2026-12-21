// Package platform berisi util bersama cmd/app dan cmd/mock.
package platform

import "net/url"

// ResolveMediaURL menyambungkan ref ke base: URL absolut dibiarkan apa adanya, path relatif
// dijadikan absolut terhadap base. base harus punya scheme dan host; ref kosong menghasilkan
// string kosong (tidak dikarang menjadi URL). ok=false bila base atau ref tidak bisa dipakai.
func ResolveMediaURL(base, ref string) (string, bool) {
	if ref == "" {
		return "", true
	}
	b, err := url.Parse(base)
	if err != nil || b.Scheme == "" || b.Host == "" {
		return "", false
	}
	r, err := url.Parse(ref)
	if err != nil {
		return "", false
	}
	return b.ResolveReference(r).String(), true
}
