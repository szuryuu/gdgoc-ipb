// Package casesync menyalin retur dari marketplace ke tabel cases (polling; webhook menyusul).
package casesync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/store"
)

const (
	pageSize = 50
	maxPages = 20 // shortcut: paling banyak 1000 retur per sinkron; naikkan atau pakai webhook bila toko lebih besar
)

// Syncer menyinkronkan satu toko per panggilan. Tiap toko punya akun marketplace sendiri (marketplace_shop_id),
// jadi klien dibuat per toko lewat ReturnsFor, bukan satu klien untuk semua.
//
// Per toko hanya satu sinkron berjalan pada satu waktu, dan waktu sinkron berhasil terakhir diingat di memori
// (shortcut: hilang saat restart, sinkron pertama setelahnya jalan sekali; pindahkan ke DB bila ada beberapa instance).
// Nilai nol Syncer siap dipakai.
type Syncer struct {
	Pool         *pgxpool.Pool
	ReturnsFor   func(marketplaceShopID string) returns.Client
	Now          func() time.Time // default time.Now
	OnNewReturns func()           // called after a transaction added Telegram notifications

	mu     sync.Mutex
	shops  map[string]*shopSync
	active map[string]time.Time // toko -> permintaan terakhir dari penjual yang sedang masuk
}

// failureCooldown mencegah sinkron yang gagal diulang tiap permintaan saat marketplace sedang mati.
const failureCooldown = 5 * time.Second

type shopSync struct {
	gate    chan struct{} // kapasitas 1: kunci per toko yang bisa dibatalkan lewat ctx
	lastOK  time.Time
	lastTry time.Time
	lastErr error
}

func (s *Syncer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Syncer) shop(shopID string) *shopSync {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shops == nil {
		s.shops = map[string]*shopSync{}
	}
	st := s.shops[shopID]
	if st == nil {
		st = &shopSync{gate: make(chan struct{}, 1)}
		s.shops[shopID] = st
	}
	return st
}

