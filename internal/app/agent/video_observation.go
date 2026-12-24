package agent

import (
	"errors"
	"fmt"
	"strings"

	"returjaga/internal/app/rules"
)

func sanitizeVideoChecklistText(obs *rules.Observation) {
	if obs == nil || obs.Video == nil {
		return
	}
	clean := func(answer *rules.VideoAnswer) {
		answer.Temuan = truncateFindingText(sanitizeText(answer.Temuan))
	}
	if p := obs.Video.Packing; p != nil {
		clean(&p.BarangTerlihatSebelumDimasukkan)
		clean(&p.KondisiUtuh)
		clean(&p.SatuRekamanTanpaPotongan)
		clean(&p.KardusTersegelAkhir)
	}
	if u := obs.Video.Unboxing; u != nil {
		u.AlatPembuka.Temuan = truncateFindingText(sanitizeText(u.AlatPembuka.Temuan))
		clean(&u.KardusTersegelAwal)
		clean(&u.KerusakanPertama)
		clean(&u.KerusakanSejalur)
	}
}

func sanitizeVideoChecklistTimestamps(obs *rules.Observation, d *caseData) {
	if obs == nil || obs.Video == nil {
		return
	}
	if p := obs.Video.Packing; p != nil {
		sanitizeChecklistAnswerTimestamp(&p.BarangTerlihatSebelumDimasukkan, "video packing", d)
		sanitizeChecklistAnswerTimestamp(&p.KondisiUtuh, "video packing", d)
		sanitizeChecklistAnswerTimestamp(&p.SatuRekamanTanpaPotongan, "video packing", d)
		sanitizeChecklistAnswerTimestamp(&p.KardusTersegelAkhir, "video packing", d)
	}
	if u := obs.Video.Unboxing; u != nil {
		sanitizeChecklistAnswerTimestamp(&u.KardusTersegelAwal, "video unboxing pembeli", d)
		tool := rules.VideoAnswer{Jawaban: u.AlatPembuka.Jawaban, Detik: u.AlatPembuka.Detik, Temuan: u.AlatPembuka.Temuan}
		sanitizeChecklistAnswerTimestamp(&tool, "video unboxing pembeli", d)
		u.AlatPembuka.Jawaban, u.AlatPembuka.Detik = tool.Jawaban, tool.Detik
		if tool.Jawaban == rules.VideoAnswerNotVisible {
			u.AlatPembuka.MenyentuhIsi = rules.VideoAnswerNotVisible
		}
		sanitizeChecklistAnswerTimestamp(&u.KerusakanPertama, "video unboxing pembeli", d)
		sanitizeChecklistAnswerTimestamp(&u.KerusakanSejalur, "video unboxing pembeli", d)
	}
}

func sanitizeChecklistAnswerTimestamp(answer *rules.VideoAnswer, source string, d *caseData) {
	if answer.Jawaban == rules.VideoAnswerNotVisible {
		answer.Detik = ""
		return
	}
	at := timestampFromText(answer.Detik)
	if at == "" {
		answer.Jawaban = rules.VideoAnswerNotVisible
		answer.Detik = ""
		return
	}
	name := observedVideoName(d, source)
	if duration, known := d.videoDurations[name]; known && (!d.observedEvidence[name] || !validObservedVideoTimestamp(d, source, at) || duration <= 0) {
		answer.Jawaban = rules.VideoAnswerNotVisible
		answer.Detik = ""
		return
	}
	answer.Detik = at
}

func requiredVideoChecklist(d *caseData) (packing, unboxing bool) {
	packing = d.packingObserved()
	for _, evidence := range d.buyerEvidence {
		if evidence.Type == "video" && d.observedEvidence[evidence.Name] {
			unboxing = true
			break
		}
	}
	return packing, unboxing
}

func validateObservedVideoChecklist(d *caseData, obs rules.Observation) error {
	packing, unboxing := requiredVideoChecklist(d)
	if !packing && !unboxing {
		return nil
	}
	if obs.Video == nil {
		return &incompleteVideoChecklistError{err: fmt.Errorf("objek video tidak ada")}
	}
	if packing && obs.Video.Packing == nil {
		return &incompleteVideoChecklistError{err: fmt.Errorf("checklist packing tidak ada")}
	}
	if unboxing && obs.Video.Unboxing == nil {
		return &incompleteVideoChecklistError{err: fmt.Errorf("checklist unboxing tidak ada")}
	}
	return nil
}

