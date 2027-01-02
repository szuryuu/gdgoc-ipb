package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A piped video could not be seeked once it was larger than ffmpeg's probe buffer, so phone-sized clips failed.
func TestExtractVideoFramesReadsLargeVideo(t *testing.T) {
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
	dir := t.TempDir()
	frames, err := extractVideoFrames(context.Background(), video, dir, "frame-uji")
	if err != nil || len(frames) != len(framePoints) {
		t.Fatalf("frames=%v err=%v (video %d byte)", frames, err, len(video))
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*-input")); len(left) != 0 {
		t.Fatalf("berkas sementara tertinggal: %v", left)
	}
}
