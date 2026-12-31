package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/returns"
)

// Sasaran pra-proses: sisi panjang <= 720, 15 fps, durasi sama, dan bitrate di sekitar targetnya. Ukuran relatif
// terhadap sumber tidak dipakai: bergantung pada encoder dan isi video sumber (libx264 vs libopenh264).
// Sumbernya testsrc2 (banyak detail), supaya batas bitrate benar-benar tercapai dan teruji.
func TestTranscodeVideoDownscalesAndPreservesDuration(t *testing.T) {
	dir := t.TempDir()
	input := makeSyntheticVideo(t, dir, "source.mp4", "testsrc2=size=1920x1080:rate=30:duration=30", "8M")
	originalInfo := probeVideo(t, input)
	prepared, err := transcodeVideo(context.Background(), mustReadFile(t, input), "source.mp4", dir)
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "prepared.mp4")
	if err := os.WriteFile(output, prepared, 0600); err != nil {
		t.Fatal(err)
	}
	preparedInfo := probeVideo(t, output)
	if max(originalInfo.width, originalInfo.height) != 1920 {
		t.Fatalf("video sintetis bukan 1080p: %dx%d", originalInfo.width, originalInfo.height)
	}
	if max(preparedInfo.width, preparedInfo.height) > 720 {
		t.Fatalf("sisi video hasil %dx%d > 720", preparedInfo.width, preparedInfo.height)
	}
	if preparedInfo.fps < 14.9 || preparedInfo.fps > 15.1 {
		t.Fatalf("fps hasil %.3f, mau 15", preparedInfo.fps)
	}
	if diff := preparedInfo.duration - originalInfo.duration; diff < -0.1 || diff > 0.1 {
		t.Fatalf("durasi berubah dari %.3fs menjadi %.3fs", originalInfo.duration, preparedInfo.duration)
	}
	target := targetBitrateKbps(t)
	kbps := float64(len(prepared)) * 8 / preparedInfo.duration / 1000
	if limit := target * 1.15; kbps > limit {
		t.Fatalf("bitrate hasil %.0f kbps > %.0f kbps (target %.0f + 15%%)", kbps, limit, target)
	}
	t.Logf("sumber %d byte; hasil %d byte, %dx%d, %.2f fps, %.1f dtk, %.0f kbps (target %.0f)",
		len(mustReadFile(t, input)), len(prepared), preparedInfo.width, preparedInfo.height, preparedInfo.fps, preparedInfo.duration, kbps, target)
}

// targetBitrateKbps membaca -b:v dari perintah yang sungguh dijalankan, jadi tes ikut berubah bila targetnya diubah.
func targetBitrateKbps(t *testing.T) float64 {
	t.Helper()
	args := transcodeArgs("libx264", "in.mp4", "out.mp4")
	for i, a := range args {
		if a == "-b:v" && i+1 < len(args) {
			v, err := strconv.ParseFloat(strings.TrimSuffix(args[i+1], "k"), 64)
			if err != nil || !strings.HasSuffix(args[i+1], "k") {
				t.Fatalf("-b:v %q bukan satuan k", args[i+1])
			}
			return v
		}
	}
	t.Fatal("transcodeArgs tidak memuat -b:v")
	return 0
}

func TestTranscodeVideoAppliesRotation(t *testing.T) {
	dir := t.TempDir()
	raw := makeSyntheticVideo(t, dir, "raw.mp4", "testsrc=size=640x360:rate=30:duration=2", "2M")
	input := filepath.Join(dir, "rotated.mp4")
	if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-noautorotate", "-display_rotation", "90", "-i", raw, "-c", "copy", "-y", input).CombinedOutput(); err != nil {
		t.Fatalf("buat metadata rotasi: %v\n%s", err, out)
	}
	prepared, err := transcodeVideo(context.Background(), mustReadFile(t, input), "rotated.mp4", dir)
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "prepared-rotated.mp4")
	if err := os.WriteFile(output, prepared, 0600); err != nil {
		t.Fatal(err)
	}
	info := probeVideo(t, output)
	if info.width >= info.height {
		t.Fatalf("rotasi tidak diterapkan: hasil %dx%d, mau tegak", info.width, info.height)
	}
}

// A normal video must be transcoded, never silently replaced by the original.
func TestPrepareVideoDoesNotFallBackForNormalSyntheticVideo(t *testing.T) {
	var logs bytes.Buffer
	a := &Analyzer{MediaDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(&logs, nil))}
	d := &caseData{}
	defer a.cleanupVideoWork(d, "R-OK")
	input := makeSyntheticVideo(t, t.TempDir(), "source.mp4", "testsrc=size=1920x1080:rate=30:duration=5", "8M")
	original := mustReadFile(t, input)
	prepared, ok := a.prepareVideo(context.Background(), d, "R-OK", "source.mp4", original)
	if !ok || bytes.Equal(prepared, original) {
		t.Fatalf("jatuh ke berkas asli: ok=%v log=%s", ok, logs.String())
	}
	if len(prepared) >= len(original) {
		t.Fatalf("hasil tidak lebih kecil: sebelum=%d sesudah=%d", len(original), len(prepared))
	}
}

