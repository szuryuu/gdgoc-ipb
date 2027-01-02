package agent

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"saksiretur/internal/app/rules"
)

// FrameExtractor is injectable so tests never need FFmpeg. Its output names are relative to dir.
type FrameExtractor func(ctx context.Context, video []byte, dir, prefix string) ([]videoFrame, error)

type framePoint struct {
	seconds float64
	name    string // file name suffix
	label   string
}

var framePoints = []framePoint{
	{0, "0", "0:00"},
	{1, "1", "0:01"},
	{2, "2", "0:02"},
}

// extractEvidenceFrames creates a small, deterministic local preview strip. Frames are derivatives
// of the submitted video and remain behind the case-authenticated /frames endpoint.
func (a *Analyzer) extractEvidenceFrames(ctx context.Context, d *caseData, caseID string) error {
	if a.MediaDir == "" || !d.hasVideo() {
		return nil
	}
	dir := filepath.Join(a.MediaDir, "frames", caseID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	extract := a.FrameExtractor
	if extract == nil {
		extract = extractVideoFrames
	}
	var firstErr error
	for _, candidate := range []struct{ name, source string }{{d.packingVideo, "seller"}} {
		if candidate.name == "" {
			continue
		}
		frames, err := extract(ctx, d.evidence[candidate.name], dir, framePrefix(d, candidate.name)+"-seller")
		if err != nil && firstErr == nil {
			firstErr = err
		}
		for i := range frames {
			frames[i].Source = candidate.source
		}
		d.frames = append(d.frames, frames...)
	}
	for _, evidence := range d.buyerEvidence {
		if evidence.Type != "video" {
			continue
		}
		frames, err := extract(ctx, d.evidence[evidence.Name], dir, framePrefix(d, evidence.Name)+"-buyer")
		if err != nil && firstErr == nil {
			firstErr = err
		}
		for i := range frames {
			frames[i].Source = "buyer"
		}
		d.frames = append(d.frames, frames...)
	}
	return firstErr
}

const maxCitedFrames = 12

// addCitedFrames extracts one frame for every moment the findings cite. The dispute gate only accepts
// moments that have a frame, so without this step a finding outside the opening preview could not be used.
func (a *Analyzer) addCitedFrames(ctx context.Context, d *caseData, caseID string, findings []rules.Finding) {
	if a.MediaDir == "" {
		return
	}
	dir := filepath.Join(a.MediaDir, "frames", caseID)
	have := map[string]bool{}
	for _, frame := range d.frames {
		have[frame.Source+"|"+timestampFromText(frame.At)] = true
	}
	added := 0
	for _, finding := range findings {
		at := timestampFromText(finding.Source)
		seconds, ok := timestampSeconds(at)
		source := videoSourceFromText(finding.Source)
		name := citedVideo(d, source)
		if !ok || name == "" || have[source+"|"+at] || added == maxCitedFrames {
			continue
		}
		have[source+"|"+at] = true
		added++
		if err := os.MkdirAll(dir, 0700); err != nil {
			a.log().Warn("siapkan folder frame", "case", caseID, "err", err)
			return
		}
		prefix := framePrefix(d, name) + "-" + source + "-at"
		frames, err := extractFramesAt(ctx, d.evidence[name], dir, prefix, []framePoint{{seconds: seconds, name: strconv.Itoa(int(seconds)), label: at}})
		if err != nil || len(frames) == 0 {
			a.log().Warn("ambil frame temuan", "case", caseID, "at", at, "source", source, "err", err)
			continue
		}
		frames[0].Source = source
		d.frames = append(d.frames, frames[0])
	}
}

func citedVideo(d *caseData, source string) string {
	if source == "seller" {
		return d.packingVideo
	}
	for _, evidence := range d.buyerEvidence {
		if evidence.Type == "video" {
			return evidence.Name
		}
	}
	return ""
}

func framePrefix(d *caseData, name string) string {
	h := d.hashes[name]
	if len(h) > 12 {
		h = h[:12]
	}
	return "frame-" + h
}

var timestampRE = regexp.MustCompile(`\b(?:detik\s+)?(\d{1,2}:\d{2})\b`)
var findingTimestampRE = regexp.MustCompile(`(?i)(?:\s+(?:di|pada))?\s*(?:detik\s+)?\d{1,2}:\d{2}`)

func timestampFromText(text string) string {
	match := timestampRE.FindStringSubmatch(text)
	if len(match) != 2 {
		return ""
	}
	parts := strings.Split(match[1], ":")
	if len(parts) != 2 {
		return ""
	}
	minutes, errM := strconv.Atoi(parts[0])
	seconds, errS := strconv.Atoi(parts[1])
	if errM != nil || errS != nil || minutes < 0 || seconds < 0 || seconds > 59 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}

func timestampSeconds(at string) (float64, bool) {
	parts := strings.Split(at, ":")
	if len(parts) != 2 {
		return 0, false
	}
	minutes, errM := strconv.Atoi(parts[0])
	seconds, errS := strconv.Atoi(parts[1])
	if errM != nil || errS != nil || minutes < 0 || seconds < 0 || seconds > 59 {
		return 0, false
	}
	return float64(minutes*60 + seconds), true
}

func probeVideoDuration(ctx context.Context, video []byte) (float64, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", "pipe:0")
	cmd.Stdin = bytes.NewReader(video)
	out, err := cmd.Output()
	if err != nil {
		return 0, err
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf("durasi video tidak valid")
	}
	return duration, nil
}

func videoSourceFromText(text string) string {
	if strings.Contains(strings.ToLower(text), "packing") {
		return "seller"
	}
	return "buyer"
}

func extractVideoFrames(ctx context.Context, video []byte, dir, prefix string) ([]videoFrame, error) {
	return extractFramesAt(ctx, video, dir, prefix, framePoints)
}

func extractFramesAt(ctx context.Context, video []byte, dir, prefix string, points []framePoint) ([]videoFrame, error) {
	if len(video) == 0 {
		return nil, fmt.Errorf("video kosong")
	}
	// Read from a real file: ffmpeg cannot seek in a pipe, so "-ss" on stdin fails for anything but small videos.
	input := filepath.Join(dir, prefix+"-input")
	if err := os.WriteFile(input, video, 0600); err != nil {
		return nil, fmt.Errorf("simpan video sementara: %w", err)
	}
	defer func() { _ = os.Remove(input) }()
	frames := make([]videoFrame, 0, len(points))
	var firstErr error
	for _, point := range points {
		name := fmt.Sprintf("%s-%s.jpg", prefix, point.name)
		out := filepath.Join(dir, name)
		err := grabFrame(ctx, input, out, point.seconds)
		if err != nil && point.seconds >= 1 {
			// The last second of a clip may hold no frame at the exact mark.
			err = grabFrame(ctx, input, out, point.seconds-0.5)
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue // video may end before this preview timestamp
		}
		if err := os.Chmod(out, 0600); err != nil {
			return frames, err
		}
		frames = append(frames, videoFrame{Name: name, At: point.label})
	}
	if len(frames) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return frames, nil
}

func grabFrame(ctx context.Context, input, out string, seconds float64) error {
	_ = os.Remove(out) // a file left by an earlier check must not pass for a new frame
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-ss", strconv.FormatFloat(seconds, 'f', -1, 64), "-i", input, "-frames:v", "1", "-q:v", "2", "-y", out)
	if err := cmd.Run(); err != nil {
		return err
	}
	_, err := os.Stat(out)
	return err
}