func isIncompleteVideoChecklist(err error) bool {
	var target *incompleteVideoChecklistError
	return err != nil && errors.As(err, &target)
}

func videoChecklistFollowUpPrompt(d *caseData) string {
	var b strings.Builder
	b.WriteString("Jawaban checklist video belum lengkap. Jawab ulang hanya JSON sesuai skema dan isi SEMUA pertanyaan yang videonya sudah dibuka. Setiap jawaban harus memiliki jawaban ya/tidak/tidak terlihat, detik (kosong hanya bila tidak terlihat), dan temuan pendek.")
	if d.packingObserved() {
		b.WriteString(" Packing: barang terlihat sebelum dimasukkan; kondisi utuh atau rusak/kurang; satu rekaman tanpa potongan; kardus tersegel di akhir.")
	}
	if _, unboxing := requiredVideoChecklist(d); unboxing {
		b.WriteString(" Unboxing: kardus tersegel utuh di awal; alat gunting/pisau/cutter dan apakah menyentuh isi; kerusakan pertama terlihat; kerusakan sejalur dengan alat.")
	}
	return b.String()
}

func neutralObservationAfterChecklistFailure(d *caseData, obs rules.Observation) rules.Observation {
	stripVideoFindings(&obs)
	obs.Video = nil
	if d.packingObserved() {
		obs.Findings = append(obs.Findings, rules.Finding{Side: "neutral", Text: "Video packing belum cukup terlihat untuk menarik kesimpulan.", Source: "video packing", Clarity: "low"})
	}
	if label := firstObservedBuyerVideoLabel(d); label != "" {
		obs.Findings = append(obs.Findings, rules.Finding{Side: "neutral", Text: "Video unboxing belum cukup terlihat untuk menarik kesimpulan.", Source: label, Clarity: "low"})
	}
	if len(obs.Findings) == 0 {
		obs.Findings = append(obs.Findings, rules.Finding{Side: "neutral", Text: "Data retur tersedia untuk diperiksa.", Source: "data retur", Clarity: "low"})
	}
	obs.Confidence = 0
	return obs
}

func stripVideoFindings(obs *rules.Observation) {
	kept := obs.Findings[:0]
	for _, finding := range obs.Findings {
		low := strings.ToLower(finding.Source)
		if strings.Contains(low, "video packing") || strings.Contains(low, "video unboxing") {
			continue
		}
		kept = append(kept, finding)
	}
	obs.Findings = kept
}

func firstObservedBuyerVideoLabel(d *caseData) string {
	for _, evidence := range d.buyerEvidence {
		if evidence.Type == "video" && d.observedEvidence[evidence.Name] {
			return d.evidenceLabels[evidence.Name]
		}
	}
	return ""
}

func checklistFindingSource(label, rawAt string) string {
	if at := timestampFromText(rawAt); at != "" {
		return label + ", detik " + at
	}
	return label
}

func checklistFindingText(answer rules.VideoAnswer, fallback string) string {
	if text := strings.TrimSpace(answer.Temuan); text != "" && answer.Jawaban != rules.VideoAnswerNotVisible {
		return text
	}
	return fallback
}

func toolFindingText(answer rules.VideoToolAnswer, fallback string) string {
	return checklistFindingText(rules.VideoAnswer{Jawaban: answer.Jawaban, Detik: answer.Detik, Temuan: answer.Temuan}, fallback)
}

func combineChecklistFindings(first, second string) string {
	first, second = strings.TrimSpace(first), strings.TrimSpace(second)
	if first == "" {
		return truncateFindingText(second)
	}
	if second == "" || strings.EqualFold(first, second) {
		return truncateFindingText(first)
	}
	return truncateFindingText(first + " " + second)
}

