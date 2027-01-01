package casesync_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/returns"
)

func connectTelegram(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `INSERT INTO telegram_links (code,shop_id,chat_id,expires_at,connected_at)
		VALUES ('Q2ABCD','s1',77,$1,$1)`, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncEnqueuesNewReturnOnceOnlyWhenTelegramConnected(t *testing.T) {
	ctx := context.Background()
	pool, _, s := setup(t, ret("111", "REQUESTED"), ret("222", "REQUESTED"))
	wake := 0
	s.OnNewReturns = func() { wake++ }
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM telegram_outbox WHERE kind='new_return'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("without a Telegram connection got %d notifications", count)
	}
	connectTelegram(t, pool)
	// Existing cases are not backfilled merely because the shop connected.
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM telegram_outbox WHERE kind='new_return'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("old cases were notified: %d", count)
	}
	_, err := pool.Exec(ctx, `DELETE FROM cases`)
	if err != nil {
		t.Fatal(err)
	}
	// Force the fake marketplace to present two newly arrived returns.
	f := &fake{all: []returns.Return{ret("333", "REQUESTED"), ret("444", "REQUESTED")}}
	s.ReturnsFor = func(string) returns.Client { return f }
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM telegram_outbox WHERE kind='new_return'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 || wake != 1 {
		t.Fatalf("outbox count=%d wake=%d, want 2/1", count, wake)
	}
}

func TestSyncNotificationRollsBackWithCaseTransaction(t *testing.T) {
	ctx := context.Background()
	pool, _, s := setup(t, ret("111", "REQUESTED"))
	connectTelegram(t, pool)
	wake := 0
	s.OnNewReturns = func() { wake++ }
	if _, err := pool.Exec(ctx, `CREATE FUNCTION reject_telegram_outbox() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test rollback'; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE TRIGGER reject_telegram_outbox BEFORE INSERT ON telegram_outbox FOR EACH ROW EXECUTE FUNCTION reject_telegram_outbox()`); err != nil {
		t.Fatal(err)
	}
	if err := s.Sync(ctx, "s1"); err == nil {
		t.Fatal("sync unexpectedly succeeded")
	}
	var cases, jobs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM cases`).Scan(&cases); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM telegram_outbox`).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if cases != 0 || jobs != 0 || wake != 0 {
		t.Fatalf("rollback left cases=%d jobs=%d wakes=%d", cases, jobs, wake)
	}
}
