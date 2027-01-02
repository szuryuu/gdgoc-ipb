package agent

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/genai"

	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/rules"
	"saksiretur/internal/app/store"
)

func TestClaimTieIsUnverifiableWhateverTheOrder(t *testing.T) {
	S, R, U := "supported", "refuted", "unverifiable_from_video"
	for _, order := range [][3]string{{S, R, U}, {R, S, U}, {U, S, R}} {
		_, obs := auditDecide("WRONG_ITEM", auditBallot(order[0], "weak"), auditBallot(order[1], "weak"), auditBallot(order[2], "weak"))
		if obs.ClaimStatus != U {
			t.Errorf("%v -> %s, mau %s", order, obs.ClaimStatus, U)
		}
	}
	a, _ := auditDecide("MISSING_ITEM", auditBallot(S, "strong"), auditBallot(R, "strong"), auditBallot(U, "strong"))
	b, _ := auditDecide("MISSING_ITEM", auditBallot(R, "strong"), auditBallot(S, "strong"), auditBallot(U, "strong"))
	if a.Option != b.Option || a.Confidence != b.Confidence {
		t.Fatalf("urutan suara mengubah saran: %s/%s vs %s/%s", a.Option, a.Confidence, b.Option, b.Confidence)
	}
}

func TestClaimKeepsItsQuestionFromTheSameBallot(t *testing.T) {
	first := auditBallot("supported", "weak")
	second := auditBallot("unverifiable_from_video", "weak")
	second.MissingEvidence, second.SuggestedQuestion = "video unit barang", "Boleh kirim video unit?"
	_, obs := auditDecide("MISSING_ITEM", first, second, second)
	if obs.ClaimStatus != "unverifiable_from_video" || obs.SuggestedQuestion == "" || obs.MissingEvidence == "" {
		t.Fatalf("pertanyaan hilang: %+v", obs)
	}
	if buyerQuestion(store.Case{Title: "Pembeli bilang kurang"}, obs) == nil {
		t.Fatal("pertanyaan ke pembeli tidak dibuat")
	}

	// The majority says refuted: ballot 1's question belongs to a losing status and must not survive.
	lone := auditBallot("unverifiable_from_video", "weak")
	lone.MissingEvidence, lone.SuggestedQuestion = "video unit barang", "Boleh kirim video unit?"
	_, obs = auditDecide("MISSING_ITEM", lone, auditBallot("refuted", "weak"), auditBallot("refuted", "weak"))
	if obs.ClaimStatus != "refuted" || obs.MissingEvidence != "" || obs.SuggestedQuestion != "" {
		t.Fatalf("status dan pertanyaan tercampur: %+v", obs)
	}
}

func TestSplitBallotsCapConfidence(t *testing.T) {
	agree, obs := auditDecide("MISSING_ITEM", auditBallot("refuted", "strong"), auditBallot("refuted", "strong"), auditBallot("refuted", "strong"))
	if agree.Option != "dispute" || agree.Confidence != "high" || obs.VotesSplit {
		t.Fatalf("sepakat: %s/%s split=%v", agree.Option, agree.Confidence, obs.VotesSplit)
	}
	split, obs := auditDecide("MISSING_ITEM", auditBallot("refuted", "strong"), auditBallot("refuted", "strong"), auditBallot("refuted", "damaged"))
	if split.Option != "dispute" || split.Confidence != "low" || !obs.VotesSplit {
		t.Fatalf("tidak sepakat: %s/%s split=%v", split.Option, split.Confidence, obs.VotesSplit)
	}
	// A different claim_status or one unsure ballot does not contradict the packing video.
	for name, third := range map[string]rules.Observation{"klaim beda": auditBallot("unverifiable_from_video", "strong"), "ragu": auditBallot("refuted", "weak")} {
		got, obs := auditDecide("MISSING_ITEM", auditBallot("refuted", "strong"), auditBallot("refuted", "strong"), third)
		if got.Option != "dispute" || got.Confidence == "low" || obs.VotesSplit {
			t.Errorf("%s: %s/%s split=%v", name, got.Option, got.Confidence, obs.VotesSplit)
		}
	}
	if o, err := parseObservation(`{"findings":[{"side":"neutral","text":"Data retur tersedia.","source":"data retur","clarity":"low"}],"confidence":0.5,"claim_status":"refuted","votes_split":true}`, false); err != nil || o.VotesSplit {
		t.Fatalf("model tidak boleh mengisi votes_split: %+v %v", o, err)
	}
}

