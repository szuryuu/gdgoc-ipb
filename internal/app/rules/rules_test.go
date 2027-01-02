package rules

import "testing"

// Satu test per baris tabel docs/RULES.md (R1..R13) plus aturan sebelum tabel.
func finding(side, clarity string) Finding {
	return Finding{Side: side, Text: "t", Source: "s", Clarity: clarity}
}

func obs(conf float64, fs ...Finding) Observation {
	return Observation{Findings: fs, Confidence: conf}
}

func assertDecision(t *testing.T, name string, d Decision, wantOption, wantConf string) {
	t.Helper()
	if d.Failed {
		t.Fatalf("%s: pemeriksaan seharusnya tidak gagal", name)
	}
	if d.Option != wantOption {
		t.Errorf("%s: saran %s, mau %s", name, d.Option, wantOption)
	}
	if d.Confidence != wantConf {
		t.Errorf("%s: keyakinan %s, mau %s", name, d.Confidence, wantConf)
	}
	if got := len(d.Options); got < 2 || got > 3 {
		t.Fatalf("%s: %d pilihan, mau 2 atau 3", name, got)
	}
	rec := 0
	for _, o := range d.Options {
		if o.Recommended {
			rec++
		}
	}
	wantRecommended := 1
	if wantConf == "low" {
		wantRecommended = 0
	}
	if rec != wantRecommended {
		t.Errorf("%s: %d pilihan direkomendasikan, mau %d", name, rec, wantRecommended)
	}
}

func TestModelConfidenceDoesNotDecide(t *testing.T) {
	d := Evaluate(obs(0.0, finding("buyer", "high")), Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 100, Qty: 1})
	if d.Failed || d.Option != "accept" {
		t.Fatal("angka keyakinan model tidak boleh menentukan keputusan Go")
	}
}

func TestNoFindingsFails(t *testing.T) {
	d := Evaluate(obs(0.9), Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 100, Qty: 1})
	if !d.Failed {
		t.Fatal("temuan kosong harus gagal")
	}
}

func TestMetadataDoesNotStrengthenEvidence(t *testing.T) {
	d := Evaluate(obs(0.9, Finding{Side: "buyer", Text: "retur diterima", Source: "return_detail", Clarity: "high"}),
		Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 1000, Qty: 1})
	if d.Confidence != "low" || d.Facts[0].Value != "Tidak ada" {
		t.Fatalf("metadata menjadi bukti: confidence=%q facts=%+v", d.Confidence, d.Facts)
	}
}

func TestLowConfidenceHasNoRecommendation(t *testing.T) {
	d := Evaluate(obs(0.9, finding("buyer", "high")), Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 1000, Qty: 1})
	for _, option := range d.Options {
		if option.Recommended {
			t.Fatalf("pilihan keyakinan rendah masih disarankan: %+v", option)
		}
	}
}

// R1: ITEM_DAMAGED + buyer kuat -> terima; keyakinan tinggi kalau seller juga kuat, rendah kalau tidak.
func TestR1DamagedBuyerStrong(t *testing.T) {
	d := Evaluate(obs(0.9, finding("buyer", "high")), Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R1 tanpa seller", d, "accept", "low")
	d = Evaluate(obs(0.9, finding("buyer", "high"), finding("seller", "high")),
		Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 1000, Qty: 1, VideoAvailable: true})
	assertDecision(t, "R1 dengan seller", d, "accept", "high")
}

