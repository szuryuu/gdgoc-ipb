package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/rules"
)

func checklistAnswer(answer, at, text string) rules.VideoAnswer {
	return rules.VideoAnswer{Jawaban: answer, Detik: at, Temuan: text}
}

func completePacking(answer string) *rules.PackingChecklist {
	return &rules.PackingChecklist{
		BarangTerlihatSebelumDimasukkan: checklistAnswer(answer, "00:01", "Barang terlihat."),
		KondisiUtuh:                     checklistAnswer(answer, "00:02", "Kondisi barang terlihat."),
		SatuRekamanTanpaPotongan:        checklistAnswer(answer, "00:03", "Rekaman terlihat berlanjut."),
		KardusTersegelAkhir:             checklistAnswer(answer, "00:04", "Kardus terlihat tersegel."),
	}
}

func checklist(id, answer string, at *float64) rules.VideoChecklistAnswer {
	return rules.VideoChecklistAnswer{ID: id, Jawaban: answer, Detik: at}
}

func observationJSONWithVideo(conf float64, video any, findings ...rules.Finding) string {
	b, _ := json.Marshal(map[string]any{"findings": findings, "confidence": conf, "claim_status": "supported", "video": video})
	return string(b)
}

func packingChecklist(answer string) []rules.VideoChecklistAnswer {
	at := func(v float64) *float64 { return &v }
	return []rules.VideoChecklistAnswer{
		checklist(packingVisibleID, answer, at(1)),
		checklist(packingIntactID, answer, at(2)),
		checklist(packingChainID, answer, at(3)),
		checklist(packingSealID, answer, at(4)),
	}
}

