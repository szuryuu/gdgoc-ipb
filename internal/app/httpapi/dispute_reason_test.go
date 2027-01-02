package httpapi

import "testing"

func TestDisputeReasonSpeaksForTheSeller(t *testing.T) {
	analysis := []byte(`{"verdict":{"text":"Bukti dari sisimu kuat."},"findings":[
		{"at":"00:14","video":"seller","text":"Tutup ikut dikemas."},
		{"at":"00:20","video":"seller","text":"Tidak dicentang"},
		{"at":"00:03","video":"buyer","text":"Botol tanpa tutup."}]}`)
	got := disputeReason(analysis, []disputeFrameReq{{At: "00:14", Source: "seller"}, {At: "00:03", Source: "buyer"}})
	if want := "Penjual mengajukan banding berdasarkan video packing. Tutup ikut dikemas."; got != want {
		t.Fatalf("alasan %q, mau %q", got, want)
	}
	if got := disputeReason(analysis, []disputeFrameReq{{At: "00:03", Source: "buyer"}}); got != "Penjual mengajukan banding berdasarkan temuan yang terlampir." {
		t.Fatalf("alasan tanpa packing %q", got)
	}
}
