// Package casesync menyalin retur dari marketplace ke tabel cases (polling; webhook menyusul).
package casesync

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"clockwork/internal/app/returns"
	"clockwork/internal/app/store"
)

const (
	pageSize = 50
	maxPages = 20 // shortcut: paling banyak 1000 retur per sinkron; naikkan atau pakai webhook bila toko lebih besar
)

// Syncer menyinkronkan satu toko per panggilan. Tiap toko punya akun marketplace sendiri (marketplace_shop_id),
// jadi klien dibuat per toko lewat ReturnsFor, bukan satu klien untuk semua.
type Syncer struct {
	Pool       *pgxpool.Pool
	ReturnsFor func(marketplaceShopID string) returns.Client
	Now        func() time.Time // default time.Now
}

// Kode alasan dari marketplace tiruan (tebakan, lihat docs/MOCK_API.md) ke label antarmuka.
var reasonLabels = map[string]string{
	"NONRECEIPT":      "Barang tidak diterima",
	"ITEM_DAMAGED":    "Barang rusak",
	"MISSING_ITEM":    "Barang tidak lengkap",
	"DIFFERENT_COLOR": "Warna tidak sesuai",
	"WRONG_SIZE":      "Salah ukuran",
}

// Sync mengambil semua retur dan menyimpannya. Retur baru mendapat nomor tampilan R-01, R-02, ... per toko
// menurut urutan kedatangan; yang sudah ada diperbarui tanpa menimpa hasil pemeriksaan aplikasi.
func (s *Syncer) Sync(ctx context.Context, shopID string) error {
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

	// Detail diambil sebelum transaksi: kunci toko dan koneksi DB tidak ditahan selama menunggu marketplace.
	details := make([]returns.ReturnDetail, len(all))
	for i, r := range all {
		if details[i], err = client.GetReturnDetail(ctx, r.ReturnSN); err != nil {
			return fmt.Errorf("ambil detail retur %s: %w", r.ReturnSN, err)
		}
	}

	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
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
		if err := q.InsertCase(ctx, store.InsertCaseParams{
			ShopID: shopID, ID: fmt.Sprintf("R-%02d", seq), Seq: seq, ReturnSn: r.ReturnSN, OrderSn: r.OrderSN, Title: m.title,
			Reason: m.reason, ReasonCode: r.Reason, ItemName: m.itemName, ItemPrice: m.itemPrice, ThumbUrl: m.thumb,
			Status: m.status, MarketplaceStatus: r.Status, DeadlineAt: m.deadline, Outcome: m.outcome, BuyerMasked: m.buyer,
			History: m.history, Evidence: evidence, CreatedAt: m.created, SyncedAt: now,
		}); err != nil {
			return err
		}
		if err := appendDisputeHistory(ctx, q, shopID, r, m.disputeResult); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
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
