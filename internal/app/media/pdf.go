// Pembuat PDF paket bukti banding (gerbang G2).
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

	const (
		marginX = 48.0
		marginY = 48.0
		thumbW  = 152.0
		thumbH  = 106.0
		gap     = 16.0
	)
	pageW, pageH := gopdf.PageSizeA4.W, gopdf.PageSizeA4.H
	width := pageW - 2*marginX
	y := marginY
	newPage := func() {
		pdf.AddPageWithOption(gopdf.PageOption{PageSize: gopdf.PageSizeA4})
		y = marginY
	}
	ensure := func(need float64) {
		if y+need > pageH-marginY {
			newPage()
		}
	}
	// Every element gets an explicit position: gopdf resets x after a line break and draws
	// images at the page origin unless told otherwise.
	split := func(text string, size, w float64) ([]string, error) {
		if err := pdf.SetFont("jakarta", "", size); err != nil {
			return nil, err
		}
		text = strings.Join(strings.Fields(sanitizeASCII(text)), " ")
		if text == "" {
			return nil, nil
		}
		return pdf.SplitTextWithWordWrap(text, w)
	}
	lineAt := func(text string, x, top, size, lead, w float64, muted bool) error {
		if err := pdf.SetFont("jakarta", "", size); err != nil {
			return err
		}
		if muted {
			pdf.SetTextColor(0x6b, 0x67, 0x5e)
		} else {
			pdf.SetTextColor(0x1c, 0x1b, 0x18)
		}
		pdf.SetXY(x, top)
		return pdf.CellWithOption(&gopdf.Rect{W: w, H: lead}, text, gopdf.CellOption{Align: gopdf.Left | gopdf.Middle})
	}
	paragraph := func(text string, size, lead float64, muted bool) error {
		lines, err := split(text, size, width)
		if err != nil {
			return err
		}
		for _, line := range lines {
			ensure(lead)
			if err := lineAt(line, marginX, y, size, lead, width, muted); err != nil {
				return err
			}
			y += lead
		}
		return nil
	}
	rule := func() {
		pdf.SetStrokeColor(0xe3, 0xdf, 0xd6)
		pdf.SetLineWidth(0.75)
		pdf.Line(marginX, y, marginX+width, y)
	}
	section := func(title string, need float64) error {
		y += 18
		ensure(24 + need)
		if err := lineAt(title, marginX, y, 13, 18, width, false); err != nil {
			return err
		}
		y += 24
		return nil
	}

	newPage()
	if err := lineAt("Paket Bukti Banding", marginX, y, 22, 28, width, false); err != nil {
		return nil, err
	}
	y += 38
	const labelW = 104.0
	for _, row := range [][2]string{
		{"Kasus", in.CaseID},
		{"Barang", in.ItemName},
		{"Nomor pesanan", in.OrderSN},
		{"Klaim pembeli", strings.TrimPrefix(in.Claim, "Pembeli bilang ")},
		{"Disusun", formatID(in.CreatedAt)},
	} {
		lines, err := split(row[1], 10, width-labelW)
		if err != nil {
			return nil, err
		}
		for i, line := range lines {
			ensure(15)
			if i == 0 {
				if err := lineAt(row[0], marginX, y, 10, 15, labelW, true); err != nil {
					return nil, err
				}
			}
			if err := lineAt(line, marginX+labelW, y, 10, 15, width-labelW, false); err != nil {
				return nil, err
			}
			y += 15
		}
		y += 3
	}

	// One row per confirmed moment: frame on the left, sentence on the right.
	if err := section("Temuan yang diperiksa penjual", thumbH); err != nil {
		return nil, err
	}
	for i, f := range findings {
		var holder gopdf.ImageHolder
		var imgW, imgH float64
		if len(f.Image) > 0 {
			if jpg, err := reencodeJPEG(f.Image, 640); err == nil {
				if w, h := imageSize(jpg); w > 0 && h > 0 {
					if holder, err = gopdf.ImageHolderByBytes(jpg); err != nil {
						return nil, err
					}
					scale := min(thumbW/w, thumbH/h)
					imgW, imgH = w*scale, h*scale
				}
			}
		}
		textX, textW := marginX, width
		if holder != nil {
			textX, textW = marginX+thumbW+gap, width-thumbW-gap
		}
		lines, err := split(f.Text, 11, textW)
		if err != nil {
			return nil, err
		}
		height := max(imgH, 18+16*float64(len(lines)))
		ensure(height + 20)
		rule()
		y += 10
		if holder != nil {
			if err := pdf.ImageByHolder(holder, marginX+(thumbW-imgW)/2, y, &gopdf.Rect{W: imgW, H: imgH}); err != nil {
				return nil, err
			}
		}
		source := "Video unboxing pembeli"
		if f.Source == "seller" {
			source = "Video packing penjual"
		}
		if f.At != "" {
			source += ", detik " + sanitizeASCII(f.At)
		}
		if err := lineAt(fmt.Sprintf("%d. %s", i+1, source), textX, y, 9, 14, textW, true); err != nil {
			return nil, err
		}
		for k, line := range lines {
			if err := lineAt(line, textX, y+18+16*float64(k), 11, 16, textW, false); err != nil {
				return nil, err
			}
		}
		y += height + 10
	}
	rule()

	if err := section("Alasan banding", 32); err != nil {
		return nil, err
	}
	if err := paragraph(in.Reason, 11, 16, false); err != nil {
		return nil, err
	}

	if err := section("Kode persetujuan", 60); err != nil {
		return nil, err
	}
	if err := lineAt(sanitizeASCII(in.Code), marginX, y, 16, 20, width, false); err != nil {
		return nil, err
	}
	y += 30
	if err := paragraph("Dokumen ini disusun dari temuan yang sudah diperiksa dan disetujui penjual. Kode di atas mengikat isi dokumen ini dengan persetujuannya.", 9, 13, true); err != nil {
		return nil, err
	}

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

// formatID memformat waktu dalam bahasa Indonesia (WIB); deterministik dari input.
func formatID(t time.Time) string {
	months := []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	u := t.In(time.FixedZone("WIB", 7*3600))
	return fmt.Sprintf("%d %s %d, %02d.%02d WIB", u.Day(), months[u.Month()-1], u.Year(), u.Hour(), u.Minute())
}
