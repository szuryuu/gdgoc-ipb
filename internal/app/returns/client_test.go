package returns_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
	"saksiretur/internal/mock/api"
	"saksiretur/internal/mock/state"
	"saksiretur/internal/testdb"
	"saksiretur/seed"
)

const (
	partner = "1000001"
	key     = "kunci-uji"
)

func mockServer(t *testing.T) *httptest.Server {
	t.Helper()
	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	st, err := state.Load(data, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.New(api.Config{PartnerID: partner, PartnerKey: key, Store: st}))
	t.Cleanup(srv.Close)
	return srv
}

// Mock sungguhan dipakai sebagai lawan uji, sehingga selisih cara menandatangani langsung ketahuan.
func TestMockClientGetReturnList(t *testing.T) {
	srv := mockServer(t)

	t.Run("kredensial benar", func(t *testing.T) {
		c := returns.NewMockClient(srv.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: "2000001"}, nil)
		got, err := c.GetReturnList(context.Background(), returns.ListParams{})
		if err != nil || len(got) != 8 {
			t.Fatalf("got %d retur, err %v; want 8 tanpa error", len(got), err)
		}
		if g := got[0]; g.ReturnSN != "2612110187" || g.Status != "REQUESTED" || g.User.Username != "nadia" || len(g.Item) != 1 || g.Item[0].ItemPrice != 89000 {
			t.Errorf("retur pertama salah: %+v", g)
		}
	})
	t.Run("halaman", func(t *testing.T) {
		c := returns.NewMockClient(srv.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key}, nil)
		p1, err := c.GetReturnList(context.Background(), returns.ListParams{PageNo: 1, PageSize: 5})
		if err != nil || len(p1) != 3 {
			t.Fatalf("halaman 1 ukuran 5: %d retur, err %v; want 3", len(p1), err)
		}
	})
	t.Run("kunci salah", func(t *testing.T) {
		c := returns.NewMockClient(srv.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: "salah"}, nil)
		_, err := c.GetReturnList(context.Background(), returns.ListParams{})
		var me *marketplace.Error
		if !errors.As(err, &me) || me.Status != 403 || me.Code != "error_sign" {
			t.Fatalf("err = %v, want *marketplace.Error 403 error_sign", err)
		}
	})
}

// --- verifikasi persetujuan pada method tulis ---

type approvalFixture struct {
	v     *approval.Store
	c     *returns.MockClient
	clock *time.Time
	hash  string
	token string
}

var t0 = time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

