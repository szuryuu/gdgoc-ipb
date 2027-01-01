package scheduler

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

type testShopSyncer struct{ active, telegram, synced []string }

func (s *testShopSyncer) ActiveShops(time.Duration) []string              { return s.active }
func (s *testShopSyncer) TelegramShops(context.Context) ([]string, error) { return s.telegram, nil }
func (s *testShopSyncer) Sync(_ context.Context, id string) error {
	s.synced = append(s.synced, id)
	return nil
}

func TestSyncActiveShopsAlwaysCallsMarketplace(t *testing.T) {
	s := &testShopSyncer{active: []string{"active", "shared"}, telegram: []string{"shared", "telegram"}}
	var enqueued []string
	SyncActiveShops(context.Background(), s, slog.New(slog.NewTextHandler(io.Discard, nil)), func(_ context.Context, id string) { enqueued = append(enqueued, id) })
	if len(s.synced) != 2 || len(enqueued) != 2 {
		t.Fatalf("synced=%v enqueued=%v", s.synced, enqueued)
	}
	if s.synced[0] == s.synced[1] {
		t.Fatalf("duplicate sync: %v", s.synced)
	}
}

func TestSyncTelegramShopsAlwaysCallsMarketplace(t *testing.T) {
	s := &testShopSyncer{active: []string{"active", "shared"}, telegram: []string{"shared", "telegram"}}
	var enqueued []string
	SyncTelegramShops(context.Background(), s, slog.New(slog.NewTextHandler(io.Discard, nil)), func(_ context.Context, id string) { enqueued = append(enqueued, id) })
	if len(s.synced) != len(s.telegram) || len(enqueued) != len(s.telegram) {
		t.Fatalf("synced=%v enqueued=%v", s.synced, enqueued)
	}
	for i, id := range s.telegram {
		if s.synced[i] != id || enqueued[i] != id {
			t.Fatalf("sync[%d]=%s enqueue=%s want=%s", i, s.synced[i], enqueued[i], id)
		}
	}
}
