// Package events menyediakan hub langganan dalam memori untuk pembaruan langsung (SSE) per kasus.
// Penerbit menulis langkah ke Postgres dulu, lalu mengumumkan kejadiannya; pelanggan yang baru
// menyambung membaca keadaan terkini dari database lewat handler, bukan dari hub.
package events

import "sync"

// Event adalah satu kejadian untuk satu kasus. Type: "trace", "done", "failed".
type Event struct {
	Type string
	Data any
}

// Hub memetakan kunci kasus (shop_id + "/" + case_id) ke pelanggan.
type Hub struct {
	mu   sync.Mutex
	subs map[string][]chan Event
}

func NewHub() *Hub {
	return &Hub{subs: map[string][]chan Event{}}
}

// Subscribe mendaftarkan pelanggan; cancel wajib dipanggil untuk berhenti.
func (h *Hub) Subscribe(key string) (<-chan Event, func()) {
	ch := make(chan Event, 32)
	h.mu.Lock()
	h.subs[key] = append(h.subs[key], ch)
	h.mu.Unlock()
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			chs := h.subs[key]
			for i, c := range chs {
				if c == ch {
					chs = append(chs[:i], chs[i+1:]...)
					break
				}
			}
			if len(chs) == 0 {
				delete(h.subs, key) // kunci kasus selesai tidak menumpuk di map selama proses hidup
			} else {
				h.subs[key] = chs
			}
			h.mu.Unlock()
			close(ch)
		})
	}
	return ch, cancel
}

// Publish mengirim kejadian ke semua pelanggan kunci itu. Tidak memblokir: pelanggan yang lambat
// kehilangan kejadian, tapi tidak pernah macet — ia bisa membaca keadaan terkini dari database.
func (h *Hub) Publish(key string, e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ch := range h.subs[key] {
		select {
		case ch <- e:
		default:
		}
	}
}
