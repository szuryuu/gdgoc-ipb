// Extra queries untuk tabel cases (tidak digenerate sqlc).
package store

import (
	"context"
	"encoding/json"
)

// UpdateCaseStatusParams adalah parameter untuk mengubah status kasus setelah G1/G2.
type UpdateCaseStatusParams struct {
	ShopID  string
	ID      string
	Status  string
	Outcome json.RawMessage // null atau {"type":"...", "amount":..., "at":"..."}
	Offer   json.RawMessage // null atau {"amount":..., "sent_at":"...", "counter":null}
	Appeal  json.RawMessage // null atau {"submitted_at":..., "files":..., "expected_at":...} (G2)
	History json.RawMessage // array riwayat yang diperbarui
}

// UpdateCaseStatus memperbarui status, outcome, offer, appeal, dan history kasus setelah G1/G2.
func (q *Queries) UpdateCaseStatus(ctx context.Context, arg UpdateCaseStatusParams) error {
	const sql = `UPDATE cases SET status = $3, outcome = $4::jsonb, offer = $5::jsonb, appeal = $6::jsonb, history = $7, revision = revision + 1
		WHERE shop_id = $1 AND id = $2`
	_, err := q.db.Exec(ctx, sql, arg.ShopID, arg.ID, arg.Status,
		arg.Outcome, arg.Offer, arg.Appeal, arg.History)
	return err
}

// AppendCaseHistoryOnce menambah satu entri riwayat kasus (berdasarkan return_sn) tanpa menggandakan
// entri yang sama. Dipakai casesync saat hasil banding muncul di marketplace.
func (q *Queries) AppendCaseHistoryOnce(ctx context.Context, shopID, returnSN string, entry json.RawMessage) error {
	const sql = `UPDATE cases SET history = history || jsonb_build_array($3::jsonb)
		WHERE shop_id = $1 AND return_sn = $2 AND NOT history @> jsonb_build_array($3::jsonb)`
	_, err := q.db.Exec(ctx, sql, shopID, returnSN, entry)
	return err
}
