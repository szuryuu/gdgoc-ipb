package media_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"saksiretur/internal/app/media"
)

// framePNG membuat gambar uji sintetis (tanpa data pribadi).
func framePNG(size int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func pack(t *testing.T) media.DisputePack {
	t.Helper()
	return media.DisputePack{
		CaseID:   "R-01",
		ItemName: "Botol minum 1 L + tutup",
		OrderSN:  "261209HC4P7R1D",
		Claim:    "Pembeli bilang tutup botolnya tidak ada",
		Findings: []media.DisputeFrame{
			{At: "0:14", Source: "seller", Text: "Di video packing detik 0:14 tutupnya ikut dikemas",
				Src: "Video packing detik 0:14", Image: framePNG(64, color.RGBA{0x8a, 0x8a, 0x8a, 0xff})},
			{At: "0:03", Source: "buyer", Text: "Video unboxing pembeli hanya menampilkan botol",
				Src: "Video unboxing pembeli detik 0:03", Image: framePNG(32, color.RGBA{0x2a, 0x2a, 0x2a, 0xff})},
		},
		Reason:    "Video packing memperlihatkan tutup botol ikut masuk ke kardus yang sama.",
		Code:      "3F9A2C71",
		CreatedAt: time.Date(2026, 12, 13, 8, 5, 0, 0, time.UTC),
	}
}

// Input yang sama menghasilkan byte PDF yang sama persis (hash stabil), dan isinya di bawah 5 MB.
func TestProofPackDeterministic(t *testing.T) {
	in := pack(t)
	a, err := media.BuildDisputePack(in)
	if err != nil {
		t.Fatalf("bangun paket: %v", err)
	}
	b, err := media.BuildDisputePack(in)
	if err != nil {
		t.Fatalf("bangun paket kedua: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("PDF tidak deterministik: dua kali build menghasilkan byte berbeda")
	}
	if !bytes.HasPrefix(a, []byte("%PDF")) {
		t.Fatal("hasil bukan PDF")
	}
	if len(a) > 5<<20 {
		t.Fatalf("ukuran %d byte melewati batas 5 MB", len(a))
	}
	if len(a) < 1000 {
		t.Fatalf("ukuran %d byte terlalu kecil untuk PDF berisi teks dan gambar", len(a))
	}
}

// Setiap perubahan isi yang di-hash harus mengubah byte PDF: daftar frame, gambar, alasan, kode, tanggal.
func TestProofPackContentSensitive(t *testing.T) {
	base := pack(t)
	ref, err := media.BuildDisputePack(base)
	if err != nil {
		t.Fatal(err)
	}
	mutate := []struct {
		name string
		fn   func(*media.DisputePack)
	}{
		{"daftar frame", func(p *media.DisputePack) { p.Findings = p.Findings[1:] }},
		{"gambar frame", func(p *media.DisputePack) { p.Findings[0].Image = framePNG(64, color.RGBA{0xff, 0, 0, 0xff}) }},
		{"alasan", func(p *media.DisputePack) { p.Reason = "alasan lain" }},
		{"kode", func(p *media.DisputePack) { p.Code = "00000000" }},
		{"tanggal", func(p *media.DisputePack) { p.CreatedAt = p.CreatedAt.Add(time.Minute) }},
	}
	for _, m := range mutate {
		p := base
		m.fn(&p)
		got, err := media.BuildDisputePack(p)
		if err != nil {
			t.Fatalf("%s: %v", m.name, err)
		}
		if bytes.Equal(got, ref) {
			t.Errorf("%s: PDF tidak berubah saat isi berubah", m.name)
		}
	}
}

// PNG di-encode ulang ke JPEG: aliran JPEG tidak boleh memuat magic PNG.
func TestProofPackReencodesImagesToJPEG(t *testing.T) {
	in := pack(t)
	in.Findings[0].Image = framePNG(120, color.RGBA{0x11, 0x22, 0x33, 0xff})
	out, err := media.BuildDisputePack(in)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("\x89PNG")) {
		t.Error("isi PNG asli masih tersimpan; semua gambar harus jadi JPEG")
	}
	if !bytes.Contains(out, []byte("JPEG")) && !bytes.Contains(out, []byte("DCTDecode")) {
		t.Error("tidak ada aliran JPEG di PDF")
	}
}

// Gambar yang tidak bisa didekode tidak boleh menggagalkan dokumen: temuan tetap tampil sebagai teks.
func TestProofPackUndecodableImageSkipped(t *testing.T) {
	in := pack(t)
	in.Findings[0].Image = []byte("<svg>") // bukan gambar raster
	out, err := media.BuildDisputePack(in)
	if err != nil {
		t.Fatalf("gambar tidak dikenal harus dilewati, bukan gagal: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("PDF kosong")
	}
}