// offerApproval menyiapkan persetujuan G1 "tawarkan refund Rp19.200" dan menerbitkan tokennya.
func offerApproval(t *testing.T) *approvalFixture {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)
	testdb.SeedCase(t, pool, "shop_t", "R-04", "2612110204")

	amount := int64(19200)
	calls := []approval.Call{{Endpoint: "returns.offer", Args: map[string]any{"return_sn": "2612110204", "amount": amount}}}
	raw, _ := json.Marshal(calls)
	hash := approval.Hash("shop_t", "R-04", "partial", "2612110204", &amount, calls)
	if err := store.New(pool).CreateApproval(ctx, store.CreateApprovalParams{
		ID: "apr_1", ShopID: "shop_t", CaseID: "R-04", Option: "partial", Gate: "G1", Title: "t", Effect: "e", Calls: raw,
		CaseRevision: 1, PayloadHash: hash, ExpiresAt: t0.Add(30 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	clock := t0
	v := approval.NewStore(pool, 30*time.Minute)
	v.Now = func() time.Time { return clock }
	tok, err := v.Issue(ctx, "shop_t", "apr_1")
	if err != nil {
		t.Fatal(err)
	}
	srv := mockServer(t) // mock sungguhan: Confirm/Offer sekarang memanggil marketplace tiruan
	return &approvalFixture{v: v, c: returns.NewMockClient(srv.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: "2000001"}, v), clock: &clock, hash: hash, token: tok}
}

func TestWriteMethodsVerifyApproval(t *testing.T) {
	ctx := context.Background()
	const sn = "2612110204"

	for _, tc := range []struct {
		name string
		do   func(f *approvalFixture) error
		want error // errors.Is; returns.ErrNotImplemented = lolos verifikasi (panggilan ke marketplace belum ada)
	}{
		{"tanpa token", func(f *approvalFixture) error {
			return f.c.Offer(ctx, sn, 19200, approval.Grant{PayloadHash: f.hash})
		}, approval.ErrNoToken},
		{"token salah", func(f *approvalFixture) error {
			return f.c.Offer(ctx, sn, 19200, approval.Grant{Token: "palsu", PayloadHash: f.hash})
		}, approval.ErrInvalidToken},
		{"hash beda", func(f *approvalFixture) error {
			return f.c.Offer(ctx, sn, 19200, approval.Grant{Token: f.token, PayloadHash: "beda"})
		}, approval.ErrPayloadMismatch},
		{"nominal beda dari yang disetujui", func(f *approvalFixture) error {
			return f.c.Offer(ctx, sn, 99999, approval.Grant{Token: f.token, PayloadHash: f.hash})
		}, approval.ErrPayloadMismatch},
		{"endpoint lain dengan token yang sama", func(f *approvalFixture) error {
			return f.c.Confirm(ctx, sn, approval.Grant{Token: f.token, PayloadHash: f.hash})
		}, approval.ErrPayloadMismatch},
		{"kedaluwarsa", func(f *approvalFixture) error {
			*f.clock = t0.Add(31 * time.Minute)
			return f.c.Offer(ctx, sn, 19200, approval.Grant{Token: f.token, PayloadHash: f.hash})
		}, approval.ErrExpired},
		{"dipakai dua kali", func(f *approvalFixture) error {
			g := approval.Grant{Token: f.token, PayloadHash: f.hash, ApprovalID: "apr_1"}
			if err := f.c.Offer(ctx, sn, 19200, g); err != nil {
				return errors.New("pemakaian pertama harus lolos: " + err.Error())
			}
			return f.c.Offer(ctx, sn, 19200, g)
		}, approval.ErrUsed},
		{"benar", func(f *approvalFixture) error {
			// Setelah slice 4: Offer benar-benar memanggil marketplace; nil berarti sukses.
			return f.c.Offer(ctx, sn, 19200, approval.Grant{Token: f.token, PayloadHash: f.hash, ApprovalID: "apr_1"})
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := offerApproval(t)
			if err := tc.do(f); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

// Kelima method tulis menolak panggilan tanpa token, dan klien tanpa verifier menolak semuanya (gagal tertutup).
func TestEveryWriteMethodRejectsWithoutToken(t *testing.T) {
	ctx := context.Background()
	f := offerApproval(t)
	none := approval.Grant{}
	clients := map[string]returns.Client{
		"mock":   f.c,
		"shopee": returns.NewShopeeClient("http://x", marketplace.Credentials{}, f.v),
	}
	for name, c := range clients {
		for m, err := range map[string]error{
			"Confirm":     c.Confirm(ctx, "R", none),
			"Offer":       c.Offer(ctx, "R", 1000, none),
			"Dispute":     c.Dispute(ctx, "R", "alasan", none),
			"UploadProof": c.UploadProof(ctx, "R", returns.Proof{}, none),
			"AcceptOffer": c.AcceptOffer(ctx, "R", none),
		} {
			if !errors.Is(err, approval.ErrNoToken) {
				t.Errorf("%s.%s tanpa token: %v, want ErrNoToken", name, m, err)
			}
		}
	}

	bare := returns.NewMockClient("http://x", marketplace.Credentials{}, nil)
	if err := bare.Confirm(ctx, "R", approval.Grant{Token: "apa-saja"}); !errors.Is(err, returns.ErrNoVerifier) {
		t.Errorf("tanpa verifier: %v, want ErrNoVerifier", err)
	}
}

// G2: satu persetujuan mengesahkan dispute dan upload_proof, masing-masing sekali (retry dengan key
// yang sama tidak membuat banding ganda di mock).
func TestDisputeAndUploadProofShareOneApproval(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	testdb.SeedCase(t, pool, "shop_t", "R-01", "2612110187")
	calls := []approval.Call{
		{Endpoint: "returns.dispute", Args: map[string]any{"return_sn": "2612110187", "reason": "dikirim sesuai pesanan"}},
		{Endpoint: "returns.upload_proof", Args: map[string]any{"return_sn": "2612110187", "files": []string{"paket-bukti.pdf"}, "frames": []any{map[string]any{"at": "0:14", "source": "seller"}}, "pdf_sha256": ""}},
	}
	raw, _ := json.Marshal(calls)
	hash := approval.Hash("shop_t", "R-01", "dispute", "2612110187", nil, calls)
	if err := store.New(pool).CreateApproval(ctx, store.CreateApprovalParams{
		ID: "apr_g2", ShopID: "shop_t", CaseID: "R-01", Option: "dispute", Gate: "G2", Title: "t", Effect: "e", Calls: raw,
		CaseRevision: 1, PayloadHash: hash, ExpiresAt: time.Now().Add(30 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	v := approval.NewStore(pool, 30*time.Minute)
	tok, err := v.Issue(ctx, "shop_t", "apr_g2")
	if err != nil {
		t.Fatal(err)
	}
	g := approval.Grant{Token: tok, PayloadHash: hash, ApprovalID: "apr_g2"}
	srv := mockServer(t)
	c := returns.NewMockClient(srv.URL, marketplace.Credentials{PartnerID: partner, PartnerKey: key, ShopID: "2000001"}, v)

	// Retur seed 2612110187 belum diproses: dispute dan upload harus lolos ke mock.
	if err := c.Dispute(ctx, "2612110187", "dikirim sesuai pesanan", g); err != nil {
		t.Fatalf("Dispute: %v", err)
	}
	proof := returns.Proof{Files: []string{"paket-bukti.pdf"}, Frames: []any{map[string]any{"at": "0:14", "source": "seller"}}, File: returns.ProofFile{Name: "paket-bukti.pdf", Data: []byte("%PDF-1.4")}}
	if err := c.UploadProof(ctx, "2612110187", proof, g); err != nil {
		t.Fatalf("UploadProof: %v", err)
	}
	// Panggilan ketiga ditolak verifier (endpoint sudah terpakai), bukan memanggil marketplace lagi.
	if err := c.Dispute(ctx, "2612110187", "dikirim sesuai pesanan", g); !errors.Is(err, approval.ErrUsed) {
		t.Fatalf("Dispute kedua kali: %v, want ErrUsed", err)
	}
	if err := c.UploadProof(ctx, "2612110187", proof, g); !errors.Is(err, approval.ErrUsed) {
		t.Fatalf("UploadProof kedua kali: %v, want ErrUsed", err)
	}
	// Retry menyeluruh (mis. setelah upload_proof gagal): dispute dengan key yang sama idempotent di mock.
	if err := c.Dispute(ctx, "2612110187", "dikirim sesuai pesanan", g); !errors.Is(err, approval.ErrUsed) {
		t.Fatalf("dispute setelah terpakai: %v, want ErrUsed (rollback diserahkan handler)", err)
	}
}
