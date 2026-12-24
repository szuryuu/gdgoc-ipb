package platform

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

// Shutdown tidak boleh menunggu aliran SSE sampai batas 10 detik, tetapi request biasa tetap diselesaikan.
func TestServeShutdownEndsStreamsAndFinishesNormalRequests(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-ShutdownSignal(r.Context()):
		}
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		select {
		case <-r.Context().Done():
			http.Error(w, "dibatalkan", http.StatusInternalServerError)
		default:
			_, _ = io.WriteString(w, "selesai")
		}
	})

	ctx, stop := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- serveListener(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), ln, mux) }()
	base := "http://" + ln.Addr().String()

	stream, err := http.Get(base + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	streamDone := make(chan error, 1)
	go func() { _, err := io.Copy(io.Discard, stream.Body); streamDone <- err }()

	slowBody := make(chan string, 1)
	go func() {
		resp, err := http.Get(base + "/slow")
		if err != nil {
			slowBody <- err.Error()
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		slowBody <- string(b)
	}()
	time.Sleep(100 * time.Millisecond) // request lambat sudah berjalan

	start := time.Now()
	stop()
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown menunggu aliran SSE")
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("shutdown butuh %v, aliran SSE harus selesai segera", took)
	}
	select {
	case err := <-streamDone:
		if err != nil {
			t.Fatalf("aliran harus berakhir bersih: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("aliran SSE tidak ditutup")
	}
	if got := <-slowBody; got != "selesai" {
		t.Fatalf("request biasa harus diselesaikan saat shutdown, dapat %q", got)
	}
}

func TestShutdownSignalWithoutServeNeverFires(t *testing.T) {
	select {
	case <-ShutdownSignal(context.Background()):
		t.Fatal("channel nil tidak boleh siap")
	default:
	}
}
