// Pembuat PDF paket bukti banding (PRD FR-12, gerbang G2).
//
// Aturan determinisme: input yang sama menghasilkan byte PDF yang sama persis, supaya hash berkasnya
// stabil dan bisa ikut di-hash ke payload_hash persetujuan. Caranya:
//   - satu-satunya font yang dipakai di-embed dari berkas TTF yang dikompilasi ke biner (go:embed),
//     dengan subset glyph sesuai teks (tidak ada ketergantungan font sistem);
//   - semua gambar di-encode ulang ke JPEG dengan parameter tetap;
//   - tidak ada stempel waktu dari library: tanggal hanya muncul sebagai teks isi dari parameter.
package media

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/jpeg"
	"strings"
	"time"

	"github.com/signintech/gopdf"
)

//go:embed fonts/PlusJakartaSans.ttf
var jakartaTTF []byte

// maxProofPack membatasi ukuran PDF paket bukti (dokumen ini berisi gambar, bukan video).
const maxProofPack = 5 << 20

// DisputeFrame adalah satu temuan yang dikonfirmasi seller dan masuk ke PDF.
type DisputeFrame struct {
	At     string // detik, mis. "0:14"
	Source string // "seller" (video packing) atau "buyer" (video unboxing pembeli)
	Text   string // kalimat temuan
	Src    string // keterangan sumber aslinya, mis. "Video packing detik 0:14"
	Image  []byte // gambar frame apa pun formatnya; di-encode ulang ke JPEG. nil = tanpa gambar.
}

// DisputePack adalah seluruh isi paket bukti. Semua string dipakai apa adanya.
type DisputePack struct {
	CaseID    string
	ItemName  string
	OrderSN   string
	Claim     string // "Pembeli bilang ..."
	Findings  []DisputeFrame
	Reason    string // alasan banding dalam kalimat biasa
	Code      string // kode persetujuan 8 karakter (boleh placeholder saat membangun hash)
	CreatedAt time.Time
}

// BuildDisputePack menyusun PDF paket bukti. Deterministik untuk input yang sama.
func BuildDisputePack(in DisputePack) ([]byte, error) {
	// Urutan temuan ikut di-hash; urutkan supaya input yang sama selalu identik terlepas urutan panggil.
	findings := append([]DisputeFrame(nil), in.Findings...)

	pdf := gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	if err := pdf.AddTTFFontData("jakarta", jakartaTTF); err != nil {
		return nil, fmt.Errorf("font PDF: %w", err)
	}

	const marginX = 48.0
	width := gopdf.PageSizeA4.W - 2*marginX
	maxY := gopdf.PageSizeA4.H - 56
	const (
		leadText = 16.0
		leadLine = 13.0
	)
	ensure := func(need float64) {
		if pdf.GetY()+need > maxY {
			pdf.AddPageWithOption(gopdf.PageOption{PageSize: gopdf.PageSizeA4})
			pdf.SetX(marginX)
			pdf.SetY(48)
		}
	}
	setFont := func(size float64) {
		_ = pdf.SetFont("jakarta", "", size)
		pdf.SetTextColor(0x1c, 0x1b, 0x18)
	}
	// paragraph: teks yang membungkus baris; kembali ke kolom kiri setelahnya.
	paragraph := func(text string, size, lead, after float64) error {
		setFont(size)
		lines, err := pdf.SplitTextWithWordWrap(sanitizeASCII(text), width)
		if err != nil {
			return err
		}
		for _, line := range lines {
			ensure(lead)
			if err := pdf.CellWithOption(&gopdf.Rect{W: width, H: lead}, line, gopdf.CellOption{Align: gopdf.Left | gopdf.Middle}); err != nil {
				return err
			}
			pdf.Br(lead)
		}
		pdf.Br(after)
		return nil
	}
	section := func(title string) error {
		setFont(12)
		pdf.SetTextColor(0x6b, 0x67, 0x5e)
		ensure(leadLine + 8)
		if err := pdf.CellWithOption(&gopdf.Rect{W: width, H: leadLine}, title, gopdf.CellOption{Align: gopdf.Left | gopdf.Middle}); err != nil {
			return err
		}
		pdf.Br(leadLine + 4)
		setFont(11)
		return nil
	}

	pdf.AddPageWithOption(gopdf.PageOption{PageSize: gopdf.PageSizeA4})
	pdf.SetX(marginX)
	pdf.SetY(48)

	// Kepala dokumen.
	setFont(20)
	if err := pdf.CellWithOption(&gopdf.Rect{W: width, H: 24}, "Paket Bukti Banding", gopdf.CellOption{Align: gopdf.Left | gopdf.Middle}); err != nil {
		return nil, err
	}
	pdf.Br(28)
	setFont(10)
	pdf.SetTextColor(0x6b, 0x67, 0x5e)
	for _, line := range []string{
		"Kasus " + sanitizeASCII(in.CaseID) + " - " + sanitizeASCII(in.ItemName),
		"Nomor pesanan " + sanitizeASCII(in.OrderSN),
		"Klaim pembeli: " + sanitizeASCII(in.Claim),
		"Disusun pada " + formatID(in.CreatedAt),
	} {
		ensure(leadLine)
		if err := pdf.CellWithOption(&gopdf.Rect{W: width, H: leadLine}, line, gopdf.CellOption{Align: gopdf.Left | gopdf.Middle}); err != nil {
			return nil, err
		}
		pdf.Br(leadLine + 2)
	}
	pdf.Br(6)

	// Daftar temuan yang dikonfirmasi.
	if err := section("Temuan yang dikonfirmasi seller"); err != nil {
		return nil, err
	}
	for i, f := range findings {
		head := fmt.Sprintf("%d. %s", i+1, f.Text)
		src := f.Src
		if f.At != "" {
			src += " - detik " + f.At
		}
		if f.Source == "seller" {
			src += " (video packing seller)"
		} else {
			src += " (video unboxing pembeli)"
		}
		if err := paragraph(head, 11, leadText, 0); err != nil {
			return nil, err
		}
		setFont(9)
		pdf.SetTextColor(0x6b, 0x67, 0x5e)
		ensure(leadLine)
		if err := pdf.CellWithOption(&gopdf.Rect{W: width, H: leadLine}, "Sumber: "+sanitizeASCII(src), gopdf.CellOption{Align: gopdf.Left | gopdf.Middle}); err != nil {
			return nil, err
		}
		pdf.Br(leadLine + 2)
		pdf.SetTextColor(0x1c, 0x1b, 0x18)
		if len(f.Image) > 0 {
			jpg, err := reencodeJPEG(f.Image, 480)
			if err == nil {
				w, h := imageSize(jpg)
				maxW, maxH := 300.0, 200.0
				scale := 1.0
				if w > maxW || h > maxH {
					scale = min(maxW/w, maxH/h)
				}
				ensure(h*scale + 10)
				holder, err := gopdf.ImageHolderByBytes(jpg)
				if err == nil {
					if err := pdf.ImageByHolderWithOptions(holder, gopdf.ImageOptions{Rect: &gopdf.Rect{W: w * scale, H: h * scale}}); err != nil {
						return nil, err
					}
					pdf.Br(h*scale + 6)
				}
			}
		}
		pdf.Br(4)
	}

	// Alasan banding.
	if err := section("Alasan banding"); err != nil {
		return nil, err
	}
	if err := paragraph(in.Reason, 11, leadText, 4); err != nil {
		return nil, err
	}

	// Kode persetujuan dan penutup.
	if err := section("Kode persetujuan"); err != nil {
		return nil, err
	}
	setFont(16)
	ensure(20)
	if err := pdf.CellWithOption(&gopdf.Rect{W: width, H: 20}, sanitizeASCII(in.Code), gopdf.CellOption{Align: gopdf.Left | gopdf.Middle}); err != nil {
		return nil, err
	}
	pdf.Br(26)
	_ = paragraph("Dokumen ini disusun dari temuan yang sudah kamu periksa dan setujui. Yang dikirim ke marketplace sama persis dengan isi dokumen ini.", 9, 12, 0)

	out, err := pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, err
	}
	if len(out) > maxProofPack {
		return nil, fmt.Errorf("paket bukti %d byte, melewati batas %d", len(out), maxProofPack)
	}
	return out, nil
}

