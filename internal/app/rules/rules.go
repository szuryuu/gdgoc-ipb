// Package rules berisi tabel saran dan hitungan kerugian (docs/RULES.md); angka dihitung kode, bukan LLM.
// Model hanya mengamati bukti dan menulis penjelasan — keputusan di sini.
package rules

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Versi aturan ikut dalam hash cache: perubahan tabel berarti analisis lama tidak dipakai lagi.
const Version = "rules-v6"

const (
	PartialRate = 0.30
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
type VideoItem struct {
	Nama     string `json:"nama"`
	Terlihat string `json:"terlihat"`
	Detik    string `json:"detik"`
	Kondisi  string `json:"kondisi"`
}

const (
	VideoAnswerYes        = "ya"
	VideoAnswerNo         = "tidak"
	VideoAnswerNotVisible = "tidak terlihat"
)

// VideoAnswer is one checklist answer. Side is deliberately absent: agent code maps
// these answers to findings so the model cannot choose which party an observation favors.
type VideoAnswer struct {
	Jawaban string `json:"jawaban"`
	Detik   string `json:"detik"`
	Temuan  string `json:"temuan"`
}

type VideoToolAnswer struct {
	Jawaban      string `json:"jawaban"`
	Detik        string `json:"detik"`
	MenyentuhIsi string `json:"menyentuh_isi"`
	Temuan       string `json:"temuan"`
}

type PackingChecklist struct {
	BarangTerlihatSebelumDimasukkan VideoAnswer `json:"barang_terlihat_sebelum_dimasukkan"`
	KondisiUtuh                     VideoAnswer `json:"kondisi_utuh"`
	SatuRekamanTanpaPotongan        VideoAnswer `json:"satu_rekaman_tanpa_potongan"`
	KardusTersegelAkhir             VideoAnswer `json:"kardus_tersegel_akhir"`
}

type UnboxingChecklist struct {
	KardusTersegelAwal VideoAnswer     `json:"kardus_tersegel_awal"`
	AlatPembuka        VideoToolAnswer `json:"alat_pembuka"`
	KerusakanPertama   VideoAnswer     `json:"kerusakan_pertama"`
	KerusakanSejalur   VideoAnswer     `json:"kerusakan_sejalur"`
}

type VideoChecklistAnswer struct {
	ID      string   `json:"id"`
	Jawaban string   `json:"jawaban"`
	Detik   *float64 `json:"detik"`
}

// UnmarshalJSON keeps one malformed checklist answer from discarding findings
// that are still usable. normalizeVideoChecklist turns the malformed answer neutral.
func (a *VideoChecklistAnswer) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID      string          `json:"id"`
		Jawaban string          `json:"jawaban"`
		Detik   json.RawMessage `json:"detik"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	a.ID, a.Jawaban, a.Detik = raw.ID, raw.Jawaban, nil
	if len(raw.Detik) == 0 || string(raw.Detik) == "null" {
		return nil
	}
	var seconds float64
	if err := json.Unmarshal(raw.Detik, &seconds); err != nil {
		a.Jawaban = "__invalid__"
		return nil
	}
	a.Detik = &seconds
	return nil
}

type VideoObservation struct {
	Checklist         []VideoChecklistAnswer `json:"checklist,omitempty"`
	ChecklistValidity map[string]bool        `json:"-"`

	// Legacy fields remain readable for old cached analyses and API fixtures. New
	// observe_video responses use the checklist field above.
	Packing   *PackingChecklist  `json:"packing,omitempty"`
	Unboxing  *UnboxingChecklist `json:"unboxing,omitempty"`
	Barang    []VideoItem        `json:"barang,omitempty"`
	SegelAwal struct {
		MulaiTertutup string  `json:"video_mulai_dari_paket_tertutup"`
		Detik         *string `json:"detik_untuk_diperiksa"`
	} `json:"segel_awal,omitempty"`
	NomorLabel struct {
		Teks  *string `json:"teks"`
		Detik *string `json:"detik"`
	} `json:"nomor_di_label,omitempty"`
}

// UnmarshalJSON skips malformed checklist entries while retaining legacy video
// fields and the observation findings around them.
func (v *VideoObservation) UnmarshalJSON(data []byte) error {
	var raw struct {
		Checklist json.RawMessage    `json:"checklist"`
		Packing   *PackingChecklist  `json:"packing"`
		Unboxing  *UnboxingChecklist `json:"unboxing"`
		Barang    []VideoItem        `json:"barang"`
		SegelAwal struct {
			MulaiTertutup string  `json:"video_mulai_dari_paket_tertutup"`
			Detik         *string `json:"detik_untuk_diperiksa"`
		} `json:"segel_awal"`
		NomorLabel struct {
			Teks  *string `json:"teks"`
			Detik *string `json:"detik"`
		} `json:"nomor_di_label"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*v = VideoObservation{Packing: raw.Packing, Unboxing: raw.Unboxing, Barang: raw.Barang, SegelAwal: raw.SegelAwal, NomorLabel: raw.NomorLabel}
	if len(raw.Checklist) == 0 || string(raw.Checklist) == "null" {
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(raw.Checklist, &items) != nil {
		return nil
	}
	for _, item := range items {
		var answer VideoChecklistAnswer
		if json.Unmarshal(item, &answer) == nil {
			v.Checklist = append(v.Checklist, answer)
		}
	}
	return nil
}

// Observation is the model's observation. Confidence is deliberately not a decision input.
type Observation struct {
	Findings          []Finding         `json:"findings"`
	Confidence        float64           `json:"confidence"`
	ClaimStatus       string            `json:"claim_status"`
	MissingEvidence   string            `json:"missing_evidence,omitempty"`
	SuggestedQuestion string            `json:"suggested_question,omitempty"`
	Video             *VideoObservation `json:"video,omitempty"`
	// VotesSplit is set by the server, never by the model: repeated answers about the packing video contradicted
	// each other, or only one answer was left.
	VotesSplit bool `json:"votes_split,omitempty"`
}

// Case adalah fakta kasus yang dipakai tabel (dari detail retur, bukan dari model).
type Case struct {
	ReasonCode          string
	ItemPrice           int64
	Qty                 int
	VideoAvailable      bool
	BuyerVideoAvailable bool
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
		if f.Side == side && isEvidenceSource(f.Source) && clarityRank[f.Clarity] > clarityRank[best] {
			best = f.Clarity
		}
	}
	if best == "" {
		return "none"
	}
	return best
}

