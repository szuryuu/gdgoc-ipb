package testdb

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/store"
)

// SeedCase membuat toko dan satu kasus (status needs_decision) untuk tes yang butuh baris induk.
func SeedCase(t testing.TB, pool *pgxpool.Pool, shopID, caseID, returnSN string) {
	t.Helper()
	ctx := context.Background()
	q := store.New(pool)
	if _, err := q.UpsertShop(ctx, store.UpsertShopParams{ID: shopID, Name: "Toko Uji", Initials: "TU", Marketplace: "shopee", Connected: true}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	if err := q.InsertCase(ctx, store.InsertCaseParams{
		ShopID: shopID, ID: caseID, Seq: 1, ReturnSn: returnSN, OrderSn: "O-" + returnSN, Title: "t", Reason: "r", ItemName: "i", ItemPrice: 89000,
		Status: "needs_decision", MarketplaceStatus: "REQUESTED", History: json.RawMessage(`[]`), Evidence: json.RawMessage(`[]`),
		CreatedAt: now, SyncedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}
