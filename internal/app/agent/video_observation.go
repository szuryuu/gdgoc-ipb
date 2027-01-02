package agent

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"saksiretur/internal/app/rules"
)

const (
	packingVisibleID = "packing_barang_terlihat"
	packingIntactID  = "packing_kondisi_utuh"
	packingChainID   = "packing_satu_rekaman"
	packingSealID    = "packing_tersegel_akhir"

	unboxingSealID    = "unboxing_tersegel_awal"
	unboxingToolID    = "unboxing_alat_pembuka"
	unboxingTouchID   = "unboxing_alat_menyentuh_isi"
	unboxingDamageID  = "unboxing_kerusakan_pertama"
	unboxingAlignedID = "unboxing_kerusakan_sejalur"
	// Asked for every unboxing video, but not part of the damage checklist below.
	unboxingMatchID = "unboxing_barang_sesuai"
)

var checklistIDs = map[string]bool{
	packingVisibleID: true, packingIntactID: true, packingChainID: true, packingSealID: true,
	unboxingSealID: true, unboxingToolID: true, unboxingTouchID: true, unboxingDamageID: true, unboxingAlignedID: true, unboxingMatchID: true,
}

var packingChecklistIDs = []string{packingVisibleID, packingIntactID, packingChainID, packingSealID}
var unboxingChecklistIDs = []string{unboxingSealID, unboxingToolID, unboxingTouchID, unboxingDamageID, unboxingAlignedID}

func unboxingChecklistIDsFor(index int) []string {
	if index <= 1 {
		return append([]string{}, unboxingChecklistIDs...)
	}
	ids := make([]string, 0, len(unboxingChecklistIDs))
	for _, id := range unboxingChecklistIDs {
		ids = append(ids, fmt.Sprintf("unboxing_%d_%s", index, strings.TrimPrefix(id, "unboxing_")))
	}
	return ids
}

func unboxingMatchIDFor(index int) string {
	if index <= 1 {
		return unboxingMatchID
	}
	return fmt.Sprintf("unboxing_%d_%s", index, strings.TrimPrefix(unboxingMatchID, "unboxing_"))
}

// expectedChecklistIDs lists the questions observeUserPrompt asks for this case, in the same order.
func expectedChecklistIDs(d *caseData) []string {
	var ids []string
	if d.packingVideo != "" {
		ids = append(ids, packingChecklistIDs...)
	}
	index := 0
	for _, evidence := range d.buyerEvidence {
		if evidence.Type != "video" || d.evidenceLabels[evidence.Name] == "" {
			continue
		}
		index++
		ids = append(append(ids, unboxingChecklistIDsFor(index)...), unboxingMatchIDFor(index))
	}
	return ids
}

func canonicalChecklistID(id string) (string, int, bool) {
	id = strings.TrimSpace(id)
	if checklistIDs[id] {
		if strings.HasPrefix(id, "unboxing_") {
			return id, 1, true
		}
		return id, 0, true
	}
	if !strings.HasPrefix(id, "unboxing_") {
		return "", 0, false
	}
	rest := strings.TrimPrefix(id, "unboxing_")
	parts := strings.SplitN(rest, "_", 2)
	if len(parts) != 2 {
		return "", 0, false
	}
	index, err := strconv.Atoi(parts[0])
	if err != nil || index < 2 {
		return "", 0, false
	}
	canonical := "unboxing_" + parts[1]
	if !checklistIDs[canonical] {
		return "", 0, false
	}
	return canonical, index, true
}

func isChecklistID(id string) bool {
	_, _, ok := canonicalChecklistID(id)
	return ok
}

func hasRecognizedChecklist(obs rules.Observation) bool {
	if obs.Video == nil {
		return false
	}
	for _, answer := range obs.Video.Checklist {
		if isChecklistID(strings.TrimSpace(answer.ID)) {
			return true
		}
	}
	return false
}