// ffmpeg 6.x parses -autorotate as an option with a value, so a bare flag eats
// the next argument and the whole transcode fails (ffmpeg 8 accepts it).
func TestTranscodeArgsAvoidAutorotateFlag(t *testing.T) {
	for _, arg := range transcodeArgs("libx264", "in.mp4", "out.mp4") {
		if strings.Contains(arg, "autorotate") {
			t.Fatalf("argumen %q tidak portabel antarversi ffmpeg; rotasi sudah otomatis", arg)
		}
	}
}

func TestVideoPreprocessFailureFallsBackAndIsLogged(t *testing.T) {
	var logs bytes.Buffer
	a := &Analyzer{MediaDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(&logs, nil))}
	d := &caseData{}
	original := []byte("bukan video")
	prepared, ok := a.prepareVideo(context.Background(), d, "R-FAIL", "evidence.mp4", original)
	defer a.cleanupVideoWork(d, "R-FAIL")
	if ok || !bytes.Equal(prepared, original) {
		t.Fatalf("fallback salah: ok=%v bytes=%q", ok, prepared)
	}
	if !strings.Contains(logs.String(), "pra-proses video gagal") {
		t.Fatalf("alasan fallback tidak tercatat: %s", logs.String())
	}
	if strings.Contains(logs.String(), "evidence.mp4") {
		t.Fatalf("nama berkas asli masuk log: %s", logs.String())
	}
}

func TestVideoWorkDirectoryCleanupOnSuccessFailureAndPanic(t *testing.T) {
	a := &Analyzer{MediaDir: t.TempDir()}
	for _, tc := range []struct {
		name      string
		panicWork bool
	}{
		{name: "sukses"},
		{name: "gagal"},
		{name: "panic", panicWork: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var workDir string
			func() {
				d := &caseData{}
				defer func() {
					a.cleanupVideoWork(d, "R-CLEAN")
					if tc.panicWork {
						if recover() == nil {
							t.Error("panic uji tidak terjadi")
						}
					}
				}()
				var err error
				workDir, err = a.videoWorkDir(d, "R-CLEAN")
				if err != nil {
					t.Fatal(err)
				}
				if tc.name == "gagal" {
					_, _ = a.prepareVideo(context.Background(), d, "R-CLEAN", "bad.mp4", []byte("bad"))
				}
				if tc.panicWork {
					panic("panic uji")
				}
			}()
			if _, err := os.Stat(workDir); !os.IsNotExist(err) {
				t.Fatalf("direktori kerja masih ada: %s err=%v", workDir, err)
			}
		})
	}
}

func TestContentHashUsesOriginalVideoHashDespiteDerivative(t *testing.T) {
	original := []byte("original-video")
	d1 := hashCaseDataForTest(original, []byte("derivative-one"))
	d2 := hashCaseDataForTest(original, []byte("derivative-two"))
	if got, want := contentHash(d1, "gemini-video"), contentHash(d2, "gemini-video"); got != want {
		t.Fatalf("cache key berubah karena hasil transcode: %s != %s", got, want)
	}
}

func hashCaseDataForTest(original, derivative []byte) *caseData {
	sum := sha256.Sum256(original)
	return &caseData{
		detail: returns.ReturnDetail{
			Return: returns.Return{ReturnSN: "RS-1", OrderSN: "OS-1", Reason: "ITEM_DAMAGED", TextReason: "retak", RefundAmount: 1,
				Item: []returns.Item{{Name: "Barang", ItemPrice: 1, Amount: 1}}},
			Evidence: []returns.EvidenceFile{{Name: "video.mp4", Type: "video"}},
		},
		order:        orders.Order{OrderSN: "OS-1", TotalAmount: 1},
		hashes:       map[string]string{"video.mp4": fmt.Sprintf("%x", sum)},
		preprocessed: map[string][]byte{"video.mp4": derivative},
	}
}

type probedVideo struct {
	width, height int
	fps           float64
	duration      float64
}

func makeSyntheticVideo(t *testing.T, dir, name, source, bitrate string, extra ...string) string {
	t.Helper()
	encoder, err := availableH264Encoder(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, name)
	args := []string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", source, "-an", "-c:v", encoder, "-b:v", bitrate}
	args = append(args, extra...)
	args = append(args, "-pix_fmt", "yuv420p", "-t", "30", "-y", output)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("buat video sintetis: %v\n%s", err, out)
	}
	return output
}

func probeVideo(t *testing.T, name string) probedVideo {
	t.Helper()
	query := "stream=width,height,r_frame_rate:format=duration"
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", query, "-of", "default=noprint_wrappers=1:nokey=1", name).Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Fields(string(out))
	if len(lines) < 4 {
		t.Fatalf("ffprobe tidak lengkap: %q", out)
	}
	width, _ := strconv.Atoi(lines[0])
	height, _ := strconv.Atoi(lines[1])
	fpsParts := strings.Split(lines[2], "/")
	numerator, _ := strconv.ParseFloat(fpsParts[0], 64)
	denominator := 1.0
	if len(fpsParts) == 2 {
		denominator, _ = strconv.ParseFloat(fpsParts[1], 64)
	}
	duration, _ := strconv.ParseFloat(lines[3], 64)
	return probedVideo{width: width, height: height, fps: numerator / denominator, duration: duration}
}

func mustReadFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
