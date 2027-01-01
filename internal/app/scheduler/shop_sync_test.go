package scheduler

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

type testShopSyncer struct {
	active, telegram, synced []string
	maxAges                  []time.Duration
}

func (s *testShopSyncer) ActiveShops(time.Duration) []string              { return s.active }
func (s *testShopSyncer) TelegramShops(context.Context) ([]string, error) { return s.telegram, nil }
func (s *testShopSyncer) SyncIfStale(_ context.Context, id string, maxAge time.Duration) error {
	s.synced = append(s.synced, id)
	s.maxAges = append(s.maxAges, maxAge)
	return nil
}

func TestSyncActiveShopsOnlySyncsRecentShops(t *testing.T) {
	s := &testShopSyncer{active: []string{"active", "shared"}, telegram: []string{"shared", "telegram"}}
	var enqueued []string
	SyncActiveShops(context.Background(), s, slog.New(slog.NewTextHandler(io.Discard, nil)), func(_ context.Context, id string) { enqueued = append(enqueued, id) })
	if len(s.synced) != 2 || len(enqueued) != 2 {
		t.Fatalf("synced=%v enqueued=%v", s.synced, enqueued)
	}
	for i, id := range []string{"active", "shared"} {
		if s.synced[i] != id || s.maxAges[i] != time.Minute {
			t.Fatalf("sync[%d]=%s maxAge=%s", i, s.synced[i], s.maxAges[i])
		}
	}
}

func TestSyncTelegramShopsUsesFastStaleGuard(t *testing.T) {
	s := &testShopSyncer{active: []string{"active", "shared"}, telegram: []string{"shared", "telegram"}}
	var enqueued []string
	maxAge := 8 * time.Second
	SyncTelegramShops(context.Background(), s, slog.New(slog.NewTextHandler(io.Discard, nil)), maxAge, func(_ context.Context, id string) { enqueued = append(enqueued, id) })
	if len(s.synced) != 2 || len(enqueued) != 2 {
		t.Fatalf("synced=%v enqueued=%v", s.synced, enqueued)
	}
	for i, id := range s.telegram {
		if s.synced[i] != id || s.maxAges[i] != maxAge {
			t.Fatalf("sync[%d]=%s maxAge=%s", i, s.synced[i], s.maxAges[i])
		}
	}
}
