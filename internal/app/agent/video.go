package agent

import (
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
