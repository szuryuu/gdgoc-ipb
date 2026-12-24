package events

import "testing"

func TestHubCancelRemovesKeyAndStopsDelivery(t *testing.T) {
	h := NewHub()
	a, cancelA := h.Subscribe("s/R-01")
	b, cancelB := h.Subscribe("s/R-01")

	h.Publish("s/R-01", Event{Type: "trace"})
	if (<-a).Type != "trace" || (<-b).Type != "trace" {
		t.Fatal("kedua pelanggan harus menerima kejadian")
	}

	cancelA()
	cancelA() // aman dipanggil berulang
	h.Publish("s/R-01", Event{Type: "done"})
	if _, ok := <-a; ok {
		t.Fatal("pelanggan yang dibatalkan tidak boleh menerima kejadian lagi")
	}
	if (<-b).Type != "done" {
		t.Fatal("pelanggan lain tetap menerima")
	}

	cancelB()
	if len(h.subs) != 0 {
		t.Fatalf("kunci tanpa pelanggan harus dihapus, sisa %d", len(h.subs))
	}
}
