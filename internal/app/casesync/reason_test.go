package casesync

import (
	"testing"

	"saksiretur/internal/app/returns"
)

func TestTypedReasonBecomesLabel(t *testing.T) {
	m := mapReturn(returns.Return{Reason: "OTHER", TextReason: "Barang beda dari pesanan\nHP yang datang bukan pesanan saya"})
	if m.reason != "Barang beda dari pesanan" || m.title != "Pembeli bilang HP yang datang bukan pesanan saya" {
		t.Fatalf("reason=%q title=%q", m.reason, m.title)
	}
	m = mapReturn(returns.Return{Reason: "OTHER", TextReason: "Tidak cocok"})
	if m.reason != "Alasan lain" || m.title != "Pembeli bilang tidak cocok" {
		t.Fatalf("tanpa label: reason=%q title=%q", m.reason, m.title)
	}
}
