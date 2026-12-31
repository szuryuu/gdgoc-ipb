package approval_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/store"
	"saksiretur/internal/testdb"
)

var t0 = time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

type fixture struct {
	pool  *pgxpool.Pool
	store *approval.Store
	clock *time.Time
	id    string
	hash  string
	calls []approval.Call
}

// setup membuat toko, kasus, dan persetujuan G2 (dispute + upload_proof) berstatus pending.
func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)

	testdb.SeedCase(t, pool, "shop_t", "R-01", "2612110187")

	calls := []approval.Call{
		{Endpoint: "returns.dispute", Args: map[string]any{"return_sn": "2612110187", "reason": "barang dikirim sesuai pesanan"}},
		{Endpoint: "returns.upload_proof", Args: map[string]any{"return_sn": "2612110187", "files": []string{"paket-bukti.pdf"}}},
	}
	raw, _ := json.Marshal(calls)
	hash := approval.Hash("shop_t", "R-01", "dispute", "2612110187", nil, calls)
	if err := q.CreateApproval(ctx, store.CreateApprovalParams{
		ID: "apr_1", ShopID: "shop_t", CaseID: "R-01", Option: "dispute", Gate: "G2", Title: "Ajukan banding?", Effect: "e",
		Irreversible: true, Calls: raw, CaseRevision: 1, PayloadHash: hash, ExpiresAt: t0.Add(30 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	clock := t0
	s := approval.NewStore(pool, 30*time.Minute)
	s.Now = func() time.Time { return clock }
	return &fixture{pool: pool, store: s, clock: &clock, id: "apr_1", hash: hash, calls: calls}
}

func (f *fixture) consumed(t *testing.T) []string {
	t.Helper()
	var got []string
	if err := f.pool.QueryRow(context.Background(), `SELECT consumed_endpoints FROM approvals WHERE id = $1`, f.id).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestConsumeRejectsAndAccepts(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name string
		do   func(f *fixture, token string) error
		want error // nil = lolos
	}{
		{"tanpa token", func(f *fixture, _ string) error {
			return f.store.Consume(ctx, approval.Grant{PayloadHash: f.hash}, f.calls[0])
		}, approval.ErrNoToken},
		{"token salah", func(f *fixture, _ string) error {
			return f.store.Consume(ctx, approval.Grant{Token: "bukan-token", PayloadHash: f.hash}, f.calls[0])
		}, approval.ErrInvalidToken},
		{"hash beda", func(f *fixture, tok string) error {
			return f.store.Consume(ctx, approval.Grant{Token: tok, PayloadHash: "0000"}, f.calls[0])
		}, approval.ErrPayloadMismatch},
		{"argumen panggilan beda dari yang disetujui", func(f *fixture, tok string) error {
			c := approval.Call{Endpoint: "returns.dispute", Args: map[string]any{"return_sn": "2612110187", "reason": "alasan lain"}}
			return f.store.Consume(ctx, approval.Grant{Token: tok, PayloadHash: f.hash}, c)
		}, approval.ErrPayloadMismatch},
		{"endpoint tidak ada di persetujuan", func(f *fixture, tok string) error {
			c := approval.Call{Endpoint: "returns.confirm", Args: map[string]any{"return_sn": "2612110187"}}
			return f.store.Consume(ctx, approval.Grant{Token: tok, PayloadHash: f.hash}, c)
		}, approval.ErrPayloadMismatch},
		{"kedaluwarsa", func(f *fixture, tok string) error {
			*f.clock = t0.Add(31 * time.Minute)
			return f.store.Consume(ctx, approval.Grant{Token: tok, PayloadHash: f.hash}, f.calls[0])
		}, approval.ErrExpired},
		{"dipakai dua kali", func(f *fixture, tok string) error {
			g := approval.Grant{Token: tok, PayloadHash: f.hash}
			if err := f.store.Consume(ctx, g, f.calls[0]); err != nil {
				return errors.New("pemakaian pertama harus lolos: " + err.Error())
			}
			return f.store.Consume(ctx, g, f.calls[0])
		}, approval.ErrUsed},
		{"benar", func(f *fixture, tok string) error {
			return f.store.Consume(ctx, approval.Grant{Token: tok, PayloadHash: f.hash}, f.calls[0])
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			tok, err := f.store.Issue(ctx, "shop_t", f.id)
			if err != nil {
				t.Fatal(err)
			}
			got := tc.do(f, tok)
			if !errors.Is(got, tc.want) || (tc.want == nil && got != nil) {
				t.Fatalf("err = %v, want %v", got, tc.want)
			}
			wantConsumed := 0
			if tc.want == nil || tc.name == "dipakai dua kali" {
				wantConsumed = 1
			}
			if n := len(f.consumed(t)); n != wantConsumed {
				t.Fatalf("endpoint terpakai = %d (%v), want %d: penolakan tidak boleh menandai terpakai", n, f.consumed(t), wantConsumed)
			}
		})
	}
}

// G2 memakai satu persetujuan untuk dua panggilan; tiap endpoint hanya sekali.
func TestOneApprovalCoversEachCallOnce(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	tok, err := f.store.Issue(ctx, "shop_t", f.id)
	if err != nil {
		t.Fatal(err)
	}
	g := approval.Grant{Token: tok, PayloadHash: f.hash}
	for _, c := range f.calls {
		if err := f.store.Consume(ctx, g, c); err != nil {
			t.Fatalf("%s: %v", c.Endpoint, err)
		}
	}
	for _, c := range f.calls {
		if err := f.store.Consume(ctx, g, c); !errors.Is(err, approval.ErrUsed) {
			t.Fatalf("%s kedua kali: %v, want ErrUsed", c.Endpoint, err)
		}
	}
}

func TestConcurrentConsumeOnlyOneWins(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	tok, _ := f.store.Issue(ctx, "shop_t", f.id)
	g := approval.Grant{Token: tok, PayloadHash: f.hash}

	const n = 12
	var wg sync.WaitGroup
	results := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- f.store.Consume(ctx, g, f.calls[0]) }()
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		if err == nil {
			ok++
		} else if !errors.Is(err, approval.ErrUsed) {
			t.Errorf("kegagalan tak terduga: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d panggilan serentak lolos, want tepat 1", ok)
	}
}

func TestIssue(t *testing.T) {
	ctx := context.Background()
	f := setup(t)

	if _, err := f.store.Issue(ctx, "shop_t", "apr_tidak_ada"); !errors.Is(err, approval.ErrNotIssuable) {
		t.Errorf("id tidak ada: %v", err)
	}

	// persetujuan toko lain tidak bisa dibuka lewat shop_id yang salah
	if _, err := f.store.Issue(ctx, "shop_lain", f.id); !errors.Is(err, approval.ErrNotIssuable) {
		t.Errorf("shop_id salah: %v, want ErrNotIssuable", err)
	}

	// token baru membatalkan token lama
	old, _ := f.store.Issue(ctx, "shop_t", f.id)
	fresh, err := f.store.Issue(ctx, "shop_t", f.id)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.Consume(ctx, approval.Grant{Token: old, PayloadHash: f.hash}, f.calls[0]); !errors.Is(err, approval.ErrInvalidToken) {
		t.Errorf("token lama harus tidak berlaku: %v", err)
	}
	if err := f.store.Consume(ctx, approval.Grant{Token: fresh, PayloadHash: f.hash}, f.calls[0]); err != nil {
		t.Errorf("token baru harus berlaku: %v", err)
	}

	// persetujuan yang sudah lewat batas waktu tidak bisa dibuka lagi
	*f.clock = t0.Add(31 * time.Minute)
	if _, err := f.store.Issue(ctx, "shop_t", f.id); !errors.Is(err, approval.ErrNotIssuable) {
		t.Errorf("persetujuan kedaluwarsa: %v", err)
	}
}

func TestHashIsDeterministicAndSensitive(t *testing.T) {
	calls := []approval.Call{{Endpoint: "returns.offer", Args: map[string]any{"return_sn": "1", "amount": 19200, "x": "y"}}}
	amt, other := int64(19200), int64(19201)
	a := approval.Hash("shop_1", "R-01", "partial", "1", &amt, calls)
	if a != approval.Hash("shop_1", "R-01", "partial", "1", &amt, calls) {
		t.Fatal("hash tidak deterministik")
	}
	// Setiap perubahan satu argumen harus menghasilkan hash berbeda.
	for name, h := range map[string]string{
		"shop_id":       approval.Hash("shop_2", "R-01", "partial", "1", &amt, calls),
		"case_id":       approval.Hash("shop_1", "R-02", "partial", "1", &amt, calls),
		"option":        approval.Hash("shop_1", "R-01", "accept", "1", &amt, calls),
		"return":        approval.Hash("shop_1", "R-01", "partial", "2", &amt, calls),
		"nominal":       approval.Hash("shop_1", "R-01", "partial", "1", &other, calls),
		"tanpa nominal": approval.Hash("shop_1", "R-01", "partial", "1", nil, calls),
		"calls":         approval.Hash("shop_1", "R-01", "partial", "1", &amt, nil),
	} {
		if h == a {
			t.Errorf("hash tidak berubah ketika %s berubah", name)
		}
	}
}
