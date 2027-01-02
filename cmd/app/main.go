// Command app adalah layanan aplikasi SaksiRetur (:8080).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"saksiretur/internal/app/agent"
	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/casesync"
	"saksiretur/internal/app/events"
	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/notify"
	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/scheduler"
	"saksiretur/internal/brand"
	"saksiretur/internal/platform"
	"saksiretur/web"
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

	// Marketplace yang dipakai sekarang hanya yang tiruan; klien Shopee asli menyusul.
	// Partner (aplikasi) sama untuk semua toko; shop_id marketplace berbeda per toko.
	verifier := approval.NewStore(pool, cfg.ApprovalTokenTTL)
	google := &auth.Google{
		ClientID:      cfg.GoogleClientID,
		ClientSecret:  cfg.GoogleClientSecret,
		RedirectURL:   cfg.GoogleRedirectURL,
		AllowedEmails: cfg.GoogleAllowedEmails,
		AllowedDomain: cfg.GoogleAllowedDomain,
	}
	returnsFor := func(marketplaceShopID string) returns.Client {
		creds := marketplace.Credentials{PartnerID: cfg.MarketplacePartnerID, PartnerKey: cfg.MarketplacePartnerKey, ShopID: marketplaceShopID}
		return returns.NewMockClient(cfg.MarketplaceBaseURL, creds, verifier)
	}

	// Agen pemeriksa retur (slice 3a): model hanya mengamati lewat tool baca; aturan Go memutuskan.
	if cfg.GeminiAPIKey == "" || cfg.GeminiModel == "" {
		fatal("GEMINI_API_KEY dan GEMINI_MODEL wajib diisi di .env")
	}
	if cfg.GeminiVideoModel == "" {
		log.Warn("GEMINI_VIDEO_MODEL kosong; observasi video memakai GEMINI_MODEL", "model", cfg.GeminiModel)
	}
	gemini, err := agent.NewGemini(ctx, cfg.GeminiAPIKey)
	if err != nil {
		fatal("gemini", "err", err)
	}
	hub := events.NewHub()
	queue := agent.NewQueue(&agent.Analyzer{
		Pool:          pool,
		Model:         gemini,
		ModelName:     cfg.GeminiModel,
		VideoModel:    cfg.GeminiVideoModel,
		VideoThinking: cfg.GeminiVideoThinking,
		VideoVotes:    cfg.GeminiVideoVotes,
		Video:         gemini,
		MediaDir:      cfg.MediaDir,
		ReturnsFor:    returnsFor,
		OrdersFor: func(marketplaceShopID string) orders.Client {
			creds := marketplace.Credentials{PartnerID: cfg.MarketplacePartnerID, PartnerKey: cfg.MarketplacePartnerKey, ShopID: marketplaceShopID}
			return orders.NewMockClient(cfg.MarketplaceBaseURL, creds)
		},
		Hub:         hub,
		Log:         log,
		Concurrency: cfg.GeminiMaxConcurrency,
		AnalyzeOnly: make(map[string]bool, len(cfg.AnalyzeOnly)),

		DemoChecksPerMonth: cfg.DemoChecksPerMonth,
	})
	for _, id := range cfg.AnalyzeOnly {
		queue.AnalyzeOnly[id] = true
	}
	go queue.Run(ctx)
	// Pemulihan approval 'sending' yang macet (crash di tengah pengiriman).
	go scheduler.RunRecovery(ctx, verifier, log, 2*time.Minute)
	// Pemulihan pekerjaan analisis 'running' yang macet (crash saat analisis berjalan).
	go scheduler.RunAnalysisRecovery(ctx, queue, log, 2*time.Minute)
	// Sinkron marketplace: dipakai bersama oleh API dan penjadwal latar (satu sinkron per toko pada satu waktu).
	syncer := &casesync.Syncer{Pool: pool, ReturnsFor: returnsFor}
	var telegram *notify.Service
	if cfg.TelegramBotToken != "" {
		telegram = &notify.Service{Pool: pool, Bot: &notify.Bot{Token: cfg.TelegramBotToken}, AppBaseURL: cfg.AppBaseURL, Log: log}
		syncer.OnNewReturns = telegram.Wake
		go telegram.Run(ctx)
		go telegram.RunSender(ctx)
		go telegram.RunDeadlineScheduler(ctx, time.Minute)
		go scheduler.RunTelegramShopSync(ctx, syncer, log, 8*time.Second, func(ctx context.Context, shopID string) { queue.Enqueue(ctx, shopID) })
	}
	go scheduler.RunShopSync(ctx, syncer, log, time.Minute, func(ctx context.Context, shopID string) { queue.Enqueue(ctx, shopID) })
	// Kembalikan keputusan ke seller sebelum tenggat respons retur.
	go scheduler.RunBuyerReplyTimeouts(ctx, pool, log, time.Minute)
	// Pembersihan toko demo idle dan penegakan batas DEMO_MAX_SHOPS.
	go scheduler.RunDemoCleanup(ctx, pool, cfg.DemoMaxShops, log, 15*time.Minute)

	h, err := httpapi.New(httpapi.Deps{
		Static:     web.FS,
		Pool:       pool,
		ReturnsFor: returnsFor,
		OrdersFor: func(marketplaceShopID string) orders.Client {
			creds := marketplace.Credentials{PartnerID: cfg.MarketplacePartnerID, PartnerKey: cfg.MarketplacePartnerKey, ShopID: marketplaceShopID}
			return orders.NewMockClient(cfg.MarketplaceBaseURL, creds)
		},
		MarketplaceBaseURL:   cfg.MarketplaceBaseURL,
		MarketplaceShopID:    cfg.MarketplaceShopID,
		WebAPIMode:           cfg.WebAPIMode,
		SessionSecret:        cfg.SessionSecret,
		Google:               google,
		InternalIngressToken: cfg.InternalIngressToken,
		WebhookSecret:        cfg.WebhookSecret,
		SecureCookies:        cfg.SecureCookies(),
		Log:                  log,
		Analyzer:             queue,
		Syncer:               syncer,
		Telegram:             telegram,
		Events:               hub,
		ApprovalTTL:          cfg.ApprovalTokenTTL,
		ApprovalVerifier:     verifier,
		DemoMaxPerHour:       cfg.DemoMaxPerHour,
		DemoMaxShops:         cfg.DemoMaxShops,
		TrustedProxies:       cfg.TrustedProxies,
		MediaDir:             cfg.MediaDir,
		DemoMode:             cfg.DemoMode,
		DemoUploadDailyCap:   cfg.DemoUploadDailyCap,

		DemoUploadSessionDailyCap: cfg.DemoUploadSessionDailyCap,
		DemoChecksPerMonth:        cfg.DemoChecksPerMonth,
	})
	if err != nil {
		fatal("httpapi", "err", err)
	}
	log.Info("web", "app", brand.ProductName, "api_mode", cfg.WebAPIMode)
	log.Info("batas demo", "demo_mode", cfg.DemoMode,
		"upload_per_hari_global", cfg.DemoUploadDailyCap, "upload_per_hari_per_toko", cfg.DemoUploadSessionDailyCap,
		"toko_baru_per_ip_per_jam", cfg.DemoMaxPerHour, "toko_demo_maks", cfg.DemoMaxShops, "pemeriksaan_per_bulan_per_toko", cfg.DemoChecksPerMonth)
	if err := platform.Serve(ctx, log, ":8080", h); err != nil {
		fatal("serve", "err", err)
	}
}