func videoVoteHarness(t *testing.T, vote func(n int) (*genai.GenerateContentResponse, error)) (*harness, *fakeModel) {
	fm := &fakeModel{}
	h := newHarness(t, fm)
	h.a.Video = &fakeVideo{}
	h.a.VideoModel = "gemini-video-palsu"
	h.a.VideoVotes = 3
	h.seedCase("R-01", "ITEM_DAMAGED", 89000, "retak", []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}})
	final := genText(unboxingObservationJSON(0.9, completeUnboxing(rules.VideoAnswerYes), rules.Finding{Side: "neutral", Text: "Data retur tersedia.", Source: "data retur", Clarity: "low"}))
	fm.script = func(n int, _ []*genai.Content) (*genai.GenerateContentResponse, error) {
		switch {
		case n == 1:
			return genToolCall("evidence.open_buyer_evidence", map[string]any{"name": "video unboxing pembeli"}), nil
		case n == 2:
			return final, nil
		default:
			if resp, err := vote(n); resp != nil || err != nil {
				if resp == nil && err == nil {
					return final, nil
				}
				return resp, err
			}
			return genText(explJSON("accept", "Video pembeli memperlihatkan retak yang jelas.")), nil
		}
	}
	return h, fm
}

func analyzeResult(h *harness) string {
	for _, s := range h.trace("R-01") {
		if s.Kind == "analyze" && s.ResultRingkas.Valid {
			return s.ResultRingkas.String
		}
	}
	return ""
}

func TestVotesRunThroughCallModelAndFailuresShowInTrace(t *testing.T) {
	// Votes 1 and 2 of the fake are calls 3 and 4; a 429 gets one fast retry, then the vote is lost and no more are tried.
	busy := &genai.APIError{Code: 429, Status: "RESOURCE_EXHAUSTED", Message: "rate"}
	h, fm := videoVoteHarness(t, func(n int) (*genai.GenerateContentResponse, error) {
		if n == 3 || n == 4 {
			return nil, busy
		}
		return nil, nil
	})
	h.run()
	if got := h.getCase("R-01").Status; got != "needs_decision" {
		t.Fatalf("suara gagal tidak boleh menggagalkan kasus: %s", got)
	}
	if res := analyzeResult(h); !strings.Contains(res, "gagal") {
		t.Fatalf("kegagalan suara tidak tercatat di trace: %q", res)
	}
	video := 0
	for _, m := range fm.models {
		if m == "gemini-video-palsu" {
			video++
		}
	}
	if video != 4 { // observe, final, vote + its one fast retry; the second vote is not tried
		t.Fatalf("panggilan video %d, mau 4: %v", video, fm.models)
	}
}

func TestVotesAgreeingShowInTrace(t *testing.T) {
	h, fm := videoVoteHarness(t, func(n int) (*genai.GenerateContentResponse, error) {
		if n == 3 || n == 4 {
			return genText(unboxingObservationJSON(0.9, completeUnboxing(rules.VideoAnswerYes), rules.Finding{Side: "neutral", Text: "Data retur tersedia.", Source: "data retur", Clarity: "low"})), nil
		}
		return nil, nil
	})
	h.run()
	if res := analyzeResult(h); !strings.Contains(res, "3 kali") || !strings.Contains(res, "terbanyak") {
		t.Fatalf("trace: %q", res)
	}
	for _, i := range []int{2, 3} {
		if fm.configs[i].ToolConfig == nil || fm.configs[i].ToolConfig.FunctionCallingConfig.Mode != genai.FunctionCallingConfigModeNone {
			t.Fatalf("suara %d bukan jawaban final", i)
		}
	}
}

