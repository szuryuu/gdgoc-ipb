package state_test

// Tes Registry: per-toko isolasi, persistensi DB, dan simulasi restart.
// Tidak boleh mengimpor internal/app/... (aturan batas mock).

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/mock/state"
	"saksiretur/internal/platform"
	"saksiretur/seed"
)

// newTestDB membuat database sementara yang sudah dimigrasi untuk tes registry.
// Tidak mengimpor internal/app/store (batasan batas mock).
func newTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	unavailable := func(format string, args ...any) {
		t.Helper()
		if os.Getenv("REQUIRE_DB") != "" {
			t.Fatalf("REQUIRE_DB diisi tetapi database tidak tersedia: "+format, args...)
		}
		t.Skipf("tes DB dilewati: "+format, args...)
	}

	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		base = os.Getenv("DATABASE_URL")
	}
	if base == "" {
		unavailable("TEST_DATABASE_URL/DATABASE_URL kosong")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Buat database sementara dengan nama acak.
	admin, err := pgxpool.New(ctx, base)
	if err != nil {
		unavailable("koneksi DB: %v", err)
	}
	defer admin.Close()

	var suffix [4]byte
	_, _ = rand.Read(suffix[:])
	dbName := "rjmock_" + hex.EncodeToString(suffix[:])

	if _, err := admin.Exec(ctx, `CREATE DATABASE "`+dbName+`"`); err != nil {
		unavailable("CREATE DATABASE: %v", err)
	}

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + dbName
	testURL := u.String()

	if err := platform.Migrate(ctx, testURL); err != nil {
		t.Fatalf("migrasi: %v", err)
	}

	pool, err := pgxpool.New(ctx, testURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel2()
		adm2, _ := pgxpool.New(ctx2, base)
		if adm2 != nil {
			_, _ = adm2.Exec(ctx2, `DROP DATABASE "`+dbName+`" WITH (FORCE)`)
			adm2.Close()
		}
	})
	return pool
}