func normalizeVideoChecklist(obs *rules.Observation) {
	if obs == nil || obs.Video == nil {
		return
	}
	if len(obs.Video.Checklist) == 0 {
		obs.Video.Checklist = legacyChecklist(obs.Video)
	}
	validity := make(map[string]bool, len(obs.Video.Checklist))
	answers := make(map[string]rules.VideoChecklistAnswer, len(obs.Video.Checklist))
	order := append([]string{}, packingChecklistIDs...)
	seenOrder := make(map[string]bool, len(order))
	for _, id := range order {
		seenOrder[id] = true
	}
	for _, raw := range obs.Video.Checklist {
		canonical, index, ok := canonicalChecklistID(raw.ID)
		if !ok {
			continue
		}
		id := canonical
		if index > 1 {
			id = fmt.Sprintf("unboxing_%d_%s", index, strings.TrimPrefix(canonical, "unboxing_"))
		}
		raw.ID = id
		if !seenOrder[id] {
			order = append(order, id)
			seenOrder[id] = true
		}
		valid := raw.Jawaban == rules.VideoAnswerYes || raw.Jawaban == rules.VideoAnswerNo || raw.Jawaban == rules.VideoAnswerNotVisible
		if raw.Detik != nil && (math.IsNaN(*raw.Detik) || math.IsInf(*raw.Detik, 0) || *raw.Detik < 0) {
			valid = false
		}
		if raw.Jawaban == rules.VideoAnswerNotVisible {
			raw.Detik = nil
		} else if raw.Detik == nil {
			valid = false
		}
		if !valid {
			raw.Jawaban, raw.Detik = rules.VideoAnswerNotVisible, nil
		}
		if previous, exists := answers[id]; !exists || (!validity[id] && valid) {
			answers[id] = raw
			validity[id] = valid
		} else if exists && previous.Jawaban == rules.VideoAnswerNotVisible && raw.Jawaban != rules.VideoAnswerNotVisible {
			answers[id] = raw
			validity[id] = valid
		}
	}
	obs.Video.Checklist = obs.Video.Checklist[:0]
	for _, id := range order {
		if answer, ok := answers[id]; ok {
			obs.Video.Checklist = append(obs.Video.Checklist, answer)
		}
	}
	obs.Video.ChecklistValidity = validity
}

func legacyChecklist(video *rules.VideoObservation) []rules.VideoChecklistAnswer {
	out := make([]rules.VideoChecklistAnswer, 0, len(packingChecklistIDs)+len(unboxingChecklistIDs))
	if video.Packing != nil {
		p := video.Packing
		out = append(out,
			legacyAnswer(packingVisibleID, p.BarangTerlihatSebelumDimasukkan),
			legacyAnswer(packingIntactID, p.KondisiUtuh),
			legacyAnswer(packingChainID, p.SatuRekamanTanpaPotongan),
			legacyAnswer(packingSealID, p.KardusTersegelAkhir),
		)
	}
	if video.Unboxing != nil {
		u := video.Unboxing
		out = append(out,
			legacyAnswer(unboxingSealID, u.KardusTersegelAwal),
			legacyAnswer(unboxingToolID, rules.VideoAnswer{Jawaban: u.AlatPembuka.Jawaban, Detik: u.AlatPembuka.Detik}),
			legacyAnswer(unboxingTouchID, rules.VideoAnswer{Jawaban: u.AlatPembuka.MenyentuhIsi, Detik: u.AlatPembuka.Detik}),
			legacyAnswer(unboxingDamageID, u.KerusakanPertama),
			legacyAnswer(unboxingAlignedID, u.KerusakanSejalur),
		)
	}
	return out
}

func legacyAnswer(id string, answer rules.VideoAnswer) rules.VideoChecklistAnswer {
	var at *float64
	if seconds, ok := timestampSeconds(answer.Detik); secondsValid(seconds, ok) {
		at = &seconds
	}
	return rules.VideoChecklistAnswer{ID: id, Jawaban: answer.Jawaban, Detik: at}
}

func secondsValid(seconds float64, ok bool) bool { return ok && seconds >= 0 }

func sanitizeVideoChecklistTimestamps(obs *rules.Observation, d *caseData) {
	if obs == nil || obs.Video == nil {
		return
	}
	normalizeVideoChecklist(obs)
	for i := range obs.Video.Checklist {
		answer := &obs.Video.Checklist[i]
		if answer.Jawaban == rules.VideoAnswerNotVisible || answer.Detik == nil {
			answer.Detik = nil
			continue
		}
		name := observedVideoNameForChecklist(d, answer.ID)
		if duration, known := d.videoDurations[name]; known && (!d.observedEvidence[name] || *answer.Detik >= duration) {
			answer.Jawaban, answer.Detik = rules.VideoAnswerNotVisible, nil
			obs.Video.ChecklistValidity[answer.ID] = false
		}
	}
}

func checklistVideoIndex(id string) int {
	_, index, ok := canonicalChecklistID(id)
	if !ok || strings.HasPrefix(id, "packing_") {
		return 0
	}
	return index
}

func observedVideoNameForChecklist(d *caseData, id string) string {
	if strings.HasPrefix(id, "packing_") {
		return observedVideoName(d, "video packing")
	}
	index := checklistVideoIndex(id)
	videos := observedBuyerVideos(d)
	if index < 1 || index > len(videos) {
		return ""
	}
	return videos[index-1].name
}

