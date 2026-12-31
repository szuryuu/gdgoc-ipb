package casesync_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/casesync"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
	"saksiretur/internal/testdb"
)

// fake hanya mengisi GetReturnList dan GetReturnDetail; method lain nil dan akan panik bila dipanggil.
type fake struct {
	returns.Client
	mu        sync.Mutex
	all       []returns.Return
	err       error
	detailErr error
	evidence  map[string][]returns.EvidenceFile
	lists     int
	details   map[string]int // jumlah get_return_detail per return_sn
	listDelay time.Duration
}

func (f *fake) GetReturnList(_ context.Context, p returns.ListParams) ([]returns.Return, error) {
	if f.listDelay > 0 {
		time.Sleep(f.listDelay)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists++
	if f.err != nil {
		return nil, f.err
	}
	start := p.PageNo * p.PageSize
	if start >= len(f.all) {
		return []returns.Return{}, nil
	}
	end := min(start+p.PageSize, len(f.all))
	return append([]returns.Return(nil), f.all[start:end]...), nil
}

func (f *fake) GetReturnDetail(_ context.Context, sn string) (returns.ReturnDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.details == nil {
		f.details = map[string]int{}
	}
	f.details[sn]++
	if f.detailErr != nil {
		return returns.ReturnDetail{}, f.detailErr
	}
	for _, r := range f.all {
		if r.ReturnSN == sn {
			ev := append([]returns.EvidenceFile{}, f.evidence[sn]...)
			return returns.ReturnDetail{Return: r, Evidence: ev}, nil
		}
	}
	return returns.ReturnDetail{}, fmt.Errorf("return %s tidak dikenal", sn)
}

var t0 = time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

func ret(sn, status string) returns.Return {
	r := returns.Return{
		ReturnSN: sn, OrderSN: "O" + sn, Reason: "ITEM_DAMAGED", TextReason: "Kap lampunya retak", RefundAmount: 149000,
		CreateTime: t0.Add(-3 * time.Hour).Unix(), UpdateTime: t0.Add(-time.Hour).Unix(), DueDate: t0.Add(95 * time.Minute).Unix(), Status: status,
		Item: []returns.Item{{Name: "Lampu meja LED", ItemPrice: 149000, Amount: 1}},
	}
	r.User.Username = "rudi"
	r.Image = []string{"http://mock/media/lampcrack.svg"}
	return r
}

func setup(t *testing.T, list ...returns.Return) (*pgxpool.Pool, *fake, *casesync.Syncer) {
	t.Helper()
	pool := testdb.New(t)
	if _, err := store.New(pool).UpsertShop(context.Background(), store.UpsertShopParams{ID: "s1", Name: "Toko", Initials: "T", Marketplace: "shopee", Connected: true}); err != nil {
		t.Fatal(err)
	}
	f := &fake{all: list}
	return pool, f, &casesync.Syncer{Pool: pool, ReturnsFor: func(string) returns.Client { return f }, Now: func() time.Time { return t0 }}
}

func rows(t *testing.T, pool *pgxpool.Pool) map[string]store.ListCasesRow {
	t.Helper()
	list, err := store.New(pool).ListCases(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]store.ListCasesRow{}
	for _, c := range list {
		m[c.ID] = c
	}
	return m
}

func TestSyncNumbersInArrivalOrderAndIsStable(t *testing.T) {
	ctx := context.Background()
	pool, f, s := setup(t, ret("111", "REQUESTED"), ret("222", "REQUESTED"))
	for i := 0; i < 2; i++ { // sinkron ulang tidak menggandakan
		if err := s.Sync(ctx, "s1"); err != nil {
			t.Fatal(err)
		}
	}
	got := rows(t, pool)
	if len(got) != 2 || got["R-01"].ReturnSn != "111" || got["R-02"].ReturnSn != "222" {
		t.Fatalf("setelah dua sinkron: %v", got)
	}

	// retur baru yang datang kemudian mendapat nomor berikutnya, meski urutannya di daftar marketplace di depan
	f.all = append([]returns.Return{ret("333", "REQUESTED")}, f.all...)
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	got = rows(t, pool)
	if len(got) != 3 || got["R-03"].ReturnSn != "333" || got["R-01"].ReturnSn != "111" {
		t.Fatalf("nomor harus tetap: %v", got)
	}
}

func TestSyncStoresEvidence(t *testing.T) {
	ctx := context.Background()
	pool, f, s := setup(t, ret("111", "REQUESTED"))
	f.evidence = map[string][]returns.EvidenceFile{"111": {{Name: "lampcrack.svg", Type: "image"}}}
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT evidence FROM cases WHERE id = 'R-01'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var got []returns.EvidenceFile
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "lampcrack.svg" || got[0].Type != "image" {
		t.Fatalf("evidence = %v", got)
	}

	// sinkron ulang memperbarui daftar bukti (data marketplace, bukan hasil pemeriksaan)
	f.evidence["111"] = []returns.EvidenceFile{{Name: "lampcrack2.svg", Type: "image"}}
	f.all[0].UpdateTime++ // marketplace menaikkan update_time saat ada perubahan
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	_ = pool.QueryRow(ctx, `SELECT evidence FROM cases WHERE id = 'R-01'`).Scan(&raw)
	if !bytes.Contains(raw, []byte("lampcrack2.svg")) || bytes.Contains(raw, []byte("lampcrack.svg\"")) {
		t.Fatalf("bukti harus mengikuti marketplace: %s", raw)
	}
}

func TestSyncDetailFailureLeavesDataUntouched(t *testing.T) {
	ctx := context.Background()
	pool, f, s := setup(t, ret("111", "REQUESTED"))
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	f.detailErr = fmt.Errorf("detail retur tidak bisa diambil")
	f.all[0].UpdateTime++ // retur berubah, jadi detailnya harus diambil
	if err := s.Sync(ctx, "s1"); err == nil {
		t.Fatal("kegagalan detail harus melaporkan galat")
	}
	if got := rows(t, pool); len(got) != 1 {
		t.Fatalf("data lama harus utuh: %v", got)
	}
}

func TestSyncMapsFields(t *testing.T) {
	ctx := context.Background()
	odd := ret("444", "REQUESTED")
	odd.Reason, odd.TextReason, odd.User.Username, odd.Image, odd.DueDate, odd.Item = "SESUATU_BARU", "", "ab", nil, 0, nil
	pool, _, s := setup(t, ret("111", "REQUESTED"), odd)
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	var buyer, reasonCode string
	got := rows(t, pool)
	if err := pool.QueryRow(ctx, `SELECT buyer_masked, reason_code FROM cases WHERE id = 'R-01'`).Scan(&buyer, &reasonCode); err != nil {
		t.Fatal(err)
	}

	a := got["R-01"]
	if a.Title != "Pembeli bilang kap lampunya retak" || a.Reason != "Barang rusak" || a.ItemName != "Lampu meja LED" || a.ItemPrice != 149000 ||
		a.Status != "not_checked" || buyer != "r***i" || reasonCode != "ITEM_DAMAGED" || !a.ThumbUrl.Valid || a.Suggestion != nil || a.Outcome != nil {
		t.Errorf("R-01: %+v buyer=%q", a, buyer)
	}
	if a.DeadlineAt == nil || !a.DeadlineAt.Equal(t0.Add(95*time.Minute)) {
		t.Errorf("deadline = %v", a.DeadlineAt)
	}

	b := got["R-02"] // semua serba kurang: tidak boleh gagal
	if b.Title != "Pembeli mengajukan retur" || b.Reason != "Alasan lain" || b.ThumbUrl.Valid || b.DeadlineAt != nil || b.ItemPrice != 149000 {
		t.Errorf("R-02: %+v", b)
	}
	var m2 string
	_ = pool.QueryRow(ctx, `SELECT buyer_masked FROM cases WHERE id = 'R-02'`).Scan(&m2)
	if m2 != "a***" {
		t.Errorf("nama pendek disamarkan jadi %q", m2)
	}
}

// Hasil banding dari marketplace (mock): won dan lost memetakan ke done dengan outcome yang tepat,
// riwayat kasus ditambah sekali saja walau disinkronkan berulang.
func TestSyncDisputeOutcomes(t *testing.T) {
	ctx := context.Background()
	won := ret("111", "CLOSED")
	won.DisputeResult = "won"
	lost := ret("222", "CLOSED")
	lost.DisputeResult = "lost"
	pool, _, s := setup(t, won, lost)
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	got := rows(t, pool)
	type outcome struct {
		Type   string `json:"type"`
		Amount int64  `json:"amount"`
	}
	var o1, o2 outcome
	if err := json.Unmarshal(got["R-01"].Outcome, &o1); err != nil || o1.Type != "appeal_won" {
		t.Fatalf("R-01 outcome: %s err=%v, want appeal_won", got["R-01"].Outcome, err)
	}
	if err := json.Unmarshal(got["R-02"].Outcome, &o2); err != nil || o2.Type != "appeal_lost" || o2.Amount != 149000 {
		t.Fatalf("R-02 outcome: %s err=%v, want appeal_lost 149000", got["R-02"].Outcome, err)
	}
	if got["R-01"].Status != "done" || got["R-02"].Status != "done" {
		t.Fatalf("status harus done: %+v %+v", got["R-01"].Status, got["R-02"].Status)
	}

	// Sinkron ulang: entri riwayat hasil tidak boleh ganda.
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	var hist []map[string]any
	if err := pool.QueryRow(ctx, `SELECT history FROM cases WHERE id = 'R-01'`).Scan(&hist); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, h := range hist {
		if strings.Contains(h["text"].(string), "mengabulkan") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("entri riwayat hasil banding = %d, want tepat 1: %v", count, hist)
	}
}

func TestSyncKeepsAnalysisAndFollowsMarketplaceTransitions(t *testing.T) {
	ctx := context.Background()
	pool, f, s := setup(t, ret("111", "REQUESTED"), ret("222", "REQUESTED"), ret("333", "REQUESTED"))
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}

	// hasil pemeriksaan agen (belum ada kodenya): R-01 sudah needs_decision dengan saran
	if _, err := pool.Exec(ctx, `UPDATE cases SET status = 'needs_decision', suggestion = '{"option":"accept"}', analysis = '{"verdict":{},"options":[]}' WHERE id = 'R-01'`); err != nil {
		t.Fatal(err)
	}
	f.all[0].DueDate = t0.Add(10 * time.Minute).Unix() // tenggat bergeser
	f.all[0].UpdateTime++
	f.all[1].Status = "ACCEPTED"
	f.all[2].Status = "SELLER_DISPUTE"
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	got := rows(t, pool)

	if g := got["R-01"]; g.Status != "needs_decision" || string(g.Suggestion) != `{"option": "accept"}` || !g.DeadlineAt.Equal(t0.Add(10*time.Minute)) {
		t.Errorf("REQUESTED tidak boleh menimpa hasil pemeriksaan, tenggat harus ikut marketplace: %+v", g)
	}
	g2 := got["R-02"]
	var out struct {
		Type   string `json:"type"`
		Amount int64  `json:"amount"`
		At     string `json:"at"`
	}
	if g2.Status != "done" || json.Unmarshal(g2.Outcome, &out) != nil || out.Type != "accepted" || out.Amount != 149000 || out.At != t0.Add(-time.Hour).Format(time.RFC3339) {
		t.Errorf("ACCEPTED -> done dengan outcome: %+v outcome=%s", g2, g2.Outcome)
	}
	if g3 := got["R-03"]; g3.Status != "appeal_in_progress" {
		t.Errorf("SELLER_DISPUTE -> appeal_in_progress: %+v", g3)
	}
}

