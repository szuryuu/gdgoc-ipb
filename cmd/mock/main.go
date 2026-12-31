// Command mock adalah marketplace tiruan (:8081). Tidak boleh bergantung pada internal/app.
package main

import (
	"context"
	"io/fs"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/mock/api"
	"saksiretur/internal/mock/state"
	"saksiretur/internal/platform"
	"saksiretur/seed"
)

func main() {
	log := platform.NewLogger()
	cfg, err := platform.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	if cfg.MarketplacePartnerID == "" || cfg.MarketplacePartnerKey == "" {
		log.Error("MARKETPLACE_PARTNER_ID dan MARKETPLACE_PARTNER_KEY wajib diisi")
		os.Exit(1)
	}

	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		log.Error("seed", "err", err)
		os.Exit(1)
	}
	media, err := fs.Sub(seed.FS, "media")
	if err != nil {
		log.Error("seed", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Koneksi DB opsional: state mock jadi persisten saat restart.
	var pool *pgxpool.Pool
	if cfg.DatabaseURL != "" {
		dbCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		pool, err = pgxpool.New(dbCtx, cfg.DatabaseURL)
		cancel()
		if err != nil {
			log.Warn("mock: koneksi DB gagal, state tidak akan persisten", "err", err)
			pool = nil
		}
	}

	// Registry per toko: seed dimuat saat toko pertama kali dipanggil, lalu state dari DB.
	reg := state.NewRegistry(data, pool, nil)

	h := api.New(api.Config{
		PartnerID:            cfg.MarketplacePartnerID,
		PartnerKey:           cfg.MarketplacePartnerKey,
		Registry:             reg,
		Media:                media,
		MediaDir:             cfg.MediaDir,
		DemoMode:             cfg.DemoMode,
		AppInternalURL:       cfg.AppInternalURL,
		InternalIngressToken: cfg.InternalIngressToken,
	})
	if err := platform.Serve(ctx, log, ":8081", h); err != nil {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}
