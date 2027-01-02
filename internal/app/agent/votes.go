package agent

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/genai"

	"saksiretur/internal/app/rules"
)

// A video model can answer the same question differently each time. For video cases the checklist is
// therefore asked several times and the majority answer counts; rules then see one stable checklist.

// voteSeed keeps the draws the same between checks of the same evidence. Gemini only promises best effort.
func voteSeed(n int) *int32 { return genai.Ptr(int32(101 + n)) }

// extraVotes repeats the final observation call, one call at a time through callModel: each vote gets the same
// quota handling and fast retry as the first answer and never runs beside another call of this case, so
// GEMINI_MAX_CONCURRENCY still holds. A failed vote never fails the check (the first answer is already valid),
// but it is counted so the trace can say so. After a vote the service refused, no further vote is tried.
func (a *Analyzer) extraVotes(r *runner, d *caseData, cfg *genai.GenerateContentConfig, contents []*genai.Content, step *TraceStep) (votes []rules.Observation, lost int) {
	if a.VideoVotes < 2 || !d.hasVideo() {
		return nil, 0
	}
	want := a.VideoVotes - 1
	for i := 0; i < want; i++ {
		voteCfg := *cfg
		voteCfg.Seed = voteSeed(i + 1)
		// The first answer was final JSON; a vote must be one too, not another tool round.
		voteCfg.ToolConfig = &genai.ToolConfig{FunctionCallingConfig: &genai.FunctionCallingConfig{Mode: genai.FunctionCallingConfigModeNone}}
		ctx, cancel := context.WithTimeout(r.ctx, a.callTimeout("observe_video"))
		voteRunner := *r
		voteRunner.ctx = ctx
		resp, err := a.callModel(&voteRunner, &voteCfg, contents, "observe_video", step)
		cancel()
		if err != nil {
			a.log().Warn("suara checklist gagal", "case", r.caseID, "vote", i+2, "err", err)
			return votes, want - len(votes)
		}
		obs, err := parseObservation(responseText(resp), d.packingObserved())
		if err != nil {
			a.log().Warn("suara checklist tidak sah", "case", r.caseID, "vote", i+2, "err", err)
			lost++
			continue
		}
		sanitizeObservationTimestamps(&obs, d)
		votes = append(votes, obs)
	}
	return votes, lost
}

// voteSummary is the trace line for a voted observation.
func voteSummary(votes []rules.Observation, lost int, split bool) string {
	n := len(votes) + 1
	switch {
	case len(votes) == 0:
		return fmt.Sprintf("Penilaian ulang video gagal (%d); dipakai satu jawaban saja.", lost)
	case lost > 0 && split:
		return fmt.Sprintf("Video dinilai %d kali (%d penilaian gagal); jawaban soal packing bertentangan, keyakinan dibatasi.", n, lost)
	case lost > 0:
		return fmt.Sprintf("Video dinilai %d kali (%d penilaian gagal); jawaban terbanyak yang dipakai.", n, lost)
	case split:
		return fmt.Sprintf("Video dinilai %d kali; jawaban soal packing bertentangan, keyakinan dibatasi.", n)
	default:
		return fmt.Sprintf("Video dinilai %d kali; jawaban terbanyak yang dipakai.", n)
	}
}

