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
	Sync(ctx context.Context, shopID string) error
}

// SyncActiveShops menyinkronkan sekali tiap toko aktif, supaya perubahan dari marketplace
// (mis. retur disetujui otomatis setelah tenggat) tetap masuk walau tidak ada yang membuka antrean.
func SyncActiveShops(ctx context.Context, s ShopSyncer, log *slog.Logger) {
	for _, id := range s.ActiveShops(ActiveShopWindow) {
		if ctx.Err() != nil {
			return
		}
		sctx, cancel := context.WithTimeout(ctx, shopSyncTimeout)
		err := s.Sync(sctx, id)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Warn("sinkron latar toko gagal", "shop", id, "err", err)
		}
	}
}

// RunShopSync menjalankan SyncActiveShops setiap interval. Dipanggil dalam goroutine terpisah;
// berhenti saat ctx dibatalkan. Tidak ada sinkron saat startup karena belum ada toko aktif.
func RunShopSync(ctx context.Context, s ShopSyncer, log *slog.Logger, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			SyncActiveShops(ctx, s, log)
		}
	}
}
