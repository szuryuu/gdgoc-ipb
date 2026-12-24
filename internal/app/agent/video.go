package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"time"

	"google.golang.org/genai"
)

// VideoClient is deliberately separate from ModelClient so ordinary observation tests do not
// need network-capable fake clients. Gemini files are short lived and are deleted by the caller.
type VideoClient interface {
	UploadVideo(ctx context.Context, r io.Reader, mimeType, neutralName string) (name, uri string, err error)
	DeleteVideo(ctx context.Context, name string) error
}

// uploadVideo gives Files API a per-attempt timeout and performs at most one short retry while
// the job is active. Longer backoff is handled by the queue, not by a sleeping running job.
func (a *Analyzer) uploadVideo(ctx context.Context, r *runner, data []byte, mimeType, neutralName string) (names []string, name, uri string, err error) {
	if a.Video == nil {
		return nil, "", "", fmt.Errorf("analisis video belum tersedia")
	}
	used := retryCount(r)
	fastRetried := false
	var lastErr error
	for {
		uploadCtx, cancel := context.WithTimeout(ctx, videoUploadTimeout)
		name, uri, err = a.Video.UploadVideo(uploadCtx, bytes.NewReader(data), mimeType, neutralName)
		cancel()
		if name != "" {
			names = append(names, name)
		}
		if err == nil {
			return names, name, uri, nil
		}
		lastErr = err
		if !IsRetryableModelError(err) {
			return names, "", "", err
		}
		if isDailyQuotaError(err) {
			return names, "", "", &retryError{cause: err, retries: used, daily: true}
		}
		used++
		if used >= MaxQuotaRetries {
			return names, "", "", &retryError{cause: lastErr, retries: used, terminal: true}
		}
		if fastRetried {
			return names, "", "", &retryError{cause: lastErr, retries: used}
		}
		fastRetried = true
		a.log().Warn("file video sementara tidak tersedia, coba lagi cepat", "attempt", used, "delay", fastRetryDelay)
		a.sleep(fastRetryDelay)
	}
}

func (g *Gemini) UploadVideo(ctx context.Context, r io.Reader, mimeType, neutralName string) (string, string, error) {
	f, err := g.c.Files.Upload(ctx, r, &genai.UploadFileConfig{MIMEType: mimeType, DisplayName: neutralName})
	if err != nil {
		return "", "", err
	}
	// Upload may return before processing completes. The API documents ACTIVE as usable.
	// Return the name on every post-upload failure so RunCase can delete the remote copy.
	name := f.Name
	for i := 0; i < 60; i++ {
		if f.State == genai.FileStateActive {
			return name, f.URI, nil
		}
		if f.State == genai.FileStateFailed {
			return name, "", fmt.Errorf("file Gemini gagal diproses")
		}
		select {
		case <-ctx.Done():
			return name, "", ctx.Err()
		case <-time.After(time.Second):
		}
		f, err = g.c.Files.Get(ctx, name, nil)
		if err != nil {
			return name, "", err
		}
	}
	return name, "", fmt.Errorf("file Gemini belum siap")
}

func (g *Gemini) DeleteVideo(ctx context.Context, name string) error {
	if name == "" {
		return nil
	}
	_, err := g.c.Files.Delete(ctx, name, nil)
	return err
}
