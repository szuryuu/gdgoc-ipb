package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"time"

	"google.golang.org/genai"
)

const (
	videoFileActiveTimeout = 60 * time.Second
	videoFilePollInitial   = 500 * time.Millisecond
	videoFilePollMax       = 5 * time.Second
)

// VideoUploadResult keeps upload and Files API processing timings separate so the
// video path can show where latency was spent without logging the source filename.
type VideoUploadResult struct {
	Name               string
	URI                string
	UploadDuration     time.Duration
	ActiveWaitDuration time.Duration
}

// VideoClient is deliberately separate from ModelClient so ordinary observation tests do not
// need network-capable fake clients. Gemini files are short lived and are deleted by the caller.
type VideoClient interface {
	UploadVideo(ctx context.Context, r io.Reader, mimeType, neutralName string) (VideoUploadResult, error)
	DeleteVideo(ctx context.Context, name string) error
}

type videoFilesAPI interface {
	Upload(ctx context.Context, r io.Reader, config *genai.UploadFileConfig) (*genai.File, error)
	Get(ctx context.Context, name string, config *genai.GetFileConfig) (*genai.File, error)
	Delete(ctx context.Context, name string, config *genai.DeleteFileConfig) (*genai.DeleteFileResponse, error)
}

// uploadVideo gives Files API a per-attempt timeout and performs at most one short retry while
// the job is active. Longer backoff is handled by the queue, not by a sleeping running job.
func (a *Analyzer) uploadVideo(ctx context.Context, r *runner, data []byte, mimeType, neutralName string) (names []string, result VideoUploadResult, err error) {
	if a.Video == nil {
		return nil, result, fmt.Errorf("analisis video belum tersedia")
	}
	used := retryCount(r)
	fastRetried := false
	var lastErr error
	for {
		uploadCtx, cancel := context.WithTimeout(ctx, videoUploadTimeout)
		current, uploadErr := a.Video.UploadVideo(uploadCtx, bytes.NewReader(data), mimeType, neutralName)
		cancel()
		if current.Name != "" {
			names = append(names, current.Name)
		}
		result.UploadDuration += current.UploadDuration
		result.ActiveWaitDuration += current.ActiveWaitDuration
		result.Name, result.URI = current.Name, current.URI
		if uploadErr == nil {
			return names, result, nil
		}
		err = uploadErr
		lastErr = uploadErr
		if !IsRetryableModelError(uploadErr) {
			return names, result, uploadErr
		}
		if isDailyQuotaError(uploadErr) {
			return names, result, &retryError{cause: uploadErr, retries: used, daily: true}
		}
		used++
		if used >= MaxQuotaRetries {
			return names, result, &retryError{cause: lastErr, retries: used, terminal: true}
		}
		if fastRetried {
			return names, result, &retryError{cause: lastErr, retries: used}
		}
		fastRetried = true
		a.log().Warn("file video sementara tidak tersedia, coba lagi cepat", "attempt", used, "delay", fastRetryDelay)
		a.sleep(fastRetryDelay)
	}
}

func (g *Gemini) UploadVideo(ctx context.Context, r io.Reader, mimeType, neutralName string) (VideoUploadResult, error) {
	var result VideoUploadResult
	if g.files == nil {
		return result, fmt.Errorf("Files API Gemini belum tersedia")
	}
	uploadStarted := time.Now()
	f, err := g.files.Upload(ctx, r, &genai.UploadFileConfig{MIMEType: mimeType, DisplayName: neutralName})
	result.UploadDuration = time.Since(uploadStarted)
	if err != nil {
		return result, err
	}
	if f == nil || f.Name == "" {
		return result, fmt.Errorf("Files API Gemini mengembalikan berkas tanpa nama")
	}
	result.Name = f.Name

	active, waited, err := waitForActive(ctx, g.files, f, videoFileActiveTimeout, videoFilePollInitial, videoFilePollMax)
	result.ActiveWaitDuration = waited
	if err != nil {
		return result, err
	}
	result.Name, result.URI = active.Name, active.URI
	return result, nil
}

func waitForActive(ctx context.Context, files videoFilesAPI, f *genai.File, timeout, initial, max time.Duration) (*genai.File, time.Duration, error) {
	if f == nil || f.Name == "" {
		return f, 0, fmt.Errorf("Files API Gemini mengembalikan berkas tanpa nama")
	}
	if f.State == genai.FileStateActive {
		return f, 0, nil
	}
	if timeout <= 0 {
		return f, 0, fmt.Errorf("file Gemini belum ACTIVE: batas tunggu tidak valid")
	}
	if initial <= 0 {
		initial = 100 * time.Millisecond
	}
	if max < initial {
		max = initial
	}

	started := time.Now()
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	delay := initial
	for {
		if f.State == genai.FileStateActive {
			return f, time.Since(started), nil
		}
		if f.State == genai.FileStateFailed {
			return f, time.Since(started), fmt.Errorf("file Gemini gagal diproses")
		}

		timer := time.NewTimer(delay)
		select {
		case <-waitCtx.Done():
			if ctx.Err() != nil {
				return f, time.Since(started), ctx.Err()
			}
			return f, time.Since(started), fmt.Errorf("file Gemini belum ACTIVE setelah %s", timeout)
		case <-timer.C:
		}
		next, err := files.Get(waitCtx, f.Name, nil)
		if err != nil {
			if waitCtx.Err() != nil && ctx.Err() == nil {
				return f, time.Since(started), fmt.Errorf("file Gemini belum ACTIVE setelah %s", timeout)
			}
			return f, time.Since(started), err
		}
		if next == nil {
			return f, time.Since(started), fmt.Errorf("Files API Gemini mengembalikan status kosong")
		}
		f = next
		if delay < max {
			delay *= 2
			if delay > max {
				delay = max
			}
		}
	}
}

func (g *Gemini) DeleteVideo(ctx context.Context, name string) error {
	if name == "" {
		return nil
	}
	if g.files == nil {
		return fmt.Errorf("Files API Gemini belum tersedia")
	}
	_, err := g.files.Delete(ctx, name, nil)
	return err
}
