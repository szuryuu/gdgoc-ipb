package agent

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"google.golang.org/genai"
)

type fakeVideoFiles struct {
	states []genai.FileState
	gets   int
}

func (f *fakeVideoFiles) Upload(context.Context, io.Reader, *genai.UploadFileConfig) (*genai.File, error) {
	return &genai.File{Name: "files/video-uji", URI: "https://files.example/video-uji", State: f.states[0]}, nil
}

func (f *fakeVideoFiles) Get(context.Context, string, *genai.GetFileConfig) (*genai.File, error) {
	f.gets++
	index := f.gets
	if index >= len(f.states) {
		index = len(f.states) - 1
	}
	return &genai.File{Name: "files/video-uji", URI: "https://files.example/video-uji", State: f.states[index]}, nil
}

func (f *fakeVideoFiles) Delete(context.Context, string, *genai.DeleteFileConfig) (*genai.DeleteFileResponse, error) {
	return &genai.DeleteFileResponse{}, nil
}

func TestGeminiUploadWaitsForActiveFile(t *testing.T) {
	files := &fakeVideoFiles{states: []genai.FileState{genai.FileStateProcessing, genai.FileStateActive}}
	g := &Gemini{files: files}
	result, err := g.UploadVideo(context.Background(), bytes.NewReader([]byte("video")), "video/mp4", "evidence-uji.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "files/video-uji" || result.URI == "" {
		t.Fatalf("hasil upload = %#v", result)
	}
	if files.gets != 1 || result.ActiveWaitDuration <= 0 {
		t.Fatalf("ACTIVE wait tidak terjadi: gets=%d duration=%s", files.gets, result.ActiveWaitDuration)
	}
}

func TestWaitForActiveFailsWithClearBoundedError(t *testing.T) {
	files := &fakeVideoFiles{states: []genai.FileState{genai.FileStateProcessing}}
	started := time.Now()
	_, waited, err := waitForActive(context.Background(), files,
		&genai.File{Name: "files/video-uji", State: genai.FileStateProcessing},
		8*time.Millisecond, time.Millisecond, 2*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "belum ACTIVE") {
		t.Fatalf("error = %v, mau pesan file belum ACTIVE", err)
	}
	if waited <= 0 || time.Since(started) < waited {
		t.Fatalf("durasi tunggu tidak masuk akal: waited=%s", waited)
	}
}