func (st *shopSync) lock(ctx context.Context) error {
	select {
	case st.gate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (st *shopSync) unlock() { <-st.gate }

// Touch mencatat bahwa penjual toko ini sedang memakai aplikasi (dipanggil tiap permintaan terautentikasi).
func (s *Syncer) Touch(shopID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == nil {
		s.active = map[string]time.Time{}
	}
	s.active[shopID] = s.now()
}

// TelegramShops returns shops with a live Telegram connection, regardless of recent browser activity.
func (s *Syncer) TelegramShops(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT t.shop_id FROM telegram_links t
		JOIN shops s ON s.id=t.shop_id AND s.connected WHERE t.connected_at IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ActiveShops mengembalikan toko yang punya permintaan dari penjual dalam window terakhir.
func (s *Syncer) ActiveShops(window time.Duration) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := s.now().Add(-window)
	var ids []string
	for id, at := range s.active {
		if at.After(cutoff) {
			ids = append(ids, id)
		} else {
			delete(s.active, id)
		}
	}
	return ids
}

// Kode alasan dari marketplace tiruan (tebakan, lihat docs/MOCK_API.md) ke label antarmuka.
var reasonLabels = map[string]string{
	"NONRECEIPT":      "Barang tidak diterima",
	"ITEM_DAMAGED":    "Barang rusak",
	"MISSING_ITEM":    "Barang tidak lengkap",
	"DIFFERENT_COLOR": "Warna tidak sesuai",
	"WRONG_SIZE":      "Salah ukuran",
	"WRONG_ITEM":      "Barang beda dari pesanan",
}

// Sync mengambil semua retur dan menyimpannya (selalu, tanpa batas frekuensi). Retur baru mendapat nomor
// tampilan R-01, R-02, ... per toko menurut urutan kedatangan; yang sudah ada diperbarui tanpa menimpa hasil
// pemeriksaan aplikasi. Retur yang update_time dan statusnya sama dengan sinkron terakhir dilewati, termasuk
// panggilan get_return_detail-nya.
func (s *Syncer) Sync(ctx context.Context, shopID string) error {
	st := s.shop(shopID)
	if err := st.lock(ctx); err != nil {
		return err
	}
	defer st.unlock()
	return s.runLocked(ctx, st, shopID)
}

// SyncIfStale menyinkronkan toko hanya bila sinkron berhasil terakhir lebih tua dari maxAge. Panggilan serentak
// untuk toko yang sama menunggu sinkron yang sedang berjalan lalu memakai hasilnya, jadi tidak ada sinkron ganda.
func (s *Syncer) SyncIfStale(ctx context.Context, shopID string, maxAge time.Duration) error {
	st := s.shop(shopID)
	if err := st.lock(ctx); err != nil {
		return err
	}
	defer st.unlock()
	now := s.now()
	if !st.lastOK.IsZero() && now.Sub(st.lastOK) < maxAge {
		return nil
	}
	if st.lastErr != nil && now.Sub(st.lastTry) < failureCooldown {
		return st.lastErr
	}
	return s.runLocked(ctx, st, shopID)
}

func (s *Syncer) runLocked(ctx context.Context, st *shopSync, shopID string) error {
	err := s.syncShop(ctx, shopID)
	if errors.Is(err, context.Canceled) {
		return err // dibatalkan klien: bukan hasil marketplace, jangan memengaruhi sinkron berikutnya
	}
	st.lastTry, st.lastErr = s.now(), err
	if err == nil {
		st.lastOK = st.lastTry
	}
	return err
}

// SyncReturn menyinkronkan satu retur saja (satu get_return_detail), tanpa memeriksa update_time.
// Dipakai segera setelah aksi penjual terkirim atau kasus uji dibuat.
func (s *Syncer) SyncReturn(ctx context.Context, shopID, returnSN string) error {
	st := s.shop(shopID)
	if err := st.lock(ctx); err != nil { // urut setelah sinkron penuh yang sedang jalan, supaya data lama tidak menimpa
		return err
	}
	defer st.unlock()
	shop, err := store.New(s.Pool).GetShop(ctx, shopID)
	if err != nil {
		return fmt.Errorf("cari toko %s: %w", shopID, err)
	}
	d, err := s.ReturnsFor(shop.MarketplaceShopID.String).GetReturnDetail(ctx, returnSN)
	if err != nil {
		return fmt.Errorf("ambil detail retur %s: %w", returnSN, err)
	}
	return s.apply(ctx, shopID, []returns.Return{d.Return}, []returns.ReturnDetail{d})
}

func (s *Syncer) syncShop(ctx context.Context, shopID string) error {
	shop, err := store.New(s.Pool).GetShop(ctx, shopID)
	if err != nil {
		return fmt.Errorf("cari toko %s: %w", shopID, err)
	}
	client := s.ReturnsFor(shop.MarketplaceShopID.String)

	var all []returns.Return
	for page := 0; page < maxPages; page++ {
		rs, err := client.GetReturnList(ctx, returns.ListParams{PageNo: page, PageSize: pageSize})
		if err != nil {
			return fmt.Errorf("ambil daftar retur: %w", err)
		}
		all = append(all, rs...)
		if len(rs) < pageSize {
			break
		}
	}

	known, err := store.New(s.Pool).ListCaseSyncState(ctx, shopID)
	if err != nil {
		return fmt.Errorf("baca status sinkron: %w", err)
	}
	last := make(map[string]store.ListCaseSyncStateRow, len(known))
	for _, k := range known {
		last[k.ReturnSn] = k
	}

	// Detail diambil sebelum transaksi: kunci toko dan koneksi DB tidak ditahan selama menunggu marketplace.
	// Retur yang tidak berubah sejak sinkron terakhir (update_time dan status sama) dilewati sepenuhnya.
	changed := make([]returns.Return, 0, len(all))
	details := make([]returns.ReturnDetail, 0, len(all))
	for _, r := range all {
		if k, ok := last[r.ReturnSN]; ok && r.UpdateTime != 0 && k.MarketplaceUpdateTime == r.UpdateTime && k.MarketplaceStatus == r.Status {
			continue
		}
		d, err := client.GetReturnDetail(ctx, r.ReturnSN)
		if err != nil {
			return fmt.Errorf("ambil detail retur %s: %w", r.ReturnSN, err)
		}
		changed = append(changed, r)
		details = append(details, d)
	}
	return s.apply(ctx, shopID, changed, details)
}

// apply menulis retur beserta detailnya dalam satu transaksi. Daftar dan detail sejajar per indeks.
func (s *Syncer) apply(ctx context.Context, shopID string, all []returns.Return, details []returns.ReturnDetail) error {
	if len(all) == 0 {
		return nil
	}
	now := s.now()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := store.New(tx)

	// Kunci baris toko: dua sinkron serentak tidak boleh membagikan nomor tampilan yang sama.
	if _, err := q.LockShopForSync(ctx, shopID); err != nil {
		return fmt.Errorf("kunci toko: %w", err)
	}
	newReturnNotifications := int64(0)
	for i, r := range all {
		evidence, err := json.Marshal(details[i].Evidence)
		if err != nil {
			return fmt.Errorf("susun daftar bukti %s: %w", r.ReturnSN, err)
		}
		m := mapReturn(r)
		n, err := q.UpdateCaseFromSync(ctx, store.UpdateCaseFromSyncParams{
			ShopID: shopID, ReturnSn: r.ReturnSN, OrderSn: r.OrderSN, Title: m.title, Reason: m.reason, ReasonCode: r.Reason,
			ItemName: m.itemName, ItemPrice: m.itemPrice, ThumbUrl: m.thumb, BuyerMasked: m.buyer, DeadlineAt: m.deadline,
			MarketplaceStatus: r.Status, Status: m.status, Outcome: m.outcome, Evidence: evidence, SyncedAt: now,
			MarketplaceUpdateTime: r.UpdateTime,
		})
		if err != nil {
			return err
		}
		if n > 0 {
			if err := appendDisputeHistory(ctx, q, shopID, r, m.disputeResult); err != nil {
				return err
			}
			continue
		}
		seq, err := q.NextCaseSeq(ctx, shopID)
		if err != nil {
			return err
		}
		caseID := fmt.Sprintf("R-%02d", seq)
		if err := q.InsertCase(ctx, store.InsertCaseParams{
			ShopID: shopID, ID: caseID, Seq: seq, ReturnSn: r.ReturnSN, OrderSn: r.OrderSN, Title: m.title,
			Reason: m.reason, ReasonCode: r.Reason, ItemName: m.itemName, ItemPrice: m.itemPrice, ThumbUrl: m.thumb,
			Status: m.status, MarketplaceStatus: r.Status, DeadlineAt: m.deadline, Outcome: m.outcome, BuyerMasked: m.buyer,
			History: m.history, Evidence: evidence, CreatedAt: m.created, SyncedAt: now, MarketplaceUpdateTime: r.UpdateTime,
		}); err != nil {
			return err
		}
		if m.status != "done" {
			tag, err := tx.Exec(ctx, `INSERT INTO telegram_outbox (shop_id, case_id, kind, created_at, next_at)
				SELECT $1, $2, 'new_return', $3, $3 WHERE EXISTS (
					SELECT 1 FROM telegram_links WHERE shop_id=$1 AND connected_at IS NOT NULL
				) ON CONFLICT (shop_id, case_id, kind) DO NOTHING`, shopID, caseID, now)
			if err != nil {
				return err
			}
			newReturnNotifications += tag.RowsAffected()
		}
		if err := appendDisputeHistory(ctx, q, shopID, r, m.disputeResult); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if newReturnNotifications > 0 && s.OnNewReturns != nil {
		s.OnNewReturns()
	}
	return nil
}

// appendDisputeHistory menambah satu entri riwayat kasus saat hasil banding muncul (hanya sekali).
func appendDisputeHistory(ctx context.Context, q *store.Queries, shopID string, r returns.Return, result string) error {
	if result == "" {
		return nil
	}
	text := "Marketplace mengabulkan banding kamu."
	if result == "lost" {
		text = "Marketplace menolak banding kamu."
	}
	entry, _ := json.Marshal(map[string]any{
		"at": time.Unix(r.UpdateTime, 0).UTC().Format(time.RFC3339), "text": text, "tool": nil,
	})
	return q.AppendCaseHistoryOnce(ctx, shopID, r.ReturnSN, entry)
}

type mapped struct {
	title, reason, itemName, buyer, status string
	itemPrice                              int64
	thumb                                  pgtype.Text
	deadline                               *time.Time
	outcome, history                       json.RawMessage
	disputeResult                          string
	created                                time.Time
}

func mapReturn(r returns.Return) mapped {
	m := mapped{
		title:   "Pembeli mengajukan retur",
		reason:  "Alasan lain",
		buyer:   mask(r.User.Username),
		status:  appStatus(r.Status),
		created: time.Unix(r.CreateTime, 0).UTC(),
	}
	if r.TextReason != "" {
		m.title = "Pembeli bilang " + lowerFirst(r.TextReason)
	}
	if l, ok := reasonLabels[r.Reason]; ok {
		m.reason = l
	} else if label, rest, ok := strings.Cut(r.TextReason, "\n"); ok && r.Reason == "OTHER" && label != "" && rest != "" {
		// The test-case form sends a typed reason as the first line, followed by the complaint.
		m.reason, m.title = label, "Pembeli bilang "+lowerFirst(rest)
	}
	if len(r.Item) > 0 {
		m.itemName, m.itemPrice = r.Item[0].Name, r.Item[0].ItemPrice
	} else {
		m.itemName, m.itemPrice = "(barang tidak diketahui)", r.RefundAmount
	}
	if len(r.Image) > 0 && r.Image[0] != "" {
		m.thumb = pgtype.Text{String: r.Image[0], Valid: true}
	}
	if r.DueDate > 0 {
		d := time.Unix(r.DueDate, 0).UTC()
		m.deadline = &d
	}
	if r.Status == "ACCEPTED" || r.Status == "AUTO_ACCEPTED" {
		typ := "accepted"
		if r.Status == "AUTO_ACCEPTED" {
			typ = "auto_accepted"
		}
		m.outcome, _ = json.Marshal(map[string]any{
			"type": typ, "amount": r.RefundAmount, "at": time.Unix(r.UpdateTime, 0).UTC().Format(time.RFC3339),
		})
	}
	// Hasil banding dari marketplace tiruan (hanya demo): menang atau kalah menutup kasus.
	if r.DisputeResult == "won" || r.DisputeResult == "lost" {
		typ, amt := "appeal_won", int64(0)
		if r.DisputeResult == "lost" {
			typ, amt = "appeal_lost", r.RefundAmount
		}
		m.outcome, _ = json.Marshal(map[string]any{
			"type": typ, "amount": amt, "at": time.Unix(r.UpdateTime, 0).UTC().Format(time.RFC3339),
		})
		m.disputeResult = r.DisputeResult
	}
	m.history, _ = json.Marshal([]map[string]any{{
		"at": m.created.Format(time.RFC3339), "text": "Pembeli mengajukan retur.", "tool": nil,
	}})
	return m
}

// appStatus memetakan status marketplace ke status antarmuka. Retur baru menunggu
// persetujuan seller untuk mulai diperiksa; jalur Uji Kasus mengubahnya ke checking secara eksplisit.
func appStatus(mp string) string {
	switch mp {
	case "SELLER_DISPUTE", "JUDGING", "PROCESSING":
		return "appeal_in_progress"
	case "ACCEPTED", "AUTO_ACCEPTED", "CLOSED", "CANCELLED":
		return "done"
	default:
		return "not_checked"
	}
}

// mask menyamarkan nama pembeli: huruf pertama dan terakhir, mis. "nadia" menjadi "n***a".
func mask(name string) string {
	r := []rune(name)
	switch len(r) {
	case 0:
		return ""
	case 1, 2:
		return string(r[:1]) + "***"
	}
	return string(r[0]) + "***" + string(r[len(r)-1])
}

// lowerFirst: "Tutup botol" menjadi "tutup botol"; singkatan seperti "LED rusak" dibiarkan.
func lowerFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 || (len(r) > 1 && unicode.IsUpper(r[1])) {
		return s
	}
	r[0] = unicode.ToLower(r[0])
	return string(r)
}