// Lost votes shrink the electorate; the answer left standing must not pass as unanimous, and a degraded result is
// never stored for reuse.
func TestLostVotesSplitAndAreNotCached(t *testing.T) {
	busy := &genai.APIError{Code: 429, Status: "RESOURCE_EXHAUSTED", Message: "rate"}
	h, _ := videoVoteHarness(t, func(n int) (*genai.GenerateContentResponse, error) {
		if n == 3 || n == 4 {
			return nil, busy
		}
		return nil, nil
	})
	h.run()
	if got := h.getCase("R-01").Status; got != "needs_decision" {
		t.Fatalf("status %s", got)
	}
	var cached int
	if err := h.pool.QueryRow(context.Background(), "SELECT count(*) FROM analysis_cache").Scan(&cached); err != nil {
		t.Fatal(err)
	}
	if cached != 0 {
		t.Fatalf("hasil dengan suara hilang tersimpan di cache: %d baris", cached)
	}
}

// Periksa ulang on identical evidence shows the stored result: the same evidence gives the same suggestion.
func TestRecheckIdenticalEvidenceUsesCache(t *testing.T) {
	h, fm := videoVoteHarness(t, func(n int) (*genai.GenerateContentResponse, error) {
		if n == 3 || n == 4 {
			return genText(unboxingObservationJSON(0.9, completeUnboxing(rules.VideoAnswerYes), rules.Finding{Side: "neutral", Text: "Data retur tersedia.", Source: "data retur", Clarity: "low"})), nil
		}
		return nil, nil
	})
	h.run()
	if got := h.getCase("R-01").Status; got != "needs_decision" {
		t.Fatalf("status awal %s", got)
	}
	ctx := context.Background()
	before := fm.calls()
	if err := h.q.RequeueCase(ctx, h.shop, "R-01"); err != nil {
		t.Fatal(err)
	}
	h.q.claimAndRun(ctx)
	if got := h.getCase("R-01").Status; got != "needs_decision" {
		t.Fatalf("status sesudah periksa ulang %s", got)
	}
	if fm.calls() != before {
		t.Fatalf("periksa ulang bukti identik memanggil model %d kali, mau 0", fm.calls()-before)
	}
}

// Helpers for the vote tests: ballots with a packing checklist of a given strength.
func auditCase(reason string) *caseData {
	d := &caseData{
		packingVideo:     "packing.mp4",
		buyerEvidence:    []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}},
		observedEvidence: map[string]bool{"packing.mp4": true, "unboxing.mp4": true},
		evidenceLabels:   map[string]string{"packing.mp4": "video packing", "unboxing.mp4": "video unboxing pembeli"},
	}
	d.detail.Reason = reason
	return d
}

// packing: strong = all yes; weak = chain not visible; damaged = intact no
func auditBallot(claim, packing string) rules.Observation {
	checks := packingChecklist(rules.VideoAnswerYes)
	switch packing {
	case "weak":
		checks[2].Jawaban, checks[2].Detik = rules.VideoAnswerNotVisible, nil
	case "damaged":
		checks[1].Jawaban = rules.VideoAnswerNo
	}
	un := unboxingChecklist(rules.VideoAnswerNotVisible)
	for i := range un {
		un[i].Detik = nil
	}
	checks = append(checks, un...)
	o := rules.Observation{ClaimStatus: claim, Video: &rules.VideoObservation{Checklist: checks}}
	normalizeVideoChecklist(&o)
	return o
}

// auditDecide runs ballots through the real pipeline: votes, checklist mapping, rules.
func auditDecide(reason string, ballots ...rules.Observation) (rules.Decision, rules.Observation) {
	d := auditCase(reason)
	obs := ballots[0]
	applyVotes(&obs, ballots[1:])
	mapVideoChecklistFindings(d, &obs)
	return rules.Evaluate(obs, rules.Case{ReasonCode: reason, ItemPrice: 1000, Qty: 1, VideoAvailable: true, BuyerVideoAvailable: true}), obs
}

func TestUnreadEvidenceIsNeverCached(t *testing.T) {
	d := &caseData{hashes: map[string]string{"a.mp4": "abc", "b.jpg": "def"}}
	if d.evidenceUnread() {
		t.Fatal("semua berkas terbaca dianggap gagal")
	}
	d.hashes["b.jpg"] = ""
	if !d.evidenceUnread() {
		t.Fatal("berkas gagal diambil tidak terdeteksi: hasilnya bisa terkunci di cache")
	}
}
