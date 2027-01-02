package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/rules"
	"saksiretur/internal/app/store"
)

// A piped video could not be seeked once it was larger than ffmpeg's probe buffer, so phone-sized clips failed.
func TestExtractVideoFramesReadsLargeVideo(t *testing.T) {
	video := syntheticVideo(t)
	dir := t.TempDir()
	frames, err := extractVideoFrames(context.Background(), video, dir, "frame-uji")
	if err != nil || len(frames) != len(framePoints) {
		t.Fatalf("frames=%v err=%v (video %d byte)", frames, err, len(video))
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*-input")); len(left) != 0 {
		t.Fatalf("berkas sementara tertinggal: %v", left)
	}
}

// The dispute gate needs a frame for each cited moment, also when it lies past the opening preview.
func TestAddCitedFramesCoversFindings(t *testing.T) {
	video := syntheticVideo(t) // 12 seconds
	a := &Analyzer{MediaDir: t.TempDir()}
	d := &caseData{packingVideo: "packing.mp4", evidence: map[string][]byte{"packing.mp4": video, "buyer.mp4": video},
		hashes: map[string]string{"packing.mp4": "aaaaaaaaaaaaaa", "buyer.mp4": "bbbbbbbbbbbbbb"},
		frames: []videoFrame{{Name: "awal.jpg", At: "0:01", Source: "seller"}}}
	d.buyerEvidence = append(d.buyerEvidence, returns.EvidenceFile{Name: "buyer.mp4", Type: "video"})
	a.addCitedFrames(context.Background(), d, "R-01", []rules.Finding{
		{Source: "video packing, detik 00:01"}, // already in the preview
		{Source: "video packing, detik 00:09"},
		{Source: "video packing, detik 00:09"},
		{Source: "video packing, detik 00:12"}, // very end of the clip
		{Source: "video unboxing pembeli, detik 00:05"},
		{Source: "foto pembeli 1"},
	})
	got := map[string]bool{}
	for _, f := range d.frames[1:] {
		got[f.Source+" "+f.At] = true
		if _, err := os.Stat(filepath.Join(a.MediaDir, "frames", "R-01", f.Name)); err != nil {
			t.Error(err)
		}
	}
	if len(d.frames) != 4 || !got["seller 00:09"] || !got["seller 00:12"] || !got["buyer 00:05"] {
		t.Fatalf("frames=%+v", d.frames)
	}
	for _, f := range frameEvidence(store.Case{ID: "R-01"}, d, citedFindings([]byte(`{"findings":[{"at":"00:09","video":"seller"}]}`))) {
		m := f.(map[string]any)
		if want := m["t"] == "00:09" && m["source"] == "seller"; m["referenced"] != want {
			t.Errorf("referenced %v: %v", m["t"], m["referenced"])
		}
	}
}

func syntheticVideo(t *testing.T) []byte {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg tidak terpasang")
	}
	encoder, err := availableH264Encoder(context.Background())
	if err != nil {
		t.Skip(err)
	}
	source := filepath.Join(t.TempDir(), "besar.mp4")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=12",
		"-c:v", encoder, "-b:v", "12M", "-pix_fmt", "yuv420p", "-y", source).CombinedOutput(); err != nil {
		t.Fatalf("buat video: %v\n%s", err, out)
	}
	video, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	return video
}