func TestSyncMapsAutoAccepted(t *testing.T) {
	ctx := context.Background()
	pool, _, s := setup(t, ret("111", "AUTO_ACCEPTED"))
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	got := rows(t, pool)["R-01"]
	var out struct {
		Type string `json:"type"`
	}
	if got.Status != "done" || json.Unmarshal(got.Outcome, &out) != nil || out.Type != "auto_accepted" {
		t.Fatalf("AUTO_ACCEPTED mapping: status=%q outcome=%s", got.Status, got.Outcome)
	}
}

func TestSyncPaginates(t *testing.T) {
	ctx := context.Background()
	var list []returns.Return
	for i := 0; i < 120; i++ { // lebih dari dua halaman (ukuran 50)
		list = append(list, ret(fmt.Sprintf("sn%03d", i), "REQUESTED"))
	}
	pool, _, s := setup(t, list...)
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	got := rows(t, pool)
	if len(got) != 120 || got["R-120"].ReturnSn != "sn119" || got["R-01"].ReturnSn != "sn000" {
		t.Fatalf("%d kasus tersimpan, want 120 berurutan", len(got))
	}
}

func TestConcurrentSyncDoesNotDuplicateOrReuseNumbers(t *testing.T) {
	ctx := context.Background()
	pool, _, s := setup(t, ret("111", "REQUESTED"), ret("222", "REQUESTED"), ret("333", "REQUESTED"), ret("444", "REQUESTED"))

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- s.Sync(ctx, "s1") }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("sinkron serentak gagal: %v", err)
		}
	}
	got := rows(t, pool)
	if len(got) != 4 {
		t.Fatalf("%d kasus, want 4: %v", len(got), got)
	}
	for i := 1; i <= 4; i++ {
		if _, ok := got[fmt.Sprintf("R-%02d", i)]; !ok {
			t.Errorf("nomor R-%02d hilang", i)
		}
	}
}

