package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/genai"

	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/rules"
	"saksiretur/internal/app/store"
)

func TestVideoObservationUsesMediumResolutionAndPerCallTimeouts(t *testing.T) {
	fm := &fakeModel{}
	h := newHarness(t, fm)
	h.a.CallTimeout = 0
	h.a.Video = &fakeVideo{}
	h.a.VideoModel = "gemini-video-palsu"
	h.seedCase("R-01", "ITEM_DAMAGED", 89000, "retak", []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}})
	fm.script = func(n int, _ []*genai.Content) (*genai.GenerateContentResponse, error) {
		switch n {
		case 1:
			return genToolCall("evidence.open_buyer_evidence", map[string]any{"name": "video unboxing pembeli"}), nil
		case 2:
			return genText(unboxingObservationJSON(0.9, completeUnboxing(rules.VideoAnswerYes), rules.Finding{Side: "neutral", Text: "Data retur tersedia.", Source: "data retur", Clarity: "low"})), nil
		default:
			return genText(explJSON("accept", "Video pembeli memperlihatkan retak yang jelas.")), nil
		}
	}
	h.run()
	if len(fm.configs) < 1 || fm.configs[0].MediaResolution != genai.MediaResolutionMedium {
		t.Fatalf("media resolution observasi video = %#v, mau MEDIUM", fm.configs[0].MediaResolution)
	}
	if fm.configs[0].ThinkingConfig == nil || fm.configs[0].ThinkingConfig.ThinkingLevel != genai.ThinkingLevelLow {
		t.Fatalf("thinking observasi video = %#v, mau LOW", fm.configs[0].ThinkingConfig)
	}
	if len(fm.timeouts) < 3 {
		t.Fatalf("timeout tercatat %d, mau minimal 3: %v", len(fm.timeouts), fm.timeouts)
	}
	if fm.timeouts[0] < 170*time.Second || fm.timeouts[0] > 180*time.Second {
		t.Fatalf("timeout observe_video %.1fs, mau 180s", fm.timeouts[0].Seconds())
	}
	last := fm.timeouts[len(fm.timeouts)-1]
	if last < 80*time.Second || last > 90*time.Second {
		t.Fatalf("timeout explain %.1fs, mau 90s", last.Seconds())
	}
}

func TestVideo504SchedulesBusyRetryWithoutConsumingAnotherQuota(t *testing.T) {
	fm := &fakeModel{script: func(int, []*genai.Content) (*genai.GenerateContentResponse, error) {
		return nil, &genai.APIError{Code: 504, Status: "DEADLINE_EXCEEDED", Message: "deadline exceeded"}
	}}
	h := newHarness(t, fm)
	h.a.VideoModel = "gemini-video-palsu"
	h.seedCase("R-01", "ITEM_DAMAGED", 89000, "retak", []returns.EvidenceFile{{Name: "unboxing.mp4", Type: "video"}})
	h.run()
	c := h.getCase("R-01")
	if c.Status != "checking" {
		t.Fatalf("status sesudah 504 awal %s, mau checking", c.Status)
	}
	if !strings.HasPrefix(c.CheckError.String, "Pemeriksa sedang sibuk. Dicoba lagi otomatis sekitar pukul ") {
		t.Fatalf("pesan busy tidak terlihat: %q", c.CheckError.String)
	}
	usage, err := store.New(h.pool).CountMonthlyChecks(context.Background(), h.shop)
	if err != nil || usage.Used != 1 {
		t.Fatalf("job delayed harus mempertahankan satu reservasi idempoten: used=%d err=%v", usage.Used, err)
	}
	if _, err := h.pool.Exec(context.Background(), "UPDATE agent_runs SET next_at = now() WHERE shop_id = $1 AND case_id = $2", h.shop, "R-01"); err != nil {
		t.Fatal(err)
	}
	h.q.Enqueue(context.Background(), h.shop)
	if !h.q.claimAndRun(context.Background()) {
		t.Fatal("retry 504 tidak diklaim")
	}
	if got := h.getCase("R-01").Status; got != "check_failed" {
		t.Fatalf("status sesudah batas retry %s, mau check_failed", got)
	}
	if !strings.Contains(h.getCase("R-01").CheckError.String, "Pemeriksa sedang sibuk") {
		t.Fatalf("pesan terminal tidak jujur: %q", h.getCase("R-01").CheckError.String)
	}
	usage, err = store.New(h.pool).CountMonthlyChecks(context.Background(), h.shop)
	if err != nil || usage.Used != 0 {
		t.Fatalf("retry 504 terminal memakai kuota: used=%d err=%v", usage.Used, err)
	}
}

func Test504IsRetryableModelError(t *testing.T) {
	if !IsRetryableModelError(&genai.APIError{Code: 504, Status: "DEADLINE_EXCEEDED"}) {
		t.Fatal("504 DEADLINE_EXCEEDED harus retryable")
	}
	if !IsRetryableModelError(errors.New("Error 504 DEADLINE_EXCEEDED")) {
		t.Fatal("teks 504 DEADLINE_EXCEEDED harus retryable")
	}
}
