package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"saksiretur/internal/app/store"
	"saksiretur/internal/testdb"
)

func TestTimeoutBuyerRepliesUsesResponseDeadlineAndFallback(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	const shopID = "shop_timeout"
	if _, err := q.UpsertShop(ctx, store.UpsertShopParams{
		ID: shopID, Name: "Rumah Rapi", Initials: "RR", Marketplace: "shopee",
		MarketplaceShopID: pgtype.Text{String: shopID, Valid: true}, Connected: true, Demo: true,
	}); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		id       string
		sent     time.Time
		deadline *time.Time
		want     string
	}{
		{id: "fallback-expired", sent: now.Add(-25 * time.Hour), want: "timeout"},
		{id: "deadline-buffer-passed", sent: now.Add(-time.Hour), deadline: ptrTime(now.Add(5*time.Hour + 59*time.Minute)), want: "timeout"},
		{id: "deadline-buffer-remains", sent: now.Add(-time.Hour), deadline: ptrTime(now.Add(6*time.Hour + time.Minute)), want: "waiting"},
		{id: "max-wait-expired", sent: now.Add(-25 * time.Hour), deadline: ptrTime(now.Add(48 * time.Hour)), want: "timeout"},
		{id: "within-fallback", sent: now.Add(-23 * time.Hour), want: "waiting"},
	}
	for i, tc := range tests {
		if err := q.InsertCase(ctx, store.InsertCaseParams{
			ShopID: shopID, ID: tc.id, Seq: int32(i + 1), ReturnSn: "return-" + tc.id, OrderSn: "order-" + tc.id,
			Title: "Pembeli bilang barang rusak", Reason: "Barang rusak", ReasonCode: "BROKEN", ItemName: "Tas", ItemPrice: 100000,
			Status: "awaiting_buyer", MarketplaceStatus: "REQUESTED", DeadlineAt: tc.deadline,
			Outcome: []byte("null"), BuyerMasked: "Pembeli ••", History: []byte("[]"), Evidence: []byte("[]"),
			CreatedAt: now, SyncedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE cases SET buyer_reply_status = 'waiting', buyer_question_sent_at = $3 WHERE shop_id = $1 AND id = $2`, shopID, tc.id, tc.sent); err != nil {
			t.Fatal(err)
		}
	}

	count, err := store.TimeoutBuyerReplies(ctx, pool, now, 24*time.Hour, 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("timed out %d cases, want 3", count)
	}
	for _, tc := range tests {
		var got string
		if err := pool.QueryRow(ctx, `SELECT buyer_reply_status FROM cases WHERE shop_id = $1 AND id = $2`, shopID, tc.id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("case %s status = %q, want %q", tc.id, got, tc.want)
		}
	}
}

func ptrTime(t time.Time) *time.Time { return &t }
