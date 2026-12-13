// Command mock adalah marketplace tiruan (:8081). Tidak boleh bergantung pada internal/app.
package main

import (
	"context"
	"io/fs"
	"os"
	"os/signal"
	"syscall"
	"time"

	"returjaga/internal/mock/api"
	"returjaga/internal/mock/state"
	"returjaga/internal/platform"
	"returjaga/seed"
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
	// Waktu seed dihitung dari sekarang: memulai ulang mock = reset demo (tenggat dihitung ulang).
	store, err := state.Load(data, time.Now())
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
	h := api.New(api.Config{PartnerID: cfg.MarketplacePartnerID, PartnerKey: cfg.MarketplacePartnerKey, Store: store, Media: media})
	if err := platform.Serve(ctx, log, ":8081", h); err != nil {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}
