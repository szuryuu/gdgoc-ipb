// Command app adalah layanan aplikasi ReturJaga (:8080).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"returjaga/internal/app/approval"
	"returjaga/internal/app/httpapi"
	"returjaga/internal/app/marketplace"
	"returjaga/internal/app/returns"
	"returjaga/internal/brand"
	"returjaga/internal/platform"
	"returjaga/web"
)

func main() {
	log := platform.NewLogger()
	fatal := func(msg string, args ...any) {
		log.Error(msg, args...)
		os.Exit(1)
	}

	cfg, err := platform.Load()
	if err != nil {
		fatal("config", "err", err)
	}
	if cfg.DatabaseURL == "" || cfg.SessionSecret == "" {
		fatal("DATABASE_URL dan SESSION_SECRET wajib diisi (jalankan make env)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := platform.Migrate(ctx, cfg.DatabaseURL); err != nil {
		fatal("migrasi", "err", err)
	}
	pool, err := platform.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		fatal("database", "err", err)
	}
	defer pool.Close()

	// Marketplace yang dipakai sekarang hanya yang tiruan; ShopeeClient menyusul (PRD §10.2).
	// Partner (aplikasi) sama untuk semua toko; shop_id marketplace berbeda per toko.
	verifier := approval.NewStore(pool, cfg.ApprovalTokenTTL)
	returnsFor := func(marketplaceShopID string) returns.Client {
		creds := marketplace.Credentials{PartnerID: cfg.MarketplacePartnerID, PartnerKey: cfg.MarketplacePartnerKey, ShopID: marketplaceShopID}
		return returns.NewMockClient(cfg.MarketplaceBaseURL, creds, verifier)
	}

	h, err := httpapi.New(httpapi.Deps{
		Static:             web.FS,
		Pool:               pool,
		ReturnsFor:         returnsFor,
		MarketplaceBaseURL: cfg.MarketplaceBaseURL,
		MarketplaceShopID:  cfg.MarketplaceShopID,
		WebAPIMode:         cfg.WebAPIMode,
		SessionSecret:      cfg.SessionSecret,
		SecureCookies:      cfg.SecureCookies(),
		Log:                log,
	})
	if err != nil {
		fatal("httpapi", "err", err)
	}
	log.Info("web", "app", brand.ProductName, "api_mode", cfg.WebAPIMode)
	if err := platform.Serve(ctx, log, ":8080", h); err != nil {
		fatal("serve", "err", err)
	}
}