type observedBuyerVideo struct {
	name  string
	label string
}

func observedBuyerVideos(d *caseData) []observedBuyerVideo {
	videos := make([]observedBuyerVideo, 0, len(d.buyerEvidence))
	for _, evidence := range d.buyerEvidence {
		if evidence.Type == "video" && d.observedEvidence[evidence.Name] {
			videos = append(videos, observedBuyerVideo{name: evidence.Name, label: d.evidenceLabels[evidence.Name]})
		}
	}
	return videos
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

type incompleteVideoChecklistError struct{ err error }

func (e *incompleteVideoChecklistError) Error() string {
	return "checklist video tidak lengkap: " + e.err.Error()
}
func (e *incompleteVideoChecklistError) Unwrap() error { return e.err }

func validateObservedVideoChecklist(d *caseData, obs rules.Observation) error {
	packing, unboxing := requiredVideoChecklist(d)
	if !packing && !unboxing {
		return nil
	}
	if !hasRecognizedChecklist(obs) {
		return &incompleteVideoChecklistError{err: fmt.Errorf("checklist tidak ada")}
	}
	return nil
}

func isIncompleteVideoChecklist(err error) bool {
	var target *incompleteVideoChecklistError
	return err != nil && errors.As(err, &target)
}

func videoChecklistFollowUpPrompt(d *caseData) string {
	b := strings.Builder{}
	b.WriteString("Checklist video belum lengkap. Jawab ulang JSON dengan video.checklist sebagai array; setiap item wajib memiliki id, jawaban ya/tidak/tidak terlihat, dan detik angka atau null. Temuan bebas tetap isi di findings.")
	if d.packingObserved() {
		b.WriteString(" ID packing: packing_barang_terlihat, packing_kondisi_utuh, packing_satu_rekaman, packing_tersegel_akhir.")
	}
	for index, video := range observedBuyerVideos(d) {
		b.WriteString(fmt.Sprintf(" ID unboxing %s: %s.", video.label, strings.Join(append(unboxingChecklistIDsFor(index+1), unboxingMatchIDFor(index+1)), ", ")))
	}
	return b.String()
}

func neutralObservationAfterChecklistFailure(d *caseData, obs rules.Observation) rules.Observation {
	normalizeVideoChecklist(&obs)
	mapVideoChecklistFindings(d, &obs)
	if len(obs.Findings) == 0 {
		appendNeutralVideoFindings(d, &obs)
	}
	obs.Confidence = 0
	return obs
}

func appendNeutralVideoFindings(d *caseData, obs *rules.Observation) {
	if d.packingObserved() {
		obs.Findings = append(obs.Findings, rules.Finding{Side: "neutral", Text: "Video packing belum cukup terlihat untuk menarik kesimpulan.", Source: "video packing", Clarity: "low"})
	}
	for _, video := range observedBuyerVideos(d) {
		if video.label == "" {
			continue
		}
		obs.Findings = append(obs.Findings, rules.Finding{Side: "neutral", Text: "Video unboxing belum cukup terlihat untuk menarik kesimpulan.", Source: video.label, Clarity: "low"})
	}
	if len(obs.Findings) == 0 {
		obs.Findings = append(obs.Findings, rules.Finding{Side: "neutral", Text: "Data retur tersedia untuk diperiksa.", Source: "data retur", Clarity: "low"})
	}
}

func answerFor(obs *rules.Observation, id string) (rules.VideoChecklistAnswer, bool) {
	if obs == nil || obs.Video == nil {
		return rules.VideoChecklistAnswer{}, false
	}
	for _, answer := range obs.Video.Checklist {
		if answer.ID == id {
			return answer, true
		}
	}
	return rules.VideoChecklistAnswer{}, false
}

func checklistComplete(obs *rules.Observation, ids []string) bool {
	if obs == nil || obs.Video == nil {
		return false
	}
	for _, id := range ids {
		if _, ok := answerFor(obs, id); !ok || !obs.Video.ChecklistValidity[id] {
			return false
		}
	}
	return true
}

func checklistPresent(obs *rules.Observation, ids []string) bool {
	for _, id := range ids {
		if _, ok := answerFor(obs, id); ok {
			return true
		}
	}
	return false
}

func checklistFindingSource(label string, answer rules.VideoChecklistAnswer) string {
	if answer.Detik != nil {
		return label + ", detik " + formatChecklistSecond(*answer.Detik)
	}
	return label
}

func formatChecklistSecond(seconds float64) string {
	whole := int(math.Floor(seconds))
	return fmt.Sprintf("%02d:%02d", whole/60, whole%60)
}

func mapVideoChecklistFindings(d *caseData, obs *rules.Observation) {
	if obs == nil || obs.Video == nil {
		return
	}
	normalizeVideoChecklist(obs)
	if d.packingObserved() && checklistPresent(obs, packingChecklistIDs) {
		f := mapPackingChecklist(obs)
		if checklistComplete(obs, packingChecklistIDs) {
			keepVideoFindings(d, obs, "video packing", f)
		}
		obs.Findings = append(obs.Findings, f)
	}
	for index, video := range observedBuyerVideos(d) {
		ids := unboxingChecklistIDsFor(index + 1)
		if video.label == "" {
			continue
		}
		mapItemMismatch(d, obs, video.label, unboxingMatchIDFor(index+1))
		if !checklistPresent(obs, ids) {
			continue
		}
		f := mapUnboxingChecklist(obs, video.label, ids)
		if checklistComplete(obs, ids) {
			keepVideoFindings(d, obs, video.label, f)
		}
		obs.Findings = append(obs.Findings, f)
	}
}

const itemMismatchText = "Barang yang keluar dari paket terlihat berbeda dari pesanan."

// mapItemMismatch reports that the buyer video shows another item than the one ordered. It counts for the
// buyer only when the claim is about the item itself, not about damage.
func mapItemMismatch(d *caseData, obs *rules.Observation, label, id string) {
	kept := obs.Findings[:0]
	for _, finding := range obs.Findings {
		if finding.Text != itemMismatchText || !strings.HasPrefix(finding.Source, label) {
			kept = append(kept, finding) // the mapping can run twice
		}
	}
	obs.Findings = kept
	answer, ok := answerFor(obs, id)
	if !ok || answer.Jawaban != rules.VideoAnswerNo {
		return
	}
	side := "neutral"
	if reason := d.detail.Reason; reason == "MISSING_ITEM" || reason == "WRONG_ITEM" {
		side = "buyer"
	}
	obs.Findings = append(obs.Findings, rules.Finding{Side: side, Text: itemMismatchText, Source: checklistFindingSource(label, answer), Clarity: "high"})
}

// keepVideoFindings keeps what the model saw in a video, normally as neutral context. The checklist decides
// which side a video supports, but details such as a different item color must still reach the seller.
func keepVideoFindings(d *caseData, obs *rules.Observation, label string, mapped rules.Finding) {
	kept := obs.Findings[:0]
	for _, finding := range obs.Findings {
		if strings.Contains(strings.ToLower(finding.Source), strings.ToLower(label)) {
			if finding.Text == mapped.Text {
				continue // the mapping can run twice
			}
			// The checklist settles damage. What is missing or different is only in these sentences, so there a
			// buyer-side observation keeps its side; it can weaken a dispute but never support the seller.
			reason := d.detail.Reason
			if finding.Side != "buyer" || (reason != "MISSING_ITEM" && reason != "WRONG_ITEM") {
				finding.Side = "neutral"
			}
		}
		kept = append(kept, finding)
	}
	obs.Findings = kept
}

func mapPackingChecklist(obs *rules.Observation) rules.Finding {
	visible, _ := answerFor(obs, packingVisibleID)
	intact, _ := answerFor(obs, packingIntactID)
	chain, _ := answerFor(obs, packingChainID)
	seal, _ := answerFor(obs, packingSealID)
	side, clarity, text, at := "neutral", "low", "", intact
	switch {
	case intact.Jawaban == rules.VideoAnswerNo:
		side, clarity, text, at = "buyer", "high", "Video packing memperlihatkan barang rusak atau kurang sebelum dikirim.", intact
	case visible.Jawaban == rules.VideoAnswerYes && intact.Jawaban == rules.VideoAnswerYes && chain.Jawaban == rules.VideoAnswerYes && seal.Jawaban == rules.VideoAnswerYes:
		side, clarity, text, at = "seller", "high", "Video packing memperlihatkan barang utuh dan kardus tersegel di akhir.", intact
	default:
		text, at = weakPackingText(visible, intact, chain, seal)
	}
	return rules.Finding{Side: side, Text: text, Source: checklistFindingSource("video packing", at), Clarity: clarity}
}

// weakPackingText names every requirement the packing video misses, so the seller knows what to record next time.
func weakPackingText(visible, intact, chain, seal rules.VideoChecklistAnswer) (string, rules.VideoChecklistAnswer) {
	var missing []string
	at := intact
	for _, part := range []struct {
		answer         rules.VideoChecklistAnswer
		no, notVisible string
	}{
		{visible, "barang tidak terlihat jelas sebelum dimasukkan", "barang tidak terlihat jelas sebelum dimasukkan"},
		{intact, "kondisi barang tidak terlihat jelas", "kondisi barang tidak terlihat jelas"},
		{chain, "rekamannya terpotong", "tidak terlihat apakah rekamannya utuh tanpa potongan"},
		{seal, "kardus tidak tersegel di akhir", "segel kardus di akhir tidak terlihat"},
	} {
		if part.answer.Jawaban == rules.VideoAnswerYes {
			continue
		}
		reason := part.notVisible
		if part.answer.Jawaban == rules.VideoAnswerNo {
			reason = part.no
		}
		if len(missing) == 0 || (at.Detik == nil && part.answer.Detik != nil) {
			at = part.answer
		}
		missing = append(missing, reason)
	}
	return "Video packing belum cukup kuat: " + strings.Join(missing, ", ") + ".", at
}

func mapUnboxingChecklist(obs *rules.Observation, label string, ids []string) rules.Finding {
	if len(ids) != len(unboxingChecklistIDs) {
		ids = unboxingChecklistIDs
	}
	damage, _ := answerFor(obs, ids[3])
	setVideoItemFromDamageAnswer(obs, damage)
	return unboxingFinding(obs, label, ids)
}

func unboxingFinding(obs *rules.Observation, label string, ids []string) rules.Finding {
	if len(ids) != len(unboxingChecklistIDs) {
		ids = unboxingChecklistIDs
	}
	sealed, _ := answerFor(obs, ids[0])
	tool, _ := answerFor(obs, ids[1])
	touch, _ := answerFor(obs, ids[2])
	damage, _ := answerFor(obs, ids[3])
	aligned, _ := answerFor(obs, ids[4])
	side, clarity, text, at := "neutral", "low", "Hubungan alat pembuka dengan kerusakan belum terlihat cukup jelas.", aligned
	switch {
	case sealed.Jawaban == rules.VideoAnswerNo:
		// An open package proves nothing about when the damage happened, so it favors neither side.
		text, at = "Kardus sudah terbuka di awal video, jadi kondisi sebelum dibuka tidak terlihat.", sealed
	case tool.Jawaban == rules.VideoAnswerYes && touch.Jawaban == rules.VideoAnswerYes && damage.Jawaban == rules.VideoAnswerYes && aligned.Jawaban == rules.VideoAnswerYes:
		side, clarity, text, at = "seller", "high", "Alat pembuka menyentuh isi dan kerusakan terlihat sejalur dengan alat.", aligned
	case sealed.Jawaban == rules.VideoAnswerYes && damage.Jawaban == rules.VideoAnswerYes && (tool.Jawaban == rules.VideoAnswerNo || touch.Jawaban == rules.VideoAnswerNo):
		side, clarity, text, at = "buyer", "high", "Kardus masih tersegel saat mulai dibuka dan kerusakan terlihat tanpa sentuhan alat.", damage
	case tool.Jawaban == rules.VideoAnswerYes && touch.Jawaban != rules.VideoAnswerYes:
		text, at = "Alat pembuka terlihat, tetapi sentuhan ke isi tidak terlihat cukup jelas.", tool
	case sealed.Jawaban == rules.VideoAnswerNotVisible && tool.Jawaban == rules.VideoAnswerNotVisible && touch.Jawaban == rules.VideoAnswerNotVisible && damage.Jawaban == rules.VideoAnswerNotVisible && aligned.Jawaban == rules.VideoAnswerNotVisible:
		text, at = "Kondisi awal, alat pembuka, dan kerusakan tidak terlihat cukup jelas.", sealed
	}
	return rules.Finding{Side: side, Text: text, Source: checklistFindingSource(label, at), Clarity: clarity}
}

// setVideoItemFromDamageAnswer records visible damage. "No damage" is not recorded as an item in good condition:
// it does not say that the item the buyer misses is in the picture (R14).
func setVideoItemFromDamageAnswer(obs *rules.Observation, damage rules.VideoChecklistAnswer) {
	if obs == nil || obs.Video == nil || damage.Jawaban != rules.VideoAnswerYes {
		return
	}
	item := rules.VideoItem{Nama: "Barang", Terlihat: "ya", Kondisi: "rusak"}
	if damage.Detik != nil {
		item.Detik = formatChecklistSecond(*damage.Detik)
	}
	obs.Video.Barang = append(obs.Video.Barang, item)
}