func TestSyncFailureLeavesDataUntouched(t *testing.T) {
	ctx := context.Background()
	pool, f, s := setup(t, ret("111", "REQUESTED"))
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	f.err = fmt.Errorf("marketplace mati")
	if err := s.Sync(ctx, "s1"); err == nil {
		t.Fatal("kegagalan marketplace harus dilaporkan")
	}
	if got := rows(t, pool); len(got) != 1 {
		t.Fatalf("data lama harus utuh: %v", got)
	}
}

// Dua toko dengan akun marketplace berbeda: masing-masing mendapat klien sendiri, kasus sendiri, dan nomor R-01 sendiri.
func TestSyncIsPerShop(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)
	for id, mp := range map[string]string{"shop_a": "mp-A", "shop_b": "mp-B"} {
		if _, err := q.UpsertShop(ctx, store.UpsertShopParams{ID: id, Name: id, Initials: "X", Marketplace: "shopee", Connected: true,
			MarketplaceShopID: pgtype.Text{String: mp, Valid: true}}); err != nil {
			t.Fatal(err)
		}
	}
	byMarketplaceShop := map[string]*fake{
		"mp-A": {all: []returns.Return{ret("A1", "REQUESTED"), ret("A2", "REQUESTED")}},
		"mp-B": {all: []returns.Return{ret("B1", "REQUESTED")}},
	}
	var asked []string
	s := &casesync.Syncer{Pool: pool, Now: func() time.Time { return t0 }, ReturnsFor: func(mp string) returns.Client {
		asked = append(asked, mp)
		return byMarketplaceShop[mp]
	}}

	for _, shop := range []string{"shop_a", "shop_b"} {
		if err := s.Sync(ctx, shop); err != nil {
			t.Fatal(err)
		}
	}
	if len(asked) != 2 || asked[0] != "mp-A" || asked[1] != "mp-B" {
		t.Fatalf("klien harus diminta per marketplace_shop_id toko: %v", asked)
	}
	a, _ := q.ListCases(ctx, "shop_a")
	b, _ := q.ListCases(ctx, "shop_b")
	if len(a) != 2 || a[0].ID != "R-01" || a[0].ReturnSn != "A1" || a[1].ID != "R-02" {
		t.Errorf("toko A: %+v", a)
	}
	if len(b) != 1 || b[0].ID != "R-01" || b[0].ReturnSn != "B1" {
		t.Errorf("toko B harus punya R-01 sendiri dan tidak melihat kasus toko A: %+v", b)
	}

	if err := s.Sync(ctx, "shop_tidak_ada"); err == nil {
		t.Errorf("toko yang tidak ada harus ditolak")
	}
}