// R2: MISSING_ITEM + seller kuat -> banding.
func TestFormatRupiah(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   int64
		want string
	}{
		{"empat puluh empat ribu tujuh ratus", 44700, "Rp44.700"},
		{"satu juta lima ratus ribu", 1500000, "Rp1.500.000"},
		{"nol", 0, "Rp0"},
		{"negatif", -44700, "-Rp44.700"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatRupiah(tc.in); got != tc.want {
				t.Fatalf("FormatRupiah(%d) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestR2MissingItemSellerStrong(t *testing.T) {
	// R2 hanya aktif bila video packing tersedia: tanpa video, banding MISSING_ITEM tidak ada bukti.
	d := Evaluate(obs(0.9, finding("seller", "high")), Case{ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R2 tanpa video -> jatuh ke R11", d, "partial", "low")
	d = Evaluate(obs(0.9, finding("seller", "high")), Case{ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1, VideoAvailable: true})
	assertDecision(t, "R2 dengan video", d, "dispute", "high")
}

// R3/R4: WRONG_SIZE -> terima.
func TestR3R4WrongSize(t *testing.T) {
	d := Evaluate(obs(0.9, finding("seller", "high")), Case{ReasonCode: "WRONG_SIZE", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R3", d, "accept", "high")
	d = Evaluate(obs(0.9, finding("buyer", "medium")), Case{ReasonCode: "WRONG_SIZE", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R4", d, "accept", "low")
}

// R5/R6: NONRECEIPT.
func TestR5R6NonReceipt(t *testing.T) {
	d := Evaluate(obs(0.9, finding("seller", "high")), Case{ReasonCode: "NONRECEIPT", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R5", d, "dispute", "high")
	d = Evaluate(obs(0.9, finding("buyer", "low")), Case{ReasonCode: "NONRECEIPT", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R6", d, "partial", "low")
}

// R7/R8: DIFFERENT_COLOR.
func TestR7R8DifferentColor(t *testing.T) {
	d := Evaluate(obs(0.9, finding("seller", "high")), Case{ReasonCode: "DIFFERENT_COLOR", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R7", d, "partial", "medium")
	d = Evaluate(obs(0.9, finding("buyer", "high")), Case{ReasonCode: "DIFFERENT_COLOR", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R8", d, "partial", "low")
}

// R9: kedua pihak kuat dan bertentangan -> refund sebagian, medium.
func TestR9BothStrong(t *testing.T) {
	d := Evaluate(obs(0.9, finding("buyer", "high"), finding("seller", "high")),
		Case{ReasonCode: "OTHER", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R9", d, "partial", "medium")
}

// R10: MISSING_ITEM + qty > 1 -> refund seharga 1 unit.
func TestR10MissingItemPerUnit(t *testing.T) {
	d := Evaluate(obs(0.9, finding("buyer", "medium")), Case{ReasonCode: "MISSING_ITEM", ItemPrice: 96000, Qty: 6})
	assertDecision(t, "R10", d, "partial", "low")
	want := int64(16000)
	if d.Options[1].DefaultAmount != want {
		t.Errorf("R10: nominal %d, mau %d", d.Options[1].DefaultAmount, want)
	}
	if d.Options[1].Loss != want {
		t.Errorf("R10: rugi %d, mau %d", d.Options[1].Loss, want)
	}
}

// R11: MISSING_ITEM + qty 1 -> refund 30%.
func TestPartialTitleFormatsRupiah(t *testing.T) {
	d := Evaluate(obs(0.9, finding("buyer", "medium")), Case{ReasonCode: "MISSING_ITEM", ItemPrice: 149000, Qty: 1})
	for _, option := range d.Options {
		if option.Key == "partial" && option.Title != "Tawarkan refund Rp44.700" {
			t.Fatalf("judul partial = %q, want pemisah ribuan", option.Title)
		}
	}
}

func TestR11MissingItem30Percent(t *testing.T) {
	d := Evaluate(obs(0.9, finding("buyer", "medium")), Case{ReasonCode: "MISSING_ITEM", ItemPrice: 89000, Qty: 1})
	assertDecision(t, "R11", d, "partial", "low")
	if want := int64(26700); d.Options[1].DefaultAmount != want {
		t.Errorf("R11: nominal %d, mau %d", d.Options[1].DefaultAmount, want)
	}
}

// R12: buyer kuat tanpa bantahan (alasan lain) -> terima, kuning.
func TestR12BuyerStrongNoSeller(t *testing.T) {
	d := Evaluate(obs(0.9, finding("buyer", "high")), Case{ReasonCode: "OTHER", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R12", d, "accept", "low")
}

// R13: tidak ada bukti kuat -> refund sebagian, kuning.
func TestR13NoStrongEvidence(t *testing.T) {
	d := Evaluate(obs(0.7, finding("buyer", "medium"), finding("neutral", "low")),
		Case{ReasonCode: "OTHER", ItemPrice: 1000, Qty: 1})
	assertDecision(t, "R13", d, "partial", "low")
}

// Angka dihitung kode: rugi tiap pilihan dan fakta saran tidak boleh kosong.
func TestOptionLosses(t *testing.T) {
	d := Evaluate(obs(0.9, finding("buyer", "high"), finding("seller", "high")),
		Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 149000, Qty: 1, VideoAvailable: true})
	if d.Options[0].Loss != 149000 {
		t.Errorf("rugi terima %d, mau 149000", d.Options[0].Loss)
	}
	if d.Options[2].Loss != 0 {
		t.Errorf("rugi banding %d, mau 0 (kalau menang)", d.Options[2].Loss)
	}
	if d.Options[1].DefaultAmount != 44700 {
		t.Errorf("nominal refund %d, mau 44700", d.Options[1].DefaultAmount)
	}
	for i, o := range d.Options {
		if o.Loss < 0 || o.Note == "" || o.Evidence == "" {
			t.Errorf("pilihan %d tidak lengkap: %+v", i, o)
		}
	}
	if len(d.Facts) != 4 {
		t.Errorf("fakta saran %d, mau 4", len(d.Facts))
	}
}

// Banding hanya ditawarkan bila ada temuan pendukung (RULES.md): bukti seller kuat atau video
// pembeli memperlihatkan barang yang diklaim hilang dalam kondisi baik.
func TestDisputeOfferedOnlyWithSupportingFinding(t *testing.T) {
	has := func(o []Option) bool {
		for _, x := range o {
			if x.Key == "dispute" {
				return true
			}
		}
		return false
	}
	// R2: seller kuat + video packing -> banding ditawarkan dan disarankan.
	d := Evaluate(obs(0.9, finding("seller", "high")), Case{ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1, VideoAvailable: true})
	if !has(d.Options) || d.Option != "dispute" {
		t.Errorf("R2: banding tidak ditawarkan: %+v", d.Options)
	}
	// R14: video pembeli memperlihatkan barang baik -> banding ditawarkan.
	v := &VideoObservation{Barang: []VideoItem{{Nama: "Barang", Terlihat: "ya", Detik: "0:03", Kondisi: "baik"}}}
	d = Evaluate(Observation{Findings: []Finding{finding("neutral", "low")}, Confidence: 0, Video: v},
		Case{ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1, BuyerVideoAvailable: true})
	if !has(d.Options) {
		t.Error("R14: banding tidak ditawarkan")
	}
	// Tanpa temuan pendukung: hanya terima dan refund sebagian.
	for name, c := range map[string]Case{
		"R1 tanpa seller":   {ReasonCode: "ITEM_DAMAGED", ItemPrice: 1000, Qty: 1},
		"R8 warna":          {ReasonCode: "DIFFERENT_COLOR", ItemPrice: 1000, Qty: 1},
		"R11 barang kurang": {ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1},
		"R13 serba kurang":  {ReasonCode: "OTHER", ItemPrice: 1000, Qty: 1},
	} {
		d := Evaluate(obs(0.9, finding("buyer", "medium"), finding("neutral", "low")), c)
		if has(d.Options) {
			t.Errorf("%s: banding seharusnya tidak ditawarkan: %+v", name, d.Options)
		}
		if len(d.Options) != 2 {
			t.Errorf("%s: %d pilihan, mau 2", name, len(d.Options))
		}
	}
}

// Tanpa video packing: perbandingan "tidak bisa dibandingkan" dan catatan bukti terisi.
func TestR14R15BuyerVideoRulesDoNotUseModelConfidence(t *testing.T) {
	v := &VideoObservation{Barang: []VideoItem{{Nama: "Barang", Terlihat: "ya", Detik: "0:03", Kondisi: "baik"}}}
	d := Evaluate(Observation{Findings: []Finding{finding("neutral", "low")}, Confidence: 0, Video: v}, Case{ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1, BuyerVideoAvailable: true})
	assertDecision(t, "R14", d, "dispute", "low")
	v.Barang[0].Kondisi = "rusak"
	d = Evaluate(Observation{Findings: []Finding{finding("neutral", "low")}, Confidence: 1, Video: v}, Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 1000, Qty: 1, BuyerVideoAvailable: true})
	assertDecision(t, "R15", d, "accept", "low")
}

func TestNoVideoComparison(t *testing.T) {
	d := Evaluate(obs(0.9, finding("buyer", "high")), Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 1000, Qty: 1})
	if d.Comparison.Tone != "none" || d.EvidenceNote == "" {
		t.Errorf("perbandingan tanpa video salah: %+v", d.Comparison)
	}
}

// R16: packing kuat tanpa bukti kuat pembeli -> banding, sedang.
func TestR16DamagedSellerStrong(t *testing.T) {
	d := Evaluate(obs(0.9, finding("seller", "high")), Case{ReasonCode: "ITEM_DAMAGED", ItemPrice: 1000, Qty: 1, VideoAvailable: true})
	assertDecision(t, "R16", d, "dispute", "medium")
}

// R17: barang beda dari pesanan -> banding hanya dengan video packing.
func TestR17WrongItem(t *testing.T) {
	c := Case{ReasonCode: "WRONG_ITEM", ItemPrice: 1000, Qty: 1, VideoAvailable: true}
	assertDecision(t, "R17", Evaluate(obs(0.9, finding("seller", "high")), c), "dispute", "medium")
	c.VideoAvailable = false
	assertDecision(t, "R17 tanpa video", Evaluate(obs(0.9, finding("neutral", "low")), c), "partial", "low")
}

// R2 sebelum R14: adanya video pembeli tidak menurunkan keyakinan bukti packing.
func TestR2KeepsConfidenceWithBuyerVideo(t *testing.T) {
	o := obs(0.9, finding("seller", "high"))
	o.Video = &VideoObservation{Barang: []VideoItem{{Nama: "Barang", Terlihat: "ya", Kondisi: "baik"}}}
	d := Evaluate(o, Case{ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1, VideoAvailable: true, BuyerVideoAvailable: true})
	assertDecision(t, "R2 dengan video pembeli", d, "dispute", "high")
	o.ClaimStatus = "supported" // the buyer video also backs the claim
	d = Evaluate(o, Case{ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1, VideoAvailable: true, BuyerVideoAvailable: true})
	assertDecision(t, "R2 kedua bukti kuat", d, "dispute", "medium")
	if d.Facts[0].Value != "Kuat" {
		t.Errorf("bukti pembeli %q, mau Kuat", d.Facts[0].Value)
	}
}

// R18: disagreeing video answers keep the option; a split dispute is not suggested (low), other high becomes medium.
func TestR18SplitVotesCapConfidence(t *testing.T) {
	o := obs(0.9, finding("seller", "high"))
	c := Case{ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1, VideoAvailable: true}
	assertDecision(t, "R2 sepakat", Evaluate(o, c), "dispute", "high")
	o.VotesSplit = true
	assertDecision(t, "R18 banding", Evaluate(o, c), "dispute", "low")
	size := Case{ReasonCode: "WRONG_SIZE", ItemPrice: 1000, Qty: 1, VideoAvailable: true}
	o.VotesSplit = false
	assertDecision(t, "R3 sepakat", Evaluate(o, size), "accept", "high")
	o.VotesSplit = true
	assertDecision(t, "R18 terima", Evaluate(o, size), "accept", "medium")
}