// mapVideoChecklistFindings is the trust boundary for video sides. It ignores the
// model's video findings and derives side solely from checklist answers.
func mapVideoChecklistFindings(d *caseData, obs *rules.Observation) {
	stripVideoFindings(obs)
	if obs.Video == nil {
		return
	}
	if d.packingObserved() && obs.Video.Packing != nil {
		p := obs.Video.Packing
		side, clarity, text, answer := "neutral", "low", "Video packing belum cukup memperlihatkan kondisi barang.", p.KondisiUtuh
		switch {
		case p.BarangTerlihatSebelumDimasukkan.Jawaban == rules.VideoAnswerYes &&
			p.KondisiUtuh.Jawaban == rules.VideoAnswerYes &&
			p.SatuRekamanTanpaPotongan.Jawaban == rules.VideoAnswerYes &&
			p.KardusTersegelAkhir.Jawaban == rules.VideoAnswerYes:
			side, clarity, answer, text = "seller", "high", p.KondisiUtuh, checklistFindingText(p.KondisiUtuh, "Video packing memperlihatkan barang utuh dan kardus tersegel di akhir.")
		case p.BarangTerlihatSebelumDimasukkan.Jawaban == rules.VideoAnswerYes && p.KondisiUtuh.Jawaban == rules.VideoAnswerNo:
			side, clarity, answer, text = "buyer", "high", p.KondisiUtuh, checklistFindingText(p.KondisiUtuh, "Video packing memperlihatkan barang rusak atau kurang sebelum dikirim.")
		case p.KondisiUtuh.Jawaban == rules.VideoAnswerNotVisible || p.BarangTerlihatSebelumDimasukkan.Jawaban == rules.VideoAnswerNotVisible:
			text = "Video packing tidak cukup memperlihatkan kondisi barang."
		case p.SatuRekamanTanpaPotongan.Jawaban == rules.VideoAnswerNo:
			text = "Video packing tidak menunjukkan satu rekaman utuh tanpa potongan."
		case p.KardusTersegelAkhir.Jawaban == rules.VideoAnswerNo:
			text = "Video packing tidak memperlihatkan kardus tersegel di akhir."
		}
		obs.Findings = append(obs.Findings, rules.Finding{Side: side, Text: text, Source: checklistFindingSource("video packing", answer.Detik), Clarity: clarity})
	}
	if label := firstObservedBuyerVideoLabel(d); label != "" && obs.Video.Unboxing != nil {
		u := obs.Video.Unboxing
		side, clarity, text, answer := "neutral", "low", "Hubungan alat pembuka dengan kerusakan belum terlihat cukup jelas.", u.KerusakanSejalur
		switch {
		case u.KardusTersegelAwal.Jawaban == rules.VideoAnswerNo:
			side, clarity, answer, text = "buyer", "high", u.KardusTersegelAwal, checklistFindingText(u.KardusTersegelAwal, "Kardus sudah tidak tersegel utuh di awal video.")
		case u.AlatPembuka.Jawaban == rules.VideoAnswerYes && u.AlatPembuka.MenyentuhIsi == rules.VideoAnswerYes &&
			u.KerusakanPertama.Jawaban == rules.VideoAnswerYes && u.KerusakanSejalur.Jawaban == rules.VideoAnswerYes:
			side, clarity, answer = "seller", "high", u.KerusakanSejalur
			text = combineChecklistFindings(toolFindingText(u.AlatPembuka, "Alat pembuka menyentuh isi."), checklistFindingText(u.KerusakanSejalur, "Kerusakan terlihat sejalur dengan alat pembuka."))
		case u.KardusTersegelAwal.Jawaban == rules.VideoAnswerNotVisible && u.AlatPembuka.Jawaban == rules.VideoAnswerNotVisible &&
			u.KerusakanPertama.Jawaban == rules.VideoAnswerNotVisible && u.KerusakanSejalur.Jawaban == rules.VideoAnswerNotVisible:
			text = "Kondisi awal, alat pembuka, dan kerusakan tidak terlihat cukup jelas."
		case u.AlatPembuka.Jawaban == rules.VideoAnswerYes && u.AlatPembuka.MenyentuhIsi != rules.VideoAnswerYes:
			text = combineChecklistFindings(toolFindingText(u.AlatPembuka, "Alat pembuka terlihat."), "Sentuhan ke isi tidak terlihat cukup jelas.")
		}
		obs.Findings = append(obs.Findings, rules.Finding{Side: side, Text: text, Source: checklistFindingSource(label, answer.Detik), Clarity: clarity})
	}
}