// imageSize membaca lebar dan tinggi JPEG yang baru di-encode.
func imageSize(jpg []byte) (w, h float64) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(jpg))
	if err != nil {
		return 0, 0
	}
	return float64(cfg.Width), float64(cfg.Height)
}

// reencodeJPEG meng-encode ulang gambar apa pun (PNG/JPEG/GIF yang dikenal image.Decode) ke JPEG,
// diperkecil sampai maksimal maxW lebar. SVG dan format lain tidak bisa didekode: dikembalikan apa
// adanya (sumbernya tetap disebut sebagai teks di daftar temuan).
func reencodeJPEG(data []byte, maxW int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxW && w > 0 {
		h = h * maxW / w
		w = maxW
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// Gambar diperkecil dengan nearest neighbour yang cukup untuk frame bukti; tanpa
	// ketergantungan x/image/draw demi determinisme lintas versi.
	scaleX := float64(b.Dx()) / float64(w)
	scaleY := float64(b.Dy()) / float64(h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, src.At(b.Min.X+int(float64(x)*scaleX), b.Min.Y+int(float64(y)*scaleY)))
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// sanitizeASCII memastikan isi PDF hanya memuat glyph yang ada di subset font Latin:
// teks seller berbahasa Indonesia memakai alfabet Latin; tanda baca khusus dialihkan.
func sanitizeASCII(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 128:
			b.WriteRune(r)
		case r == '\u2013' || r == '\u2014' || r == '\u2212': // en/em dash, minus
			b.WriteByte('-')
		case r == '\u2018' || r == '\u2019' || r == '\u201c' || r == '\u201d': // tanda kutip
			b.WriteByte('\'')
		case r == '\u00a0':
			b.WriteByte(' ')
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

// formatID memformat waktu dalam bahasa Indonesia tanpa nama hari; deterministik dari input.
func formatID(t time.Time) string {
	months := []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	u := t.UTC()
	return fmt.Sprintf("%d %s %d, %02d.%02d UTC", u.Day(), months[u.Month()-1], u.Year(), u.Hour(), u.Minute())
}