func seedData(t *testing.T) []byte {
	t.Helper()
	data, err := seed.FS.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func newRegistry(t *testing.T, pool *pgxpool.Pool) *state.Registry {
	t.Helper()
	return state.NewRegistry(seedData(t), pool, func() time.Time {
		return time.Unix(1_800_000_000, 0)
	})
}

// firstReturnSN mengembalikan return_sn pertama dari store toko tersebut.
func firstReturnSN(t *testing.T, r *state.Registry, shopID string) string {
	t.Helper()
	s := r.StoreFor(shopID)
	list, _ := s.Returns(0, 1)
	if len(list) == 0 {
		t.Fatal("tidak ada retur di store")
	}
	return list[0].ReturnSN
}

// TestConfirmTxDBFailureDoesNotMutateMemory: kegagalan commit tidak mengubah state memori.
func TestConfirmTxDBFailureDoesNotMutateMemory(t *testing.T) {
	data := seedData(t)
	s, err := state.Load(data, time.Unix(1_800_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	list, _ := s.Returns(0, 1)
	if len(list) == 0 {
		t.Fatal("tidak ada retur di seed")
	}
	sn := list[0].ReturnSN

	// Simulasikan kegagalan DB: commit selalu error.
	dbFail := func() error { return errors.New("simulated DB error") }
	_, err = s.ConfirmTx(sn, "key-fail", dbFail)
	if err == nil {
		t.Fatal("harus error kalau commit gagal")
	}

	// Memori tidak boleh berubah: status masih REQUESTED.
	det, found := s.Detail(sn)
	if !found {
		t.Fatal("retur tidak ditemukan")
	}
	if det.Status == "ACCEPTED" {
		t.Error("status berubah ke ACCEPTED padahal DB gagal")
	}

	// Confirm berikutnya tanpa commit harus berhasil (key berbeda, belum pernah confirmed).
	newEntry, err := s.Confirm(sn, "key-ok")
	if !newEntry || err != nil {
		t.Errorf("Confirm setelah kegagalan DB: new=%v err=%v", newEntry, err)
	}
}

// TestOfferTxDBFailureDoesNotMutateMemory: kegagalan commit pada Offer tidak mengubah memori.
func TestOfferTxDBFailureDoesNotMutateMemory(t *testing.T) {
	data := seedData(t)
	s, err := state.Load(data, time.Unix(1_800_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	list, _ := s.Returns(0, 1)
	sn := list[0].ReturnSN

	dbFail := func() error { return errors.New("simulated DB error") }
	_, err = s.OfferTx(sn, 50000, "offer-fail", dbFail)
	if err == nil {
		t.Fatal("harus error kalau commit gagal")
	}

	// Confirm harus masih bisa dilakukan (Offer tidak tersimpan di memori).
	newEntry, err := s.Confirm(sn, "confirm-after-failed-offer")
	if !newEntry || err != nil {
		t.Errorf("Confirm setelah Offer gagal: new=%v err=%v", newEntry, err)
	}
}

func TestAutoAcceptPastDueDateRejectsSellerActions(t *testing.T) {
	data := bytes.Replace(seedData(t), []byte(`"due_in_min": 95`), []byte(`"due_in_min": -1`), 1)
	s, err := state.Load(data, time.Unix(1_800_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	const sn = "2612110172"
	detail, found := s.Detail(sn)
	if !found {
		t.Fatal("retur tenggat tidak ditemukan")
	}
	if detail.Status != "AUTO_ACCEPTED" {
		t.Fatalf("status = %q, want AUTO_ACCEPTED", detail.Status)
	}
	if _, err := s.Confirm(sn, "seller-confirm"); !errors.Is(err, state.ErrDeadlinePassed) {
		t.Fatalf("confirm error = %v, want ErrDeadlinePassed", err)
	}
	if _, err := s.Offer(sn, 1000, "seller-offer"); !errors.Is(err, state.ErrDeadlinePassed) {
		t.Fatalf("offer error = %v, want ErrDeadlinePassed", err)
	}
	if _, err := s.Dispute(sn, "alasan", "seller-dispute"); !errors.Is(err, state.ErrDeadlinePassed) {
		t.Fatalf("dispute error = %v, want ErrDeadlinePassed", err)
	}
}

// TestRegistryTwoShopsIsolated: dua toko tidak berbagi state.
func TestRegistryTwoShopsIsolated(t *testing.T) {
	reg := newRegistry(t, nil) // tanpa DB (memory only)

	shopA, shopB := "shop_a", "shop_b"
	snA := firstReturnSN(t, reg, shopA)

	// Konfirmasi di toko A.
	newEntry, err := reg.Confirm(shopA, snA, "key-a")
	if err != nil || !newEntry {
		t.Fatalf("Confirm shopA: err=%v, new=%v", err, newEntry)
	}

	// Toko B tidak terkena.
	storeB := reg.StoreFor(shopB)
	det, found := storeB.Detail(snA)
	if !found {
		t.Skip("snA tidak ada di seed toko B — ini tidak mungkin terjadi (seed sama)")
	}
	if det.Status == "ACCEPTED" {
		t.Errorf("toko B terpengaruh konfirmasi toko A: status = %q", det.Status)
	}
}

// TestRegistryConfirmIdempotent: konfirmasi kedua dengan key yang sama mengembalikan false.
func TestRegistryConfirmIdempotent(t *testing.T) {
	reg := newRegistry(t, nil)
	sn := firstReturnSN(t, reg, "shop_x")

	new1, err1 := reg.Confirm("shop_x", sn, "key-1")
	new2, err2 := reg.Confirm("shop_x", sn, "key-1")

	if !new1 || err1 != nil {
		t.Errorf("konfirmasi pertama: new=%v err=%v", new1, err1)
	}
	if new2 || err2 != nil {
		t.Errorf("konfirmasi kedua (idempotent): new=%v err=%v (want false, nil)", new2, err2)
	}
}

// TestRegistryPersistenceAcrossRestart simulasikan restart: Registry baru baca dari DB.
func TestRegistryPersistenceAcrossRestart(t *testing.T) {
	pool := newTestDB(t)
	shopID := "shop_persist_test"
	data := seedData(t)
	fixedNow := time.Unix(1_800_000_000, 0)

	// Registry pertama: konfirmasi satu retur.
	reg1 := state.NewRegistry(data, pool, func() time.Time { return fixedNow })
	sn := firstReturnSN(t, reg1, shopID)
	_, err := reg1.Confirm(shopID, sn, "key-persist")
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}

	// Verifikasi state sudah tersimpan di DB.
	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM mock.shop_state WHERE marketplace_shop_id = $1`, shopID,
	).Scan(&count); err != nil || count != 1 {
		t.Fatalf("mock.shop_state tidak diisi: count=%d err=%v", count, err)
	}

	// Registry kedua (simulasi restart): baca dari DB.
	reg2 := state.NewRegistry(data, pool, func() time.Time { return fixedNow })
	store2 := reg2.StoreFor(shopID)
	det, found := store2.Detail(sn)
	if !found {
		t.Fatal("retur tidak ditemukan di registry baru")
	}
	if det.Status != "ACCEPTED" {
		t.Errorf("status setelah restart: %q, want ACCEPTED", det.Status)
	}

	// Konfirmasi ulang dengan key yang sama harus idempotent (tidak error).
	newEntry, err := reg2.Confirm(shopID, sn, "key-persist")
	if err != nil || newEntry {
		t.Errorf("konfirmasi ulang setelah restart: new=%v err=%v (want false, nil)", newEntry, err)
	}
}

// TestRegistryDemoEvidencePersistsAcrossRestart ensures demo return metadata and evidence survive a mock restart.
func TestRegistryDemoEvidencePersistsAcrossRestart(t *testing.T) {
	pool := newTestDB(t)
	shopID := "shop_demo_restart"
	fixedNow := time.Unix(1_800_000_000, 0)
	ret := state.Return{
		ReturnSN: "DEMO-MOCK-RESTART", OrderSN: "ORDER-RESTART", Reason: "ITEM_DAMAGED",
		TextReason: "Barang retak", RefundAmount: 89000, Currency: "IDR", CreateTime: fixedNow.Unix(),
		UpdateTime: fixedNow.Unix(), DueDate: fixedNow.Add(48 * time.Hour).Unix(), Status: "REQUESTED",
		User: state.User{Username: "uji"}, Item: []state.Item{{Name: "Botol uji", ItemPrice: 89000, Amount: 1}},
	}
	order := state.Order{OrderSN: ret.OrderSN, OrderStatus: "COMPLETED", TotalAmount: ret.RefundAmount}
	evidence := []state.Evidence{{Name: "buyer.mp4", Type: "video"}, {Name: "packing.mp4", Type: "video"}}

	reg1 := state.NewRegistry(seedData(t), pool, func() time.Time { return fixedNow })
	if err := reg1.RegisterDemo(shopID, ret, order, evidence); err != nil {
		t.Fatalf("RegisterDemo: %v", err)
	}

	reg2 := state.NewRegistry(seedData(t), pool, func() time.Time { return fixedNow })
	store2 := reg2.StoreFor(shopID)
	detail, found := store2.Detail(ret.ReturnSN)
	if !found || len(detail.Evidence) != 2 || detail.Evidence[1].Name != "packing.mp4" {
		t.Fatalf("detail setelah restart: found=%t evidence=%v", found, detail.Evidence)
	}
	if !store2.HasEvidence(ret.ReturnSN, "buyer.mp4") || store2.HasEvidence(ret.ReturnSN, "../cases.json") {
		t.Fatal("daftar bukti setelah restart tidak membatasi nama secara tepat")
	}
	if got, found := store2.Order(order.OrderSN); !found || got.OrderSN != order.OrderSN {
		t.Fatalf("order setelah restart: found=%t order=%+v", found, got)
	}
}

// TestRegistryOfferPersists: tawaran tersimpan di DB dan dimuat ulang.
func TestRegistryOfferPersists(t *testing.T) {
	pool := newTestDB(t)
	shopID := "shop_offer_test"
	data := seedData(t)
	fixedNow := time.Unix(1_800_000_000, 0)

	reg1 := state.NewRegistry(data, pool, func() time.Time { return fixedNow })
	sn := firstReturnSN(t, reg1, shopID)
	_, err := reg1.Offer(shopID, sn, 50000, "offer-key-1")
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}

	// Registry baru baca dari DB.
	reg2 := state.NewRegistry(data, pool, func() time.Time { return fixedNow })

	// Konfirmasi di registry baru harus gagal (sudah ditawarkan).
	_, err = reg2.Confirm(shopID, sn, "confirm-after-offer")
	if err == nil {
		t.Error("Confirm setelah Offer harus gagal (ErrAlreadyDone)")
	}
}

// TestSeededDisputeCanReceiveResult ensures a seeded in-progress appeal remains usable by
// the developer outcome control just like an appeal submitted during the demo.
func TestSeededDisputeCanReceiveResult(t *testing.T) {
	data := seedData(t)
	const seededDisputeSN = "2612090133"
	for _, result := range []string{"won", "lost"} {
		t.Run(result, func(t *testing.T) {
			s, err := state.Load(data, time.Unix(1_800_000_000, 0))
			if err != nil {
				t.Fatal(err)
			}
			if s.Disputed(seededDisputeSN) == nil {
				t.Fatalf("seeded SELLER_DISPUTE %s has no dispute record", seededDisputeSN)
			}
			if _, err := s.SetDisputeResult(seededDisputeSN, result); err != nil {
				t.Fatalf("SetDisputeResult: %v", err)
			}
			detail, found := s.Detail(seededDisputeSN)
			if !found || detail.Status != "CLOSED" || detail.DisputeResult != result {
				t.Fatalf("after result: found=%t status=%q result=%q, want true/CLOSED/%s", found, detail.Status, detail.DisputeResult, result)
			}
		})
	}
}

// TestRegistryDisputePersists: banding, bukti, dan hasil banding bertahan saat restart.
func TestRegistryDisputePersists(t *testing.T) {
	pool := newTestDB(t)
	shopID := "shop_dispute_test"
	data := seedData(t)
	fixedNow := time.Unix(1_800_000_000, 0)

	reg1 := state.NewRegistry(data, pool, func() time.Time { return fixedNow })
	sn := firstReturnSN(t, reg1, shopID)
	if _, err := reg1.Dispute(shopID, sn, "dikirim sesuai pesanan", "dispute-key-1"); err != nil {
		t.Fatalf("Dispute: %v", err)
	}
	if _, err := reg1.UploadProof(shopID, sn, "dispute-key-1", []state.ProofFile{{Name: "paket-bukti.pdf", Size: 42, Sha256: "abc"}}); err != nil {
		t.Fatalf("UploadProof: %v", err)
	}
	if _, err := reg1.SetDisputeResult(shopID, sn, "won"); err != nil {
		t.Fatalf("SetDisputeResult: %v", err)
	}

	// Restart: status CLOSED, hasil won, catatan bukti masih ada, dan aksi lama tetap idempotent.
	reg2 := state.NewRegistry(data, pool, func() time.Time { return fixedNow })
	store2 := reg2.StoreFor(shopID)
	det, found := store2.Detail(sn)
	if !found {
		t.Fatal("retur tidak ditemukan setelah restart")
	}
	if det.Status != "CLOSED" || det.DisputeResult != "won" {
		t.Errorf("setelah restart: status=%q result=%q, want CLOSED/won", det.Status, det.DisputeResult)
	}
	if _, err := reg2.Dispute(shopID, sn, "alasan", "dispute-key-1"); err != nil {
		t.Errorf("banding idempotent setelah restart: %v", err)
	}
	if _, err := reg2.SetDisputeResult(shopID, sn, "lost"); err != nil {
		t.Errorf("hasil banding idempotent setelah restart: %v", err)
	}
	if _, err := reg2.UploadProof(shopID, sn, "dispute-key-1", []state.ProofFile{{Name: "lagi.pdf", Size: 1, Sha256: "x"}}); err != nil {
		t.Errorf("unggah bukti idempotent setelah restart: %v", err)
	}
}
