// Extra queries untuk tabel audit_entries (tidak digenerate sqlc).
package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// InsertAuditEntryParams adalah parameter untuk mencatat satu entri audit.
type InsertAuditEntryParams struct {
	ID          string
	ShopID      string
	At          time.Time
	CaseID      string
	Item        string
	Action      string
	Endpoints   []string
	Amount      pgtype.Int8
	ApprovedBy  string
	Result      string // 'sent', 'failed', 'expired', 'cancelled'
	PayloadHash string
	ApprovalID  pgtype.Text
}

// InsertAuditEntry menyimpan satu entri audit ke database.
func (q *Queries) InsertAuditEntry(ctx context.Context, arg InsertAuditEntryParams) error {
	const sql = `INSERT INTO audit_entries
		(id, shop_id, at, case_id, item, action, endpoints, amount, approved_by, result, payload_hash, approval_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`
	_, err := q.db.Exec(ctx, sql,
		arg.ID, arg.ShopID, arg.At, arg.CaseID, arg.Item, arg.Action, arg.Endpoints,
		arg.Amount, arg.ApprovedBy, arg.Result, arg.PayloadHash, arg.ApprovalID,
	)
	return err
}

// ListAuditEntries mengembalikan semua entri audit toko, terbaru duluan.
func (q *Queries) ListAuditEntries(ctx context.Context, shopID string) ([]AuditEntry, error) {
	return q.ListAuditEntriesSince(ctx, shopID, time.Time{})
}

// ListAuditEntriesSince menerapkan masa simpan riwayat paket tanpa menghapus audit dari database.
func (q *Queries) ListAuditEntriesSince(ctx context.Context, shopID string, since time.Time) ([]AuditEntry, error) {
	const sql = `SELECT id, shop_id, at, case_id, item, action, endpoints, amount, approved_by, result, payload_hash, approval_id
		FROM audit_entries WHERE shop_id = $1 AND ($2::timestamptz = '0001-01-01'::timestamptz OR at >= $2)
		ORDER BY at DESC`
	rows, err := q.db.Query(ctx, sql, shopID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.ShopID, &e.At, &e.CaseID, &e.Item, &e.Action, &e.Endpoints,
			&e.Amount, &e.ApprovedBy, &e.Result, &e.PayloadHash, &e.ApprovalID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
