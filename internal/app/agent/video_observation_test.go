package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"returjaga/internal/app/returns"
	"returjaga/internal/app/rules"
)

func checklistAnswer(answer, at, text string) rules.VideoAnswer {
	return rules.VideoAnswer{Jawaban: answer, Detik: at, Temuan: text}
}

func observationJSONWithVideo(conf float64, video any, findings ...rules.Finding) string {
	b, _ := json.Marshal(map[string]any{"findings": findings, "confidence": conf, "video": video})
	return string(b)
}

func packingObservationJSON(conf float64, p *rules.PackingChecklist, findings ...rules.Finding) string {
	return observationJSONWithVideo(conf, map[string]any{"packing": p}, findings...)
}

func unboxingObservationJSON(conf float64, u *rules.UnboxingChecklist, findings ...rules.Finding) string {
	return observationJSONWithVideo(conf, map[string]any{"unboxing": u}, findings...)
}

func completePacking(answer string) *rules.PackingChecklist {
	return &rules.PackingChecklist{
		BarangTerlihatSebelumDimasukkan: checklistAnswer(answer, "00:01", "Barang terlihat."),
		KondisiUtuh:                     checklistAnswer(answer, "00:02", "Kondisi barang terlihat."),
		SatuRekamanTanpaPotongan:        checklistAnswer(answer, "00:03", "Rekaman terlihat berlanjut."),
		KardusTersegelAkhir:             checklistAnswer(answer, "00:04", "Kardus terlihat tersegel."),
	}
}

func completeUnboxing(answer string) *rules.UnboxingChecklist {
	return &rules.UnboxingChecklist{
		KardusTersegelAwal: checklistAnswer(answer, "00:01", "Kondisi kardus terlihat."),
		AlatPembuka: rules.VideoToolAnswer{
			Jawaban: answer, Detik: "00:02", MenyentuhIsi: answer, Temuan: "Cutter menyentuh isi.",
		},
		KerusakanPertama: checklistAnswer(answer, "00:03", "Kerusakan pertama terlihat."),
		KerusakanSejalur: checklistAnswer(answer, "00:04", "Kerusakan terlihat sejalur."),
	}
}

func TestPackingChecklistMapsToSellerFinding(t *testing.T) {
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	o := rules.Observation{Findings: []rules.Finding{{Side: "seller", Text: "model", Source: "video packing", Clarity: "high"}}, Video: &rules.VideoObservation{Packing: completePacking(rules.VideoAnswerYes)}}
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 1 || o.Findings[0].Side != "seller" || !strings.Contains(o.Findings[0].Text, "Kondisi barang") {
		t.Fatalf("temuan packing seller = %#v", o.Findings)
	}
}

func TestPackingDamageMapsToBuyerFinding(t *testing.T) {
	p := completePacking(rules.VideoAnswerYes)
	p.KondisiUtuh = checklistAnswer(rules.VideoAnswerNo, "00:02", "Barang terlihat rusak.")
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	o := rules.Observation{Findings: []rules.Finding{{Side: "seller", Text: "model", Source: "video packing", Clarity: "high"}}, Video: &rules.VideoObservation{Packing: p}}
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 1 || o.Findings[0].Side != "buyer" || o.Findings[0].Text != "Barang terlihat rusak." {
		t.Fatalf("temuan packing buyer = %#v", o.Findings)
	}
}

func TestUnboxingToolPathMapsToSellerFinding(t *testing.T) {
	d := &caseData{
		buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
		observedEvidence: map[string]bool{"unboxing.mp4": true},
		evidenceLabels:   map[string]string{"unboxing.mp4": "video unboxing pembeli"},
	}
	o := rules.Observation{Findings: []rules.Finding{{Side: "buyer", Text: "model", Source: "video unboxing pembeli", Clarity: "high"}}, Video: &rules.VideoObservation{Unboxing: completeUnboxing(rules.VideoAnswerYes)}}
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 1 || o.Findings[0].Side != "seller" || !strings.Contains(o.Findings[0].Text, "Cutter") || !strings.Contains(o.Findings[0].Text, "Kerusakan terlihat sejalur") {
		t.Fatalf("temuan unboxing seller = %#v", o.Findings)
	}
}

