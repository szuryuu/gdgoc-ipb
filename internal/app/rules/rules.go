// Package rules berisi tabel saran dan hitungan kerugian (docs/RULES.md); angka dihitung kode, bukan LLM.
// Model hanya mengamati bukti dan menulis penjelasan — keputusan di sini.
package rules

import "fmt"

// Versi aturan ikut dalam hash cache: perubahan tabel berarti analisis lama tidak dipakai lagi.
const Version = "rules-v1"

const (
	PartialRate = 0.30
	MinConf     = 0.3 // di bawah ini pemeriksaan dianggap gagal membaca bukti
)

// Finding adalah satu temuan terstruktur dari model. Side: seller, buyer, neutral.
// Clarity: high, medium, low.
type Finding struct {
	Side    string `json:"side"`
	Text    string `json:"text"`
	Source  string `json:"source"`
	Clarity string `json:"clarity"`
}

// Observation adalah laporan pengamatan model untuk satu kasus.
type Observation struct {
	Findings   []Finding `json:"findings"`
	Confidence float64   `json:"confidence"` // 0..1, keyakinan model pada pembacaan buktinya
}

// Case adalah fakta kasus yang dipakai tabel (dari detail retur, bukan dari model).
type Case struct {
	ReasonCode     string
	ItemPrice      int64
	Qty            int
	VideoAvailable bool // false sampai slice 3b
}

type Option struct {
	Key           string `json:"key"` // accept | partial | dispute
	Title         string `json:"title"`
	Loss          int64  `json:"loss"`
	Evidence      string `json:"evidence"`
	Note          string `json:"note"`
	Recommended   bool   `json:"recommended"`
	DefaultAmount int64  `json:"default_amount,omitempty"`
}

type Fact struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Decision struct {
	Failed       bool   // pemeriksaan gagal: tidak ada saran dan tidak ada angka
	Option       string // accept | partial | dispute
	Confidence   string // high | medium | low; low = saran kuning "butuh penilaianmu"
	Title        string // judul saran (label pilihan)
	Options      []Option
	Facts        []Fact
	Comparison   struct{ Label, Tone string }
	EvidenceNote string
}

const (
	optAccept  = "accept"
	optPartial = "partial"
	optDispute = "dispute"
)

const (
	labelAccept  = "Terima retur"
	labelPartial = "Tawarkan refund sebagian"
	labelDispute = "Ajukan banding"
)

var clarityRank = map[string]int{"": 0, "low": 1, "medium": 2, "high": 3}

func strength(findings []Finding, side string) string {
	best := ""
	for _, f := range findings {
		if f.Side == side && clarityRank[f.Clarity] > clarityRank[best] {
			best = f.Clarity
		}
	}
	if best == "" {
		return "none"
	}
	return best
}

func strengthWord(s string) string {
	switch s {
	case "high":
		return "Kuat"
	case "medium":
		return "Sedang"
	case "low":
		return "Lemah"
	default:
		return "Tidak ada"
	}
}

func rp(n int64) string {
	return fmt.Sprintf("Rp%d", n)
}

// Evaluate menjalankan tabel docs/RULES.md: baris pertama yang cocok menang.
func Evaluate(o Observation, c Case) Decision {
	if o.Confidence < MinConf || len(o.Findings) == 0 {
		return Decision{Failed: true}
	}
	buyer, seller := strength(o.Findings, "buyer"), strength(o.Findings, "seller")
	strongBuyer, strongSeller := buyer == "high", seller == "high"

	partial := func() int64 {
		if c.Qty > 1 && c.ReasonCode == "MISSING_ITEM" {
			if n := c.ItemPrice / int64(c.Qty); n > 0 {
				return n
			}
		}
		return int64(float64(c.ItemPrice)*PartialRate + 0.5)
	}

	var option, confidence string
	switch {
	case c.ReasonCode == "ITEM_DAMAGED" && strongBuyer: // R1
		option, confidence = optAccept, confFor(strongSeller)
	case c.ReasonCode == "MISSING_ITEM" && strongSeller && c.VideoAvailable: // R2: video packing wajib
		option, confidence = optDispute, "high"
	case c.ReasonCode == "WRONG_SIZE" && strongSeller: // R3
		option, confidence = optAccept, "high"
	case c.ReasonCode == "WRONG_SIZE": // R4
		option, confidence = optAccept, "low"
	case c.ReasonCode == "NONRECEIPT" && strongSeller: // R5
		option, confidence = optDispute, "high"
	case c.ReasonCode == "NONRECEIPT": // R6
		option, confidence = optPartial, "low"
	case c.ReasonCode == "DIFFERENT_COLOR" && strongSeller: // R7
		option, confidence = optPartial, "medium"
	case c.ReasonCode == "DIFFERENT_COLOR": // R8
		option, confidence = optPartial, "low"
	case strongBuyer && strongSeller: // R9
		option, confidence = optPartial, "medium"
	case c.ReasonCode == "MISSING_ITEM": // R10, R11
		option, confidence = optPartial, "low"
	case strongBuyer: // R12
		option, confidence = optAccept, "low"
	default: // R13
		option, confidence = optPartial, "low"
	}

	amount := partial()
	title := map[string]string{optAccept: labelAccept, optPartial: labelPartial, optDispute: labelDispute}[option]
	d := Decision{
		Option:     option,
		Confidence: confidence,
		Title:      title,
		Options: []Option{
			{
				Key: optAccept, Title: labelAccept, Loss: c.ItemPrice,
				Evidence: "Tanpa bukti, hari ini",
				Note:     "Barang dikirim balik ke kamu, dana penuh kembali ke pembeli.",
			},
			{
				Key: optPartial, Title: fmt.Sprintf("Tawarkan refund %s", rp(amount)), Loss: amount,
				Evidence:      "1–2 hari kerja",
				Note:          "Pembeli tetap pegang barangnya dan dapat sebagian dana.",
				DefaultAmount: amount,
			},
			{
				Key: optDispute, Title: labelDispute, Loss: 0,
				Evidence: "5–7 hari kerja",
				Note:     fmt.Sprintf("%s kalau banding ditolak. Dananya ditahan sampai ada keputusan.", rp(c.ItemPrice)),
			},
		},
		Facts: []Fact{
			{Value: strengthWord(buyer), Label: "bukti pembeli"},
			{Value: strengthWord(seller), Label: "bukti kamu"},
			{Value: rp(lossOf(option, amount, c.ItemPrice)), Label: "rugi"},
			{Value: durationOf(option), Label: "lama proses"},
		},
	}
	for i := range d.Options {
		d.Options[i].Recommended = d.Options[i].Key == option
	}
	if c.VideoAvailable {
		d.Comparison = struct{ Label, Tone string }{"Sedang dicek", "pending"}
		d.EvidenceNote = ""
	} else {
		d.Comparison = struct{ Label, Tone string }{"Tidak bisa dibandingkan", "none"}
		d.EvidenceNote = "Tanpa video packing, isi paket waktu dikirim tidak bisa dibuktikan."
	}
	return d
}

func confFor(strongSeller bool) string {
	if strongSeller {
		return "high"
	}
	return "low"
}

func lossOf(option string, partial, price int64) int64 {
	switch option {
	case optAccept:
		return price
	case optPartial:
		return partial
	default:
		return 0
	}
}

func durationOf(option string) string {
	switch option {
	case optAccept:
		return "Hari ini"
	case optDispute:
		return "5–7 hari kerja"
	default:
		return "1–2 hari"
	}
}
