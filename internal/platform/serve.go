package platform

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"
)

type shutdownKey struct{}

// WithShutdownSignal membawa channel yang ditutup saat server mulai berhenti. Dipasang Serve lewat BaseContext
// pada setiap request; handler berumur panjang (SSE) menunggunya lewat ShutdownSignal.
func WithShutdownSignal(ctx context.Context, done <-chan struct{}) context.Context {
	return context.WithValue(ctx, shutdownKey{}, done)
}

// ShutdownSignal mengembalikan channel yang ditutup saat server mulai berhenti. Tanpa Serve (mis. httptest)
// hasilnya channel nil yang tidak pernah siap, jadi aman dipakai di select.
func ShutdownSignal(ctx context.Context) <-chan struct{} {
	done, _ := ctx.Value(shutdownKey{}).(<-chan struct{})
	return done
}

// Serve menjalankan h di addr sampai ctx selesai, lalu mematikan server dengan rapi.
// Tanpa WriteTimeout karena SSE membutuhkan respons yang terbuka lama.
func Serve(ctx context.Context, log *slog.Logger, addr string, h http.Handler) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return serveListener(ctx, log, ln, h)
}

func serveListener(ctx context.Context, log *slog.Logger, ln net.Listener, h http.Handler) error {
	// Aliran SSE hanya berhenti kalau klien putus, jadi Shutdown akan menunggu sampai batas waktu.
	// Sinyal ini memberi tahu aliran untuk selesai begitu shutdown dimulai; request biasa tetap diselesaikan.
	stopStreams := make(chan struct{})
	srv := &http.Server{
		Handler: h, ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context { return WithShutdownSignal(context.Background(), stopStreams) },
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.Info("listening", "addr", ln.Addr().String())

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		close(stopStreams)
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(sctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