// applyVotes lets the ballots decide what each video proves. The questions about one video are kept together:
// mixing answers from different ballots could build strong evidence that no single ballot ever saw.
// VotesSplit records that ballots contradicted each other about the packing video, the evidence a dispute rests on.
// A ballot that is merely unsure is outvoted and does not count as a contradiction.
func applyVotes(obs *rules.Observation, votes []rules.Observation) {
	if len(votes) == 0 {
		return
	}
	ballots := append([]rules.Observation{*obs}, votes...)
	videos := 0
	for i := range ballots {
		if ballots[i].Video == nil {
			continue
		}
		for _, answer := range ballots[i].Video.Checklist {
			if _, index, ok := canonicalChecklistID(answer.ID); ok {
				videos = max(videos, index)
			}
		}
	}
	voteClaim(obs, ballots)

	checklist := voteBlock(ballots, packingChecklistIDs, func(o *rules.Observation) string {
		f := mapPackingChecklist(o)
		return f.Side + f.Clarity
	})
	obs.VotesSplit = packingContradicted(ballots)
	for index := 1; index <= videos; index++ {
		ids := unboxingChecklistIDsFor(index)
		checklist = append(checklist, voteBlock(ballots, ids, func(o *rules.Observation) string {
			f := unboxingFinding(o, "", ids)
			return f.Side + f.Clarity
		})...)
		match := unboxingMatchIDFor(index)
		checklist = append(checklist, voteBlock(ballots, []string{match}, func(o *rules.Observation) string {
			answer, _ := answerFor(o, match)
			return answer.Jawaban
		})...)
	}
	if len(checklist) == 0 {
		return
	}
	obs.Video = &rules.VideoObservation{Checklist: checklist}
	normalizeVideoChecklist(obs)
}

// voteClaim sets claim_status with the evidence and question that belong to it, all from one ballot. Without a
// majority the claim is unverifiable: the ballots disagree, so the video does not settle it.
func voteClaim(obs *rules.Observation, ballots []rules.Observation) {
	count := map[string]int{}
	for i := range ballots {
		count[ballots[i].ClaimStatus]++
	}
	claim := "unverifiable_from_video"
	for c, n := range count {
		if n*2 > len(ballots) { // a strict majority is unique
			claim = c
		}
	}
	var from *rules.Observation
	for i := range ballots {
		if ballots[i].ClaimStatus != claim {
			continue
		}
		if from == nil || (strings.TrimSpace(from.SuggestedQuestion) == "" && strings.TrimSpace(ballots[i].SuggestedQuestion) != "") {
			from = &ballots[i]
		}
	}
	obs.ClaimStatus, obs.MissingEvidence, obs.SuggestedQuestion = claim, "", ""
	if from != nil && claim == "unverifiable_from_video" {
		obs.MissingEvidence, obs.SuggestedQuestion = from.MissingEvidence, from.SuggestedQuestion
	}
}

// packingContradicted reports that one ballot saw proof for the seller and another saw proof against them.
func packingContradicted(ballots []rules.Observation) bool {
	sides := map[string]bool{}
	for i := range ballots {
		if checklistComplete(&ballots[i], packingChecklistIDs) {
			sides[mapPackingChecklist(&ballots[i]).Side] = true
		}
	}
	return sides["seller"] && sides["buyer"]
}

// voteBlock returns the answers of the earliest ballot whose conclusion has a majority. Ballots that did not
// answer every question of the block count against any conclusion. Without a majority nothing was seen.
func voteBlock(ballots []rules.Observation, ids []string, conclude func(*rules.Observation) string) []rules.VideoChecklistAnswer {
	count := map[string]int{}
	conclusions := make([]string, len(ballots))
	asked := false
	for i := range ballots {
		asked = asked || checklistPresent(&ballots[i], ids)
		if checklistComplete(&ballots[i], ids) {
			conclusions[i] = "=" + conclude(&ballots[i])
			count[conclusions[i]]++
		}
	}
	if !asked {
		return nil
	}
	out := make([]rules.VideoChecklistAnswer, 0, len(ids))
	for i := range ballots {
		if conclusions[i] == "" || count[conclusions[i]]*2 <= len(ballots) {
			continue
		}
		for _, id := range ids {
			answer, _ := answerFor(&ballots[i], id)
			out = append(out, answer)
		}
		return out
	}
	for _, id := range ids {
		out = append(out, rules.VideoChecklistAnswer{ID: id, Jawaban: rules.VideoAnswerNotVisible})
	}
	return out
}
