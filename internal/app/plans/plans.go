// Package plans adalah satu-satunya sumber konfigurasi paket dan kuota SaksiRetur.
package plans

// Feature adalah fitur yang ditampilkan di halaman harga. Capability hanya diisi
// untuk fitur yang statusnya bergantung pada kemampuan server ("Segera").
type Feature struct {
	Label      string `json:"label"`
	Capability string `json:"capability,omitempty"`
}

// Plan adalah paket yang bisa dimiliki toko. Nilai ini sengaja tidak dapat diubah
// lewat UI; perubahan paket akan datang dari billing pada slice terpisah.
type Plan struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Price          int64     `json:"price"`
	ChecksPerMonth int64     `json:"checks_per_month"`
	Stores         int       `json:"stores"`
	HistoryDays    int       `json:"history_days,omitempty"`
	HistoryMonths  int       `json:"history_months,omitempty"`
	Features       []Feature `json:"features"`
}

var catalog = []Plan{
	{
		ID: "gratis", Name: "Gratis", Price: 0, ChecksPerMonth: 10, Stores: 1, HistoryDays: 30,
		Features: []Feature{
			{Label: "1 toko"},
			{Label: "Cek foto dan video bukti, lengkap dengan detiknya"},
			{Label: "Tiga pilihan dengan rugi dalam rupiah"},
			{Label: "Tidak ada yang dikirim sebelum kamu setuju"},
			{Label: "Riwayat keputusan 30 hari"},
		},
	},
	{
		ID: "toko", Name: "Toko", Price: 49000, ChecksPerMonth: 50, Stores: 1, HistoryMonths: 12,
		Features: []Feature{
			{Label: "Semua yang ada di Gratis"},
			{Label: "Paket bukti PDF untuk banding"},
			{Label: "Riwayat keputusan 12 bulan"},
			{Label: "Pengingat tenggat lewat Telegram", Capability: "telegram"},
		},
	},
	{
		ID: "tumbuh", Name: "Tumbuh", Price: 149000, ChecksPerMonth: 250, Stores: 3, HistoryMonths: 12,
		Features: []Feature{
			{Label: "Semua yang ada di Toko"},
			{Label: "Sampai 3 toko", Capability: "multi_store"},
			{Label: "Rekam video packing dari HP", Capability: "mobile_recording"},
		},
	},
}

// ChecksLimit adalah kuota pemeriksaan per bulan sebuah toko. Toko demo memakai demoLimit
// (DEMO_CHECKS_PER_MONTH) bila > 0; selain itu kuota mengikuti paket.
func ChecksLimit(p Plan, demo bool, demoLimit int) int64 {
	if demo && demoLimit > 0 {
		return int64(demoLimit)
	}
	return p.ChecksPerMonth
}

// All mengembalikan katalog paket dalam urutan tampilan halaman harga.
func All() []Plan {
	out := make([]Plan, len(catalog))
	copy(out, catalog)
	return out
}

// Get mengembalikan paket berdasarkan ID; toko lama/baru selalu jatuh ke Gratis.
func Get(id string) Plan {
	for _, p := range catalog {
		if p.ID == id {
			return p
		}
	}
	return catalog[0]
}