func unboxingChecklist(answer string) []rules.VideoChecklistAnswer {
	at := func(v float64) *float64 { return &v }
	return []rules.VideoChecklistAnswer{
		checklist(unboxingSealID, answer, at(1)),
		checklist(unboxingToolID, answer, at(2)),
		checklist(unboxingTouchID, answer, at(2)),
		checklist(unboxingDamageID, answer, at(3)),
		checklist(unboxingAlignedID, answer, at(4)),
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

func packingObservationJSON(conf float64, p *rules.PackingChecklist, findings ...rules.Finding) string {
	// Keep the old fixture shape for callers that exercise cached v11 responses.
	return observationJSONWithVideo(conf, map[string]any{"packing": p}, findings...)
}

func unboxingObservationJSON(conf float64, u *rules.UnboxingChecklist, findings ...rules.Finding) string {
	return observationJSONWithVideo(conf, map[string]any{"unboxing": u}, findings...)
}

func checklistObservationJSON(conf float64, checks []rules.VideoChecklistAnswer, findings ...rules.Finding) string {
	return observationJSONWithVideo(conf, map[string]any{"checklist": checks}, findings...)
}

func TestPackingChecklistMapsToSellerFinding(t *testing.T) {
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	o := rules.Observation{Video: &rules.VideoObservation{Checklist: packingChecklist(rules.VideoAnswerYes)}}
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 1 || o.Findings[0].Side != "seller" {
		t.Fatalf("temuan packing seller = %#v", o.Findings)
	}
}

func TestPackingDamageMapsToBuyerFinding(t *testing.T) {
	checks := packingChecklist(rules.VideoAnswerYes)
	checks[1].Jawaban = rules.VideoAnswerNo
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	o := rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 1 || o.Findings[0].Side != "buyer" {
		t.Fatalf("temuan packing buyer = %#v", o.Findings)
	}
}

func TestWeakPackingNamesWhatIsMissing(t *testing.T) {
	checks := packingChecklist(rules.VideoAnswerYes)
	checks[0].Jawaban, checks[0].Detik = rules.VideoAnswerNotVisible, nil
	checks[3].Jawaban = rules.VideoAnswerNo
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	o := rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
	mapVideoChecklistFindings(d, &o)
	want := "Video packing belum cukup kuat: barang tidak terlihat jelas sebelum dimasukkan, kardus tidak tersegel di akhir."
	if len(o.Findings) != 1 || o.Findings[0].Text != want || o.Findings[0].Side != "neutral" || !strings.HasSuffix(o.Findings[0].Source, "00:04") {
		t.Fatalf("temuan = %#v", o.Findings)
	}
}

// What the model saw must survive a complete checklist, without deciding the case.
func TestCompleteChecklistKeepsFreeFindingAsNeutral(t *testing.T) {
	d := &caseData{
		buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
		observedEvidence: map[string]bool{"unboxing.mp4": true},
		evidenceLabels:   map[string]string{"unboxing.mp4": "video unboxing pembeli"},
	}
	seen := rules.Finding{Side: "buyer", Text: "Ponsel yang keluar berwarna pink, pesanan berwarna Midnight.", Source: "video unboxing pembeli, detik 00:34", Clarity: "high"}
	o := rules.Observation{Findings: []rules.Finding{seen}, Video: &rules.VideoObservation{Checklist: unboxingChecklist(rules.VideoAnswerNotVisible)}}
	mapVideoChecklistFindings(d, &o)
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 2 || o.Findings[0].Text != seen.Text || o.Findings[0].Side != "neutral" {
		t.Fatalf("temuan = %#v", o.Findings)
	}
	d.detail.Reason = "WRONG_ITEM" // the checklist has no answer about which item came out
	o.Findings[0] = seen
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 2 || o.Findings[0].Side != "buyer" {
		t.Fatalf("temuan barang beda = %#v", o.Findings)
	}
}

func TestUnboxingToolPathMapsToSellerFinding(t *testing.T) {
	d := &caseData{
		buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
		observedEvidence: map[string]bool{"unboxing.mp4": true},
		evidenceLabels:   map[string]string{"unboxing.mp4": "video unboxing pembeli"},
	}
	o := rules.Observation{Video: &rules.VideoObservation{Checklist: unboxingChecklist(rules.VideoAnswerYes)}}
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 1 || o.Findings[0].Side != "seller" {
		t.Fatalf("temuan unboxing seller = %#v", o.Findings)
	}
}

func TestUnboxingChecklistFeedsBuyerVideoRules(t *testing.T) {
	d := &caseData{
		buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
		observedEvidence: map[string]bool{"unboxing.mp4": true},
		evidenceLabels:   map[string]string{"unboxing.mp4": "video unboxing pembeli"},
	}
	checks := unboxingChecklist(rules.VideoAnswerYes)
	checks[3].Jawaban = rules.VideoAnswerNo
	o := rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
	mapVideoChecklistFindings(d, &o)
	decision := rules.Evaluate(o, rules.Case{ReasonCode: "MISSING_ITEM", BuyerVideoAvailable: true})
	if decision.Option == "dispute" || len(decision.Options) != 2 {
		t.Fatalf("tidak ada kerusakan dianggap barang yang hilang terlihat: %+v", decision)
	}

	checks[3].Jawaban = rules.VideoAnswerYes
	o = rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
	mapVideoChecklistFindings(d, &o)
	decision = rules.Evaluate(o, rules.Case{ReasonCode: "ITEM_DAMAGED", BuyerVideoAvailable: true})
	if decision.Option != "accept" {
		t.Fatalf("kerusakan video pembeli tidak menjadi terima: %+v", decision)
	}
}

func TestUnboxingUnsealedStartStaysNeutral(t *testing.T) {
	checks := unboxingChecklist(rules.VideoAnswerYes)
	checks[0].Jawaban = rules.VideoAnswerNo
	d := &caseData{
		buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
		observedEvidence: map[string]bool{"unboxing.mp4": true},
		evidenceLabels:   map[string]string{"unboxing.mp4": "video unboxing pembeli"},
	}
	o := rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
	mapVideoChecklistFindings(d, &o)
	if len(o.Findings) != 1 || o.Findings[0].Side != "neutral" {
		t.Fatalf("temuan kardus terbuka = %#v", o.Findings)
	}
}

func TestSealedUnboxingWithDamageAndNoToolSupportsBuyer(t *testing.T) {
	for _, untouched := range []int{1, 2} { // no tool at all, or a tool that never touched the contents
		checks := unboxingChecklist(rules.VideoAnswerYes)
		checks[untouched].Jawaban = rules.VideoAnswerNo
		checks[4].Jawaban = rules.VideoAnswerNo
		d := &caseData{
			buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
			observedEvidence: map[string]bool{"unboxing.mp4": true},
			evidenceLabels:   map[string]string{"unboxing.mp4": "video unboxing pembeli"},
		}
		o := rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
		mapVideoChecklistFindings(d, &o)
		if len(o.Findings) != 1 || o.Findings[0].Side != "buyer" || o.Findings[0].Clarity != "high" {
			t.Fatalf("jawaban %d: %#v", untouched, o.Findings)
		}
	}
}

func TestDifferentItemInBuyerVideoIsBuyerEvidence(t *testing.T) {
	at := 37.0
	for reason, want := range map[string]string{"WRONG_ITEM": "buyer", "MISSING_ITEM": "buyer", "ITEM_DAMAGED": "neutral"} {
		d := &caseData{
			buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
			observedEvidence: map[string]bool{"unboxing.mp4": true},
			evidenceLabels:   map[string]string{"unboxing.mp4": "video unboxing pembeli"},
		}
		d.detail.Reason = reason
		checks := append(unboxingChecklist(rules.VideoAnswerNotVisible), checklist(unboxingMatchID, rules.VideoAnswerNo, &at))
		o := rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
		mapVideoChecklistFindings(d, &o)
		mapVideoChecklistFindings(d, &o)
		if len(o.Findings) != 2 || o.Findings[0].Side != want || o.Findings[0].Source != "video unboxing pembeli, detik 00:37" {
			t.Errorf("%s: %#v", reason, o.Findings)
		}
	}
}

// Packing and unboxing videos together must still lead to a suggestion.
func TestBothVideosLeadToSuggestion(t *testing.T) {
	d := &caseData{
		packingVideo:     "packing.mp4",
		buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
		observedEvidence: map[string]bool{"packing.mp4": true, "unboxing.mp4": true},
		evidenceLabels:   map[string]string{"packing.mp4": "video packing", "unboxing.mp4": "video unboxing pembeli"},
	}
	decide := func(reason string, damage, tool string) rules.Decision {
		checks := append(packingChecklist(rules.VideoAnswerYes), unboxingChecklist(tool)...)
		checks[4].Jawaban, checks[7].Jawaban = rules.VideoAnswerYes, damage
		o := rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
		mapVideoChecklistFindings(d, &o)
		return rules.Evaluate(o, rules.Case{ReasonCode: reason, ItemPrice: 1000, Qty: 1, VideoAvailable: true, BuyerVideoAvailable: true})
	}
	yes, no := rules.VideoAnswerYes, rules.VideoAnswerNo
	for name, tc := range map[string]struct{ reason, damage, tool, option, confidence string }{
		"barang kurang":        {"MISSING_ITEM", no, no, "dispute", "high"},
		"barang beda":          {"WRONG_ITEM", no, no, "dispute", "medium"},
		"rusak di jalan":       {"ITEM_DAMAGED", yes, no, "accept", "high"},
		"rusak kena gunting":   {"ITEM_DAMAGED", yes, yes, "dispute", "medium"},
		"rusak tidak terlihat": {"ITEM_DAMAGED", no, no, "dispute", "medium"},
	} {
		if got := decide(tc.reason, tc.damage, tc.tool); got.Option != tc.option || got.Confidence != tc.confidence {
			t.Errorf("%s: %s/%s, mau %s/%s", name, got.Option, got.Confidence, tc.option, tc.confidence)
		}
	}
}

func TestPartialChecklistKeepsValidFreeFinding(t *testing.T) {
	at := 2.0
	free := rules.Finding{Side: "seller", Text: "Cutter menyentuh sisi isi pada detik 00:02.", Source: "video packing", Clarity: "high"}
	o := rules.Observation{Findings: []rules.Finding{free}, Video: &rules.VideoObservation{Checklist: []rules.VideoChecklistAnswer{
		checklist(packingVisibleID, rules.VideoAnswerYes, &at),
		checklist(packingIntactID, "jawaban-rusak", &at),
	}}}
	parsed, err := parseObservation(mustJSON(o), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Findings) != 1 || parsed.Findings[0].Text != free.Text {
		t.Fatalf("temuan bebas hilang = %#v", parsed.Findings)
	}
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	mapVideoChecklistFindings(d, &parsed)
	if !hasFindingText(parsed.Findings, free.Text) {
		t.Fatalf("temuan bebas tidak dihitung = %#v", parsed.Findings)
	}
}

func TestMalformedChecklistTimestampDoesNotDiscardFreeFinding(t *testing.T) {
	free := rules.Finding{Side: "seller", Text: "Barang terlihat utuh.", Source: "video packing", Clarity: "high"}
	parsed, err := parseObservation(`{"findings":[{"side":"seller","text":"Barang terlihat utuh.","source":"video packing","clarity":"high"}],"confidence":0.8,"video":{"checklist":[{"id":"packing_barang_terlihat","jawaban":"ya","detik":"00:02"}]}}`, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Findings) != 1 || parsed.Findings[0].Text != free.Text {
		t.Fatalf("temuan bebas hilang saat detik checklist salah = %#v", parsed.Findings)
	}
}

func TestFindingsOnlyObservationRemainsValid(t *testing.T) {
	free := rules.Finding{Side: "buyer", Text: "Kerusakan terlihat pada bukti pembeli.", Source: "foto pembeli", Clarity: "medium"}
	parsed, err := parseObservation(mustJSON(rules.Observation{Findings: []rules.Finding{free}, Confidence: .8}), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Findings) != 1 || parsed.Findings[0].Text != free.Text {
		t.Fatalf("findings-only berubah = %#v", parsed.Findings)
	}
}

func TestFullyInvalidObservationFallsBackNeutral(t *testing.T) {
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	obs, err := parseObservation(`{"findings":[],"confidence":0.8,"video":{"checklist":[{"id":"unknown","jawaban":"ya","detik":2}]}}`, true)
	if err == nil {
		t.Fatal("observasi kosong seharusnya ditolak")
	}
	fallback := neutralObservationAfterChecklistFailure(d, obs)
	if len(fallback.Findings) != 1 || fallback.Findings[0].Side != "neutral" {
		t.Fatalf("fallback bukan netral = %#v", fallback.Findings)
	}
}

func TestChecklistTimestampBeyondDurationBecomesNotVisible(t *testing.T) {
	at := 4.0
	o := rules.Observation{Video: &rules.VideoObservation{Checklist: []rules.VideoChecklistAnswer{
		checklist(packingVisibleID, rules.VideoAnswerYes, &at),
	}}}
	d := &caseData{
		packingVideo:     "packing.mp4",
		observedEvidence: map[string]bool{"packing.mp4": true},
		videoDurations:   map[string]float64{"packing.mp4": 4},
	}
	sanitizeVideoChecklistTimestamps(&o, d)
	if got := o.Video.Checklist[0].Jawaban; got != rules.VideoAnswerNotVisible {
		t.Fatalf("jawaban di luar durasi = %q", got)
	}
	if o.Video.Checklist[0].Detik != nil {
		t.Fatalf("detik di luar durasi = %v", *o.Video.Checklist[0].Detik)
	}
}

func TestObservedChecklistMissingGetsTypedIncompleteError(t *testing.T) {
	d := &caseData{packingVideo: "packing.mp4", observedEvidence: map[string]bool{"packing.mp4": true}}
	err := validateObservedVideoChecklist(d, rules.Observation{})
	if !isIncompleteVideoChecklist(err) {
		t.Fatalf("error checklist tidak lengkap = %v", err)
	}
}

func TestObservePromptListsEveryBuyerVideo(t *testing.T) {
	d := &caseData{
		detail:         returns.ReturnDetail{Return: returns.Return{ReturnSN: "R-01", OrderSN: "O-01", Reason: "ITEM_DAMAGED", TextReason: "retak"}},
		order:          orders.Order{TotalAmount: 1000},
		buyerEvidence:  []returns.EvidenceFile{{Name: "buyer-1.mp4", Type: "video"}, {Name: "buyer-2.mp4", Type: "video"}},
		evidenceLabels: map[string]string{"buyer-1.mp4": "video unboxing pembeli 1", "buyer-2.mp4": "video unboxing pembeli 2"},
	}
	prompt := observeUserPrompt(d)
	for _, want := range []string{"Video unboxing 1", "Video unboxing 2", "unboxing_2_tersegel_awal", "id unboxing_barang_sesuai", "id unboxing_2_barang_sesuai", "video unboxing pembeli 2", "Untuk SETIAP video"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt tidak lengkap, kurang %q: %s", want, prompt)
		}
	}
}

func TestObservationSchemaUsesSimpleChecklistAnswers(t *testing.T) {
	schema := observationSchema()
	video := schema.Properties["video"]
	checklistSchema := video.Properties["checklist"]
	item := checklistSchema.Items
	for _, field := range []string{"id", "jawaban", "detik"} {
		if item.Properties[field] == nil {
			t.Fatalf("field checklist %q tidak ada", field)
		}
	}
	if item.Properties["temuan"] != nil {
		t.Fatal("temuan tidak boleh berada di item checklist")
	}
}

func hasFindingText(findings []rules.Finding, text string) bool {
	for _, finding := range findings {
		if finding.Text == text {
			return true
		}
	}
	return false
}

func mustJSON(o rules.Observation) string {
	b, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(string(b))
}

func TestObservationSchemaRequiresChecklistForVideoCases(t *testing.T) {
	d := &caseData{
		packingVideo:   "packing.mp4",
		buyerEvidence:  []returns.EvidenceFile{{Name: "foto.jpg", Type: "image"}, {Name: "unboxing.mp4", Type: "video"}},
		evidenceLabels: map[string]string{"foto.jpg": "foto pembeli 1", "unboxing.mp4": "video unboxing pembeli"},
	}
	schema := observationSchemaFor(d)
	list := schema.Properties["video"].Properties["checklist"]
	if schema.Required[len(schema.Required)-1] != "video" || *list.MinItems != 10 || len(list.Items.Properties["id"].Enum) != 10 {
		t.Fatalf("checklist tidak wajib: required=%v min=%v", schema.Required, list.MinItems)
	}
	prompt := observeUserPrompt(d)
	for _, id := range list.Items.Properties["id"].Enum {
		if !strings.Contains(prompt, "id "+id+":") {
			t.Errorf("id %s ada di skema tetapi tidak ditanyakan", id)
		}
	}
	if got := observationSchemaFor(&caseData{}); len(got.Required) != 3 {
		t.Errorf("kasus tanpa video mewajibkan %v", got.Required)
	}
}