func (f *fake) counts() (lists, details int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, n := range f.details {
		details += n
	}
	return f.lists, details
}

func TestSyncSkipsDetailForUnchangedReturns(t *testing.T) {
	ctx := context.Background()
	pool, f, s := setup(t, ret("111", "REQUESTED"), ret("222", "REQUESTED"))
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if _, d := f.counts(); d != 2 {
		t.Fatalf("sinkron pertama: %d detail, mau 2", d)
	}
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if l, d := f.counts(); l != 2 || d != 2 {
		t.Fatalf("sinkron kedua tanpa perubahan: %d daftar, %d detail; mau 2 daftar, 2 detail", l, d)
	}

	// hanya satu retur yang berubah (update_time naik): hanya detailnya yang diambil
	f.all[1].UpdateTime++
	f.all[1].RefundAmount = 100000
	f.evidence = map[string][]returns.EvidenceFile{"222": {{Name: "baru.svg", Type: "image"}}}
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if f.details["111"] != 1 || f.details["222"] != 2 {
		t.Fatalf("detail per retur: %v", f.details)
	}
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT evidence FROM cases WHERE id = 'R-02'`).Scan(&raw); err != nil || !bytes.Contains(raw, []byte("baru.svg")) {
		t.Fatalf("bukti retur yang berubah harus terbarui: %s %v", raw, err)
	}

	// status berubah dalam detik yang sama (update_time sama) tetap terdeteksi
	f.all[0].Status = "ACCEPTED"
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if f.details["111"] != 2 || rows(t, pool)["R-01"].Status != "done" {
		t.Fatalf("perubahan status harus tersinkron: detail=%v status=%s", f.details, rows(t, pool)["R-01"].Status)
	}
}

func TestSyncIfStaleLimitsFrequencyAndCoalescesConcurrentCalls(t *testing.T) {
	ctx := context.Background()
	_, f, s := setup(t, ret("111", "REQUESTED"))
	now := t0
	s.Now = func() time.Time { return now }
	f.listDelay = 50 * time.Millisecond

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.SyncIfStale(ctx, "s1", 30*time.Second); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if l, _ := f.counts(); l != 1 {
		t.Fatalf("10 panggilan serentak = %d sinkron, mau 1", l)
	}
	now = t0.Add(29 * time.Second)
	_ = s.SyncIfStale(ctx, "s1", 30*time.Second)
	if l, _ := f.counts(); l != 1 {
		t.Fatalf("29 dtk kemudian: %d sinkron, mau 1", l)
	}
	now = t0.Add(30 * time.Second)
	_ = s.SyncIfStale(ctx, "s1", 30*time.Second)
	if l, _ := f.counts(); l != 2 {
		t.Fatalf("30 dtk kemudian: %d sinkron, mau 2", l)
	}
	// Sync langsung (penjadwal) selalu jalan dan menyegarkan batas antrean
	now = t0.Add(40 * time.Second)
	if err := s.Sync(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	_ = s.SyncIfStale(ctx, "s1", 30*time.Second)
	if l, _ := f.counts(); l != 3 {
		t.Fatalf("setelah Sync langsung: %d sinkron, mau 3", l)
	}
}

func TestSyncIfStaleDoesNotHammerFailingMarketplace(t *testing.T) {
	ctx := context.Background()
	_, f, s := setup(t, ret("111", "REQUESTED"))
	now := t0
	s.Now = func() time.Time { return now }
	f.err = fmt.Errorf("marketplace mati")
	for i := 0; i < 5; i++ {
		if err := s.SyncIfStale(ctx, "s1", 30*time.Second); err == nil {
			t.Fatal("galat marketplace harus dilaporkan")
		}
	}
	if l, _ := f.counts(); l != 1 {
		t.Fatalf("5 panggilan saat marketplace mati = %d percobaan, mau 1", l)
	}
	f.err = nil
	if err := s.SyncIfStale(ctx, "s1", 30*time.Second); err == nil {
		t.Fatal("dalam masa tunggu, galat sebelumnya tetap dikembalikan")
	}
	now = t0.Add(6 * time.Second)
	if err := s.SyncIfStale(ctx, "s1", 30*time.Second); err != nil {
		t.Fatalf("setelah masa tunggu harus mencoba lagi: %v", err)
	}
}

func TestSyncReturnFetchesOneDetailAndNoList(t *testing.T) {
	ctx := context.Background()
	pool, f, s := setup(t, ret("111", "REQUESTED"), ret("222", "REQUESTED"))
	if err := s.SyncReturn(ctx, "s1", "222"); err != nil {
		t.Fatal(err)
	}
	if l, d := f.counts(); l != 0 || d != 1 {
		t.Fatalf("SyncReturn: %d daftar, %d detail; mau 0 daftar, 1 detail", l, d)
	}
	got := rows(t, pool)
	if len(got) != 1 || got["R-01"].ReturnSn != "222" {
		t.Fatalf("hanya retur itu yang masuk: %v", got)
	}
	// retur yang sama disinkron ulang walau update_time sama, dan tidak menggandakan kasus
	f.all[1].Status = "ACCEPTED"
	if err := s.SyncReturn(ctx, "s1", "222"); err != nil {
		t.Fatal(err)
	}
	got = rows(t, pool)
	if len(got) != 1 || got["R-01"].Status != "done" {
		t.Fatalf("status harus diperbarui: %v", got)
	}
}

func TestActiveShopsExpireAfterWindow(t *testing.T) {
	_, _, s := setup(t)
	now := t0
	s.Now = func() time.Time { return now }
	s.Touch("a")
	now = t0.Add(20 * time.Minute)
	s.Touch("b")
	now = t0.Add(35 * time.Minute)
	got := s.ActiveShops(30 * time.Minute)
	if len(got) != 1 || got[0] != "b" {
		t.Fatalf("toko aktif = %v, mau [b]", got)
	}
}