func TestUnboxingUnsealedStartMapsToBuyerFinding(t *testing.T) {
	u := completeUnboxing(rules.VideoAnswerYes)
	u.KardusTersegelAwal = checklistAnswer(rules.VideoAnswerNo, "00:01", "Kardus sudah rusak sebelum dibuka.")
	d := &caseData{
		buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
		observedEvidence: map[string]bool{"unboxing.mp4": true},
		evidenceLabels:   map[string]string{"unboxing.mp4": "video unboxing pembeli"},
	}
	o := rules.Observation{Findings: []rules.Finding{{Side: "seller", Text: "model", Source: "video unboxing pembeli", Clarity: "high"}}, Video: &rules.VideoObservation{Unboxing: u}}
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 1 || o.Findings[0].Side != "buyer" || o.Findings[0].Text != "Kardus sudah rusak sebelum dibuka." {
		t.Fatalf("temuan unboxing buyer = %#v", o.Findings)
	}
}

func TestAllNotVisibleStaysNeutralWithoutSuggestion(t *testing.T) {
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	o := rules.Observation{Findings: []rules.Finding{{Side: "seller", Text: "model", Source: "video packing", Clarity: "high"}}, Video: &rules.VideoObservation{Packing: completePacking(rules.VideoAnswerNotVisible)}}
	mapVideoChecklistFindings(d, &o)
	decision := rules.Evaluate(o, rules.Case{ReasonCode: "MISSING_ITEM", ItemPrice: 1000, Qty: 1, VideoAvailable: true})
	if len(o.Findings) != 1 || o.Findings[0].Side != "neutral" || string(suggestionFromDecision(decision, "Tidak terlihat.")) != "null" {
		t.Fatalf("hasil netral = findings=%#v decision=%+v", o.Findings, decision)
	}
}

func TestChecklistTimestampBeyondDurationBecomesNotVisible(t *testing.T) {
	d := &caseData{
		packingVideo:     "packing.mp4",
		observedEvidence: map[string]bool{"packing.mp4": true},
		videoDurations:   map[string]float64{"packing.mp4": 4},
	}
	o := rules.Observation{Video: &rules.VideoObservation{Packing: completePacking(rules.VideoAnswerYes)}}
	o.Video.Packing.KondisiUtuh.Detik = "00:04"
	sanitizeVideoChecklistTimestamps(&o, d)
	if got := o.Video.Packing.KondisiUtuh.Jawaban; got != rules.VideoAnswerNotVisible {
		t.Fatalf("jawaban di luar durasi = %q", got)
	}
	if o.Video.Packing.KondisiUtuh.Detik != "" {
		t.Fatalf("detik di luar durasi = %q", o.Video.Packing.KondisiUtuh.Detik)
	}
}

func TestObservedChecklistMissingGetsTypedIncompleteError(t *testing.T) {
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	err := validateObservedVideoChecklist(d, rules.Observation{})
	if !isIncompleteVideoChecklist(err) {
		t.Fatalf("error checklist tidak lengkap = %v", err)
	}
}

func TestObservationSchemaContainsChecklistQuestions(t *testing.T) {
	schema := observationSchema()
	video := schema.Properties["video"]
	packing := video.Properties["packing"]
	unboxing := video.Properties["unboxing"]
	for _, field := range []string{"barang_terlihat_sebelum_dimasukkan", "kondisi_utuh", "satu_rekaman_tanpa_potongan", "kardus_tersegel_akhir"} {
		if packing.Properties[field] == nil {
			t.Fatalf("field packing %q tidak ada", field)
		}
	}
	for _, field := range []string{"kardus_tersegel_awal", "alat_pembuka", "kerusakan_pertama", "kerusakan_sejalur"} {
		if unboxing.Properties[field] == nil {
			t.Fatalf("field unboxing %q tidak ada", field)
		}
	}
	if got := packing.Properties["kondisi_utuh"].Properties["jawaban"].Enum; len(got) != 3 || got[2] != rules.VideoAnswerNotVisible {
		t.Fatalf("enum checklist = %v", got)
	}
}
