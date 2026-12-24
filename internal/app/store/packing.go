package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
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

// OrderPickerMetadata menyatukan status pesanan yang hanya diketahui aplikasi.
type OrderPickerMetadata struct {
	OrderSN      string
	HasPacking   bool
	CaseID       pgtype.Text
	DecisionSent bool
}

// ListOrderPickerMetadata mengembalikan metadata hanya untuk pesanan milik toko.
func (q *Queries) ListOrderPickerMetadata(ctx context.Context, shopID string, orderSNs []string) (map[string]OrderPickerMetadata, error) {
	out := make(map[string]OrderPickerMetadata, len(orderSNs))
	if len(orderSNs) == 0 {
		return out, nil
	}
	rows, err := q.db.Query(ctx, `
		SELECT o.order_sn,
		       p.order_sn IS NOT NULL,
		       c.id,
		       EXISTS (
			       SELECT 1
			       FROM audit_entries a
			       JOIN cases sent_case ON sent_case.shop_id = a.shop_id AND sent_case.id = a.case_id
			       WHERE a.shop_id = $1 AND sent_case.order_sn = o.order_sn AND a.result = 'sent'
		       )
		FROM unnest($2::text[]) AS o(order_sn)
		LEFT JOIN packing_videos p ON p.shop_id = $1 AND p.order_sn = o.order_sn
		LEFT JOIN LATERAL (
			SELECT id
			FROM cases
			WHERE shop_id = $1 AND order_sn = o.order_sn AND status <> 'done'
			ORDER BY created_at DESC, id DESC
			LIMIT 1
		) c ON true`, shopID, orderSNs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item OrderPickerMetadata
		if err := rows.Scan(&item.OrderSN, &item.HasPacking, &item.CaseID, &item.DecisionSent); err != nil {
			return nil, err
		}
		out[item.OrderSN] = item
	}
	return out, rows.Err()
}

func lockPackingVideo(ctx context.Context, q *Queries, shopID, orderSN string) error {
	_, err := q.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || ':' || $2, 0))`, shopID, orderSN)
	return err
}

func (q *Queries) LockPackingVideo(ctx context.Context, shopID, orderSN string) error {
	return lockPackingVideo(ctx, q, shopID, orderSN)
}
