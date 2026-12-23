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

// uploadVideo retries every Files API phase exposed by VideoClient (upload and wait for ACTIVE) with
// the same 429/503 backoff as model calls. Each returned Files name is retained for deferred cleanup.
func (a *Analyzer) uploadVideo(ctx context.Context, data []byte, mimeType, neutralName string) (names []string, name, uri string, err error) {
	if a.Video == nil {
		return nil, "", "", fmt.Errorf("analisis video belum tersedia")
	}
	var lastErr error
	for attempt := 0; attempt <= MaxQuotaRetries; attempt++ {
		if attempt > 0 {
			delay := quotaDelay(attempt-1, a.backoffBase())
			if retry := retryAfter(lastErr); retry > delay {
				delay = retry
			}
			a.log().Warn("file video sementara tidak tersedia, coba lagi", "attempt", attempt, "delay", delay)
			a.sleep(delay)
		}
		name, uri, err = a.Video.UploadVideo(ctx, bytes.NewReader(data), mimeType, neutralName)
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
	}
	return names, "", "", fmt.Errorf("%w: %w", ErrRetryExhausted, lastErr)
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
