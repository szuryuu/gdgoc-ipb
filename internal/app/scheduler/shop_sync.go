package scheduler

import (
	"context"
	"log/slog"
	"time"
)

// ActiveShopWindow adalah rentang "toko aktif": ada permintaan dari penjual yang sedang masuk dalam rentang ini.
const ActiveShopWindow = 30 * time.Minute

const shopSyncTimeout = 30 * time.Second

// ShopSyncer adalah bagian casesync.Syncer yang dipakai penjadwal.
type ShopSyncer interface {
	ActiveShops(window time.Duration) []string
	SyncIfStale(ctx context.Context, shopID string, maxAge time.Duration) error
}

type TelegramShopSyncer interface {
	TelegramShops(ctx context.Context) ([]string, error)
	SyncIfStale(ctx context.Context, shopID string, maxAge time.Duration) error
}

// SyncActiveShops menyinkronkan sekali tiap toko aktif, supaya perubahan dari marketplace
// (mis. retur disetujui otomatis setelah tenggat) tetap masuk walau tidak ada yang membuka antrean.
func SyncActiveShops(ctx context.Context, s ShopSyncer, log *slog.Logger, afterSync ...func(context.Context, string)) {
	ids := make(map[string]struct{})
	for _, id := range s.ActiveShops(ActiveShopWindow) {
		ids[id] = struct{}{}
	}
	for id := range ids {
		if ctx.Err() != nil {
			return
		}
		sctx, cancel := context.WithTimeout(ctx, shopSyncTimeout)
		err := s.SyncIfStale(sctx, id, time.Minute)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Warn("sinkron latar toko gagal", "shop", id, "err", err)
		} else if err == nil && len(afterSync) > 0 && afterSync[0] != nil {
			qctx, qcancel := context.WithTimeout(ctx, shopSyncTimeout)
			afterSync[0](qctx, id)
			qcancel()
		}
	}
}

func SyncTelegramShops(ctx context.Context, s TelegramShopSyncer, log *slog.Logger, maxAge time.Duration, afterSync ...func(context.Context, string)) {
	tctx, cancel := context.WithTimeout(ctx, shopSyncTimeout)
	ids, err := s.TelegramShops(tctx)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			log.Warn("daftar toko Telegram gagal", "err", err)
		}
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		sctx, cancel := context.WithTimeout(ctx, shopSyncTimeout)
		err := s.SyncIfStale(sctx, id, maxAge)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				log.Warn("sinkron latar toko Telegram gagal", "shop", id, "err", err)
			}
			continue
		}
		if len(afterSync) > 0 && afterSync[0] != nil {
			qctx, qcancel := context.WithTimeout(ctx, shopSyncTimeout)
			afterSync[0](qctx, id)
			qcancel()
		}
	}
}

// RunShopSync menjalankan SyncActiveShops setiap interval. Dipanggil dalam goroutine terpisah;
// berhenti saat ctx dibatalkan. Tidak ada sinkron saat startup karena belum ada toko aktif.
func RunShopSync(ctx context.Context, s ShopSyncer, log *slog.Logger, interval time.Duration, afterSync ...func(context.Context, string)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			SyncActiveShops(ctx, s, log, afterSync...)
		}
	}
}

func RunTelegramShopSync(ctx context.Context, s TelegramShopSyncer, log *slog.Logger, interval, maxAge time.Duration, afterSync ...func(context.Context, string)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			SyncTelegramShops(ctx, s, log, maxAge, afterSync...)
		}
	}
}