func isEvidenceSource(source string) bool {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "", "return_detail", "order_detail", "detail pesanan", "data retur", "data pesanan":
		return false
	default:
		return true
	}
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

// FormatRupiah formats an integer amount using Indonesian thousands separators.
func FormatRupiah(n int64) string {
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign = "-"
		digits = digits[1:]
	}
	grouped := make([]byte, 0, len(digits)+len(digits)/3)
	for i := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped = append(grouped, '.')
		}
		grouped = append(grouped, digits[i])
	}
	return sign + "Rp" + string(grouped)
}

// Evaluate menjalankan tabel docs/RULES.md: baris pertama yang cocok menang.
func Evaluate(o Observation, c Case) Decision {
	if len(o.Findings) == 0 {
		return Decision{Failed: true}
	}
	buyer, seller := strength(o.Findings, "buyer"), strength(o.Findings, "seller")
	// Whether an item is missing or different is not part of the video checklist, so the model's verdict on
	// the buyer's own claim counts as buyer evidence here.
	if (c.ReasonCode == "MISSING_ITEM" || c.ReasonCode == "WRONG_ITEM") && c.BuyerVideoAvailable && o.ClaimStatus == "supported" {
		buyer = "high"
	}
	strongBuyer, strongSeller := buyer == "high", seller == "high"

	partial := func() int64 {
		if c.Qty > 1 && c.ReasonCode == "MISSING_ITEM" {
			if n := c.ItemPrice / int64(c.Qty); n > 0 {
				return n
			}
		}
		return int64(float64(c.ItemPrice)*PartialRate + 0.5)
	}

	videoShows := func(condition string) bool {
		if o.Video == nil {
			return false
		}
		for _, item := range o.Video.Barang {
			if item.Terlihat == "ya" && item.Kondisi == condition {
				return true
			}
		}
		return false
	}
	var option, confidence string
	switch {
	case c.ReasonCode == "MISSING_ITEM" && strongSeller && c.VideoAvailable: // R2: video packing wajib; sebelum R14 supaya video pembeli tidak melemahkannya
		option, confidence = optDispute, "high"
		if strongBuyer { // both sides have strong evidence: still worth a dispute, but not a sure one
			confidence = "medium"
		}
	case c.ReasonCode == "MISSING_ITEM" && c.BuyerVideoAvailable && videoShows("baik"): // R14
		option, confidence = optDispute, "low"
	case c.ReasonCode == "ITEM_DAMAGED" && c.BuyerVideoAvailable && !c.VideoAvailable && videoShows("rusak"): // R15
		option, confidence = optAccept, "low"
	case c.ReasonCode == "ITEM_DAMAGED" && strongBuyer: // R1
		option, confidence = optAccept, confFor(strongSeller)
	case c.ReasonCode == "ITEM_DAMAGED" && strongSeller: // R16
		option, confidence = optDispute, "medium"
	case c.ReasonCode == "WRONG_ITEM" && strongSeller && c.VideoAvailable: // R17
		option, confidence = optDispute, "medium"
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

	// R18: repeated answers about the packing video contradicted each other, or only one answer was left. The majority still decides the option. A dispute is the costliest wrong suggestion and the seller sees
	// no difference between medium and high, so a split dispute is not suggested at all (low); any other high
	// suggestion is only capped at medium.
	if o.VotesSplit && option == optDispute {
		confidence = "low"
	} else if o.VotesSplit && confidence == "high" {
		confidence = "medium"
	}

	amount := partial()
	title := map[string]string{optAccept: labelAccept, optPartial: labelPartial, optDispute: labelDispute}[option]
	// Banding hanya ditawarkan bila ada temuan yang mendukungnya (docs/RULES.md): bukti seller kuat
	// (R2, R5) atau video unboxing pembeli memperlihatkan barang yang diklaim hilang (R14).
	disputeSupported := strongSeller ||
		(c.ReasonCode == "MISSING_ITEM" && c.BuyerVideoAvailable && videoShows("baik"))
	options := []Option{
		{
			Key: optAccept, Title: labelAccept, Loss: c.ItemPrice,
			Evidence: "Tanpa bukti, hari ini",
			Note:     "Barang dikirim balik ke kamu, dana penuh kembali ke pembeli.",
		},
		{
			Key: optPartial, Title: "Tawarkan refund " + FormatRupiah(amount), Loss: amount,
			Evidence:      "1–2 hari kerja",
			Note:          "Pembeli tetap pegang barangnya dan dapat sebagian dana.",
			DefaultAmount: amount,
		},
	}
	if disputeSupported {
		options = append(options, Option{
			Key: optDispute, Title: labelDispute, Loss: 0,
			Evidence: "5–7 hari kerja",
			Note:     FormatRupiah(c.ItemPrice) + " kalau banding ditolak. Dananya ditahan sampai ada keputusan.",
		})
	}
	d := Decision{
		Option:     option,
		Confidence: confidence,
		Title:      title,
		Options:    options,
		Facts: []Fact{
			{Value: strengthWord(buyer), Label: "bukti pembeli"},
			{Value: strengthWord(seller), Label: "bukti kamu"},
			{Value: FormatRupiah(lossOf(option, amount, c.ItemPrice)), Label: "rugi"},
			{Value: durationOf(option), Label: "lama proses"},
		},
	}
	for i := range d.Options {
		d.Options[i].Recommended = confidence != "low" && d.Options[i].Key == option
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
