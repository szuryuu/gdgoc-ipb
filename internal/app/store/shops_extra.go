// Extra queries untuk koneksi toko tiruan (tidak digenerate sqlc).
package store

import "context"

// ConnectShop menandai toko terhubung. Toko yang belum punya ID marketplace (toko Google)
// memakai ID tokonya sendiri supaya marketplace tiruan menyimpan state per toko.
func (q *Queries) ConnectShop(ctx context.Context, shopID string) error {
	_, err := q.db.Exec(ctx, `
		UPDATE shops
		SET connected = true, marketplace_shop_id = COALESCE(marketplace_shop_id, $1)
		WHERE id = $1
	`, shopID)
	return err
}

// DisconnectShop menandai toko tidak terhubung.
func (q *Queries) DisconnectShop(ctx context.Context, shopID string) error {
	_, err := q.db.Exec(ctx, `UPDATE shops SET connected = false WHERE id = $1`, shopID)
	return err
}
