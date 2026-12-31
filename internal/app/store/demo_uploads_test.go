package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"saksiretur/internal/app/store"
	"saksiretur/internal/testdb"
)

func demoShop(t *testing.T, q *store.Queries, id string) {
	t.Helper()
	if _, err := q.UpsertShop(context.Background(), store.UpsertShopParams{
		ID: id, Name: "Rumah Rapi", Initials: "RR", Marketplace: "shopee",
		MarketplaceShopID: pgtype.Text{String: id, Valid: true}, Connected: true, Demo: true,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTryClaimDemoUploadSaysWhichLimitWasHit(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	demoShop(t, q, "shop_demo_a")
	demoShop(t, q, "shop_demo_b")
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	claim := func(shop string, globalCap, shopCap int) store.DemoUploadDenied {
		t.Helper()
		_, denied, err := store.TryClaimDemoUpload(ctx, pool, shop, now, globalCap, shopCap)
		if err != nil {
			t.Fatal(err)
		}
		return denied
	}

	// Batas per toko 2: dua diterima, ketiga ditolak karena toko; toko lain masih bisa.
	for i := 0; i < 2; i++ {
		if d := claim("shop_demo_a", 10, 2); d != store.DemoUploadOK {
			t.Fatalf("klaim ke-%d: %v", i+1, d)
		}
	}
	if d := claim("shop_demo_a", 10, 2); d != store.DemoUploadShopFull {
		t.Errorf("klaim ke-3 toko A = %v, want DemoUploadShopFull", d)
	}
	if d := claim("shop_demo_b", 10, 2); d != store.DemoUploadOK {
		t.Errorf("toko B = %v, want diterima", d)
	}
	// Nilai batas dibaca dari argumen: naik ke 3 membuka satu slot toko A.
	if d := claim("shop_demo_a", 10, 3); d != store.DemoUploadOK {
		t.Errorf("toko A dengan batas 3 = %v, want diterima", d)
	}
	// Total hari ini 4; batas global 4 menolak, dan global didahulukan dari batas toko.
	if d := claim("shop_demo_b", 4, 2); d != store.DemoUploadGlobalFull {
		t.Errorf("batas global 4 = %v, want DemoUploadGlobalFull", d)
	}
	// Batas < 1 menutup unggahan, tanpa menyentuh penghitung.
	if d := claim("shop_demo_b", 0, 2); d != store.DemoUploadGlobalFull {
		t.Errorf("batas global 0 = %v, want DemoUploadGlobalFull", d)
	}
	if d := claim("shop_demo_b", 10, 0); d != store.DemoUploadShopFull {
		t.Errorf("batas toko 0 = %v, want DemoUploadShopFull", d)
	}
	var global int
	if err := pool.QueryRow(ctx, `SELECT count FROM demo_upload_global_usage WHERE day = '2026-12-25'`).Scan(&global); err != nil || global != 4 {
		t.Errorf("penghitung global = %d (%v), want 4: klaim ditolak tidak boleh menambah", global, err)
	}
}

func TestDemoUploadResetAtIsNextMidnightWIB(t *testing.T) {
	for _, tc := range []struct{ now, want string }{
		{"2026-12-25T10:37:00Z", "2026-12-25T17:00:00Z"}, // 17.37 WIB -> 00.00 WIB berikutnya
		{"2026-12-25T16:59:59Z", "2026-12-25T17:00:00Z"},
		{"2026-12-25T17:00:00Z", "2026-12-26T17:00:00Z"}, // tepat 00.00 WIB: hari baru, reset hari berikutnya
		{"2026-12-31T20:00:00Z", "2027-01-01T17:00:00Z"}, // 03.00 WIB 1 Jan -> tengah malam 2 Jan
	} {
		now, _ := time.Parse(time.RFC3339, tc.now)
		want, _ := time.Parse(time.RFC3339, tc.want)
		if got := store.DemoUploadResetAt(now); !got.Equal(want) {
			t.Errorf("DemoUploadResetAt(%s) = %s, want %s", tc.now, got.UTC(), want)
		}
	}
}

func TestNextDemoShopFreeAt(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	if at, err := q.NextDemoShopFreeAt(ctx); err != nil || !at.IsZero() {
		t.Fatalf("tanpa toko demo: at=%v err=%v, want zero", at, err)
	}
	demoShop(t, q, "shop_demo_a")
	demoShop(t, q, "shop_demo_b")
	expA := time.Now().Add(5 * time.Hour).Truncate(time.Second)
	expB := time.Now().Add(9 * time.Hour).Truncate(time.Second)
	for shop, exp := range map[string]time.Time{"shop_demo_a": expA, "shop_demo_b": expB} {
		if _, err := pool.Exec(ctx, `INSERT INTO sessions (token_hash, shop_id, user_name, user_email, user_initials, expires_at) VALUES ($1, $2, 'D', 'd@x.test', 'D', $3)`, "h-"+shop, shop, exp); err != nil {
			t.Fatal(err)
		}
	}
	at, err := q.NextDemoShopFreeAt(ctx)
	if err != nil || !at.Equal(expA) {
		t.Errorf("at = %v (%v), want sesi toko A yang habis lebih dulu: %v", at, err, expA)
	}
}
