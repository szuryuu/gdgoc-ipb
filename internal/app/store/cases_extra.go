// Extra queries untuk tabel cases (tidak digenerate sqlc).
package store

import (
	"context"
	"encoding/json"
)

// UpdateCaseStatusParams adalah parameter untuk mengubah status kasus setelah G1.
type UpdateCaseStatusParams struct {
	ShopID  string
	ID      string
	Status  string
	Outcome json.RawMessage // null atau {"type":"...", "amount":..., "at":"..."}
	Offer   json.RawMessage // null atau {"amount":..., "sent_at":"...", "counter":null}
	History json.RawMessage // array riwayat yang diperbarui
}

// UpdateCaseStatus memperbarui status, outcome, offer, dan history kasus setelah G1.
func (q *Queries) UpdateCaseStatus(ctx context.Context, arg UpdateCaseStatusParams) error {
	const sql = `UPDATE cases SET status = $3, outcome = $4::jsonb, offer = $5::jsonb, history = $6, revision = revision + 1
		WHERE shop_id = $1 AND id = $2`
	_, err := q.db.Exec(ctx, sql, arg.ShopID, arg.ID, arg.Status,
		arg.Outcome, arg.Offer, arg.History)
	return err
}
