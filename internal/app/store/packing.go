package store

import (
	"context"
	"time"
)

// PackingVideo adalah metadata video packing milik satu toko dan satu pesanan.
// Filename sengaja netral; storage path tetap disimpan agar ekstensi media asli tidak hilang.
type PackingVideo struct {
	ShopID      string
	OrderSn     string
	Filename    string
	SizeBytes   int64
	DurationS   int32
	StoragePath string
	CreatedAt   time.Time
}

func (q *Queries) GetPackingVideo(ctx context.Context, shopID, orderSN string) (PackingVideo, error) {
	var v PackingVideo
	err := q.db.QueryRow(ctx, `
		SELECT shop_id, order_sn, filename, size_bytes, duration_s, storage_path, created_at
		FROM packing_videos
		WHERE shop_id = $1 AND order_sn = $2`, shopID, orderSN).Scan(
		&v.ShopID, &v.OrderSn, &v.Filename, &v.SizeBytes, &v.DurationS, &v.StoragePath, &v.CreatedAt)
	return v, err
}

func (q *Queries) UpsertPackingVideo(ctx context.Context, v PackingVideo) error {
	_, err := q.db.Exec(ctx, `
		INSERT INTO packing_videos (shop_id, order_sn, filename, size_bytes, duration_s, storage_path, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (shop_id, order_sn) DO UPDATE SET
			filename = EXCLUDED.filename,
			size_bytes = EXCLUDED.size_bytes,
			duration_s = EXCLUDED.duration_s,
			storage_path = EXCLUDED.storage_path,
			created_at = EXCLUDED.created_at`,
		v.ShopID, v.OrderSn, v.Filename, v.SizeBytes, v.DurationS, v.StoragePath, v.CreatedAt)
	return err
}

func (q *Queries) FindCaseByOrderSN(ctx context.Context, shopID, orderSN string) (string, error) {
	var id string
	err := q.db.QueryRow(ctx, `SELECT id FROM cases WHERE shop_id = $1 AND order_sn = $2`, shopID, orderSN).Scan(&id)
	return id, err
}

func (q *Queries) HasSentDecisionForOrder(ctx context.Context, shopID, orderSN string) (bool, error) {
	var sent bool
	err := q.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM audit_entries a
			JOIN cases c ON c.shop_id = a.shop_id AND c.id = a.case_id
			WHERE a.shop_id = $1 AND c.order_sn = $2 AND a.result = 'sent'
		)`, shopID, orderSN).Scan(&sent)
	return sent, err
}

func lockPackingVideo(ctx context.Context, q *Queries, shopID, orderSN string) error {
	_, err := q.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || ':' || $2, 0))`, shopID, orderSN)
	return err
}

func (q *Queries) LockPackingVideo(ctx context.Context, shopID, orderSN string) error {
	return lockPackingVideo(ctx, q, shopID, orderSN)
}
