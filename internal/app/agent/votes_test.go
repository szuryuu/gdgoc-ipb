package agent

import (
	"testing"

	"saksiretur/internal/app/rules"
)

func voteObservation(claim, chain string, at float64) rules.Observation {
	checks := packingChecklist(rules.VideoAnswerYes)
	checks[2].Jawaban, checks[2].Detik = chain, &at
	o := rules.Observation{ClaimStatus: claim, Video: &rules.VideoObservation{Checklist: checks}}
	normalizeVideoChecklist(&o)
	return o
}

func TestMajorityDecidesWhatPackingProves(t *testing.T) {
	yes, no, unseen := rules.VideoAnswerYes, rules.VideoAnswerNo, rules.VideoAnswerNotVisible
	for name, tc := range map[string]struct {
		votes  [3]string
		strong bool
	}{
		"satu ragu":     {[3]string{unseen, yes, yes}, true},
		"dua ragu":      {[3]string{yes, unseen, unseen}, false},
		"dua menolak":   {[3]string{yes, no, unseen}, false},
		"semua sepakat": {[3]string{yes, yes, yes}, true},
	} {
		obs := voteObservation("supported", tc.votes[0], 3)
		applyVotes(&obs, []rules.Observation{voteObservation("refuted", tc.votes[1], 5), voteObservation("refuted", tc.votes[2], 7)})
		if got := mapPackingChecklist(&obs); (got.Side == "seller") != tc.strong {
			t.Errorf("%s: %+v", name, got)
		}
		if obs.ClaimStatus != "refuted" {
			t.Errorf("%s: claim_status %s, mau suara terbanyak", name, obs.ClaimStatus)
		}
	}
}

// Each ballot doubts another question, so no ballot saw complete evidence and neither may the result.
func TestVotesNeverCombineWeakBallotsIntoStrongEvidence(t *testing.T) {
	ballot := func(doubt int) rules.Observation {
		checks := packingChecklist(rules.VideoAnswerYes)
		checks[doubt].Jawaban, checks[doubt].Detik = rules.VideoAnswerNotVisible, nil
		o := rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
		normalizeVideoChecklist(&o)
		return o
	}
	obs := ballot(0)
	applyVotes(&obs, []rules.Observation{ballot(1), ballot(2)})
	if got := mapPackingChecklist(&obs); got.Side != "neutral" {
		t.Fatalf("bukti kuat palsu: %+v", got)
	}
}

func TestVotesOnUnboxingAndItemMatch(t *testing.T) {
	at := 37.0
	ballot := func(match string) rules.Observation {
		checks := append(unboxingChecklist(rules.VideoAnswerYes), checklist(unboxingMatchID, match, &at))
		o := rules.Observation{Video: &rules.VideoObservation{Checklist: checks}}
		normalizeVideoChecklist(&o)
		return o
	}
	obs := ballot(rules.VideoAnswerYes)
	applyVotes(&obs, []rules.Observation{ballot(rules.VideoAnswerNo), ballot(rules.VideoAnswerNo)})
	if got, _ := answerFor(&obs, unboxingMatchID); got.Jawaban != rules.VideoAnswerNo {
		t.Fatalf("barang beda kalah suara: %+v", got)
	}
	if !checklistComplete(&obs, unboxingChecklistIDs) || checklistPresent(&obs, packingChecklistIDs) {
		t.Fatalf("checklist %+v", obs.Video.Checklist)
	}
}

func TestVotesFillMissingChecklistAndKeepOriginalWhenAlone(t *testing.T) {
	obs := rules.Observation{ClaimStatus: "supported"}
	applyVotes(&obs, []rules.Observation{voteObservation("supported", rules.VideoAnswerYes, 3), voteObservation("supported", rules.VideoAnswerYes, 4)})
	if !checklistComplete(&obs, packingChecklistIDs) {
		t.Fatalf("checklist kosong tidak diisi: %+v", obs.Video)
	}
	alone := voteObservation("supported", rules.VideoAnswerYes, 3)
	applyVotes(&alone, nil)
	if got, _ := answerFor(&alone, packingChainID); got.Jawaban != rules.VideoAnswerYes {
		t.Fatalf("jawaban tunggal berubah: %+v", got)
	}
}
