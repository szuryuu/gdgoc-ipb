package agent

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// VideoPreprocessVersion is part of the analysis cache key. Bump it whenever the
// Gemini-bound video representation changes in a way that can change results.
const VideoPreprocessVersion = "preprocess-v1"

const videoTranscodeTimeout = 2 * time.Minute

// prepareVideo creates the smaller, Gemini-only derivative. The original bytes
// remain in d.evidence for browser playback, hashing, and timestamp validation.
// A failed transcode deliberately returns the original bytes so evidence remains
// inspectable instead of turning an optimization failure into a missing video.
func (a *Analyzer) prepareVideo(ctx context.Context, d *caseData, caseID, originalName string, original []byte) ([]byte, bool) {
	if d.preprocessed == nil {
		d.preprocessed = map[string][]byte{}
	}
	if d.preprocessFailed == nil {
		d.preprocessFailed = map[string]bool{}
	}
	if prepared, ok := d.preprocessed[originalName]; ok {
		return prepared, true
	}
	if d.preprocessFailed[originalName] {
		return original, false
	}

	workDir, err := a.videoWorkDir(d, caseID)
	if err == nil {
		prepared, transcodeErr := transcodeVideo(ctx, original, originalName, workDir)
		if transcodeErr == nil {
			d.preprocessed[originalName] = prepared
			return prepared, true
		}
		err = transcodeErr
	}

	d.preprocessFailed[originalName] = true
	a.log().Warn("pra-proses video gagal, pakai berkas asli", "case", caseID, "err", err)
	return original, false
}

func (a *Analyzer) videoWorkDir(d *caseData, caseID string) (string, error) {
	if d.preprocessDir != "" {
		return d.preprocessDir, nil
	}
	if a.MediaDir == "" {
		return "", errors.New("MEDIA_DIR kosong")
	}
	base := filepath.Join(a.MediaDir, "video-work")
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", fmt.Errorf("buat direktori kerja video: %w", err)
	}
	prefix := "case-" + safeVideoPathSegment(caseID) + "-"
	var tempDir string
	tempDir, err := os.MkdirTemp(base, prefix)
	if err != nil {
		return "", fmt.Errorf("buat direktori sementara video: %w", err)
	}
	d.preprocessDir = tempDir
	if err := os.Chmod(d.preprocessDir, 0700); err != nil {
		_ = os.RemoveAll(d.preprocessDir)
		d.preprocessDir = ""
		return "", fmt.Errorf("kunci direktori sementara video: %w", err)
	}
	return d.preprocessDir, nil
}

func (a *Analyzer) cleanupVideoWork(d *caseData, caseID string) {
	if d == nil || d.preprocessDir == "" {
		return
	}
	if err := os.RemoveAll(d.preprocessDir); err != nil {
		a.log().Warn("hapus direktori kerja video gagal", "case", caseID, "err", err)
	}
	d.preprocessDir = ""
}

func transcodeVideo(ctx context.Context, original []byte, originalName, dir string) ([]byte, error) {
	if len(original) == 0 {
		return nil, errors.New("video kosong")
	}
	encoder, err := availableH264Encoder(ctx)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(original)
	id := fmt.Sprintf("%x", sum[:6])
	ext := filepath.Ext(originalName)
	if ext != ".mp4" && ext != ".mov" {
		ext = ".mp4"
	}
	input := filepath.Join(dir, "input-"+id+ext)
	output := filepath.Join(dir, "output-"+id+".mp4")
	if err := os.WriteFile(input, original, 0600); err != nil {
		return nil, fmt.Errorf("simpan sumber video sementara: %w", err)
	}
	defer func() { _ = os.Remove(input) }()

	transcodeCtx, cancel := context.WithTimeout(ctx, videoTranscodeTimeout)
	defer cancel()
	cmd := exec.CommandContext(transcodeCtx, "ffmpeg", transcodeArgs(encoder, input, output)...)
	stderr, runErr := cmd.CombinedOutput()
	if transcodeCtx.Err() != nil {
		return nil, fmt.Errorf("transcode video: %w", transcodeCtx.Err())
	}
	if runErr != nil {
		message := strings.TrimSpace(string(stderr))
		if message == "" {
			message = runErr.Error()
		}
		return nil, fmt.Errorf("transcode video dengan %s: %s", encoder, message)
	}
	prepared, err := os.ReadFile(output)
	_ = os.Remove(output)
	if err != nil {
		return nil, fmt.Errorf("baca hasil transcode: %w", err)
	}
	if len(prepared) == 0 {
		return nil, errors.New("hasil transcode kosong")
	}
	return prepared, nil
}

// transcodeArgs builds the ffmpeg command line. Rotation metadata is applied by
// ffmpeg's default autorotate; do not add -autorotate: in ffmpeg 6.x it takes a
// value, so a bare flag swallows the next argument and the command fails.
func transcodeArgs(encoder, input, output string) []string {
	filter := "scale=720:720:force_original_aspect_ratio=decrease:force_divisible_by=2,fps=15"
	return []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", input, "-vf", filter, "-an", "-c:v", encoder,
		"-b:v", "1800k", "-maxrate", "2000k", "-bufsize", "4000k",
		"-pix_fmt", "yuv420p", "-fps_mode", "cfr", "-movflags", "+faststart", output,
	}
}

func availableH264Encoder(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-encoders")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("cek encoder H.264: %w", err)
	}
	available := string(output)
	for _, encoder := range []string{
		"libx264", "libopenh264", "h264_v4l2m2m", "h264_nvenc", "h264_qsv", "h264_vaapi", "h264_vulkan", "h264_amf",
	} {
		for _, line := range strings.Split(available, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && strings.HasPrefix(fields[0], "V") && fields[1] == encoder {
				return encoder, nil
			}
		}
	}
	return "", errors.New("encoder H.264 tidak tersedia")
}

func safeVideoPathSegment(value string) string {
	if value == "" {
		return "case"
	}
	var b strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "case"
	}
	return b.String()
}
