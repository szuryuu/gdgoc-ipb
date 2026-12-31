package agent

// Satu-satunya test yang memanggil API Gemini asli; hanya berjalan bila REQUIRE_GEMINI=1.
// Memakai GEMINI_API_KEY dan GEMINI_MODEL dari lingkungan (sama seperti aplikasi).

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"

	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
)

// polaPNG membuat gambar uji (kotak-kotak dua warna) — data sintetis, tanpa data pribadi.
func polaPNG(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if (x/16+y/16)%2 == 0 {
				img.Set(x, y, color.RGBA{0x8a, 0x8a, 0x8a, 0xff})
			} else {
				img.Set(x, y, color.RGBA{0x2a, 0x2a, 0x2a, 0xff})
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestIntegrationGeminiRealAPI(t *testing.T) {
	if os.Getenv("REQUIRE_GEMINI") != "1" {
		t.Skip("REQUIRE_GEMINI=1 untuk tes integrasi model asli")
	}
	key, model := os.Getenv("GEMINI_API_KEY"), os.Getenv("GEMINI_MODEL")
	if key == "" || model == "" {
		t.Skip("GEMINI_API_KEY/GEMINI_MODEL kosong")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	g, err := NewGemini(ctx, key)
	if err != nil {
		t.Fatalf("buat klien Gemini: %v", err)
	}

	h := newHarness(t, g)
	h.a.ModelName = model
	h.a.CallTimeout = 2 * time.Minute
	h.seedCase("R-01", "ITEM_DAMAGED", 89000, "Barang rusak saat diterima. Fotonya terlampir.",
		[]returns.EvidenceFile{{Name: "foto.png", Type: "image"}})
	h.fr.evidence["foto.png"] = polaPNG(96)

	h.run()

	c := h.getCase("R-01")
	switch c.Status {
	case "needs_decision":
		var sugg map[string]string
		if err := json.Unmarshal(c.Suggestion, &sugg); err != nil || sugg["option"] == "" {
			t.Errorf("saran tidak sah: %v %v", sugg, err)
		}
		var analysis map[string]any
		if err := json.Unmarshal(c.Analysis, &analysis); err != nil {
			t.Errorf("analysis bukan JSON: %v", err)
		}
	case "check_failed":
		if !c.CheckError.Valid || c.CheckError.String == "" {
			t.Error("check_failed tanpa check_error")
		}
	default:
		t.Fatalf("status %s: model asli tidak menyelesaikan pemeriksaan", c.Status)
	}
	row, err := store.New(h.pool).CountModelCallsToday(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if row.Calls < 1 {
		t.Error("tidak ada panggilan model tercatat")
	}
	t.Logf("model=%s panggilan=%d token_in=%d token_out=%d", model, row.Calls, row.InputTokens, row.OutputTokens)
}
