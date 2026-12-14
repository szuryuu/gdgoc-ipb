// Extra queries untuk tabel approvals (tidak digenerate sqlc karena sqlc tidak tersedia saat slice 4).
// Konvensi sama dengan file yang digenerate: Queries receiver, context sebagai argumen pertama.
package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// IssueApprovalTokenParams2 adalah parameter untuk Issue yang juga mengizinkan status 'failed'.
type IssueApprovalTokenRetryParams struct {
	TokenHash      pgtype.Text
	TokenExpiresAt *time.Time
	ID             string
	ShopID         string
	Now            time.Time
}

// IssueApprovalTokenForRetry menerbitkan token untuk approval 'pending' atau 'failed' (untuk retry setelah gagal kirim).
func (q *Queries) IssueApprovalTokenForRetry(ctx context.Context, arg IssueApprovalTokenRetryParams) (int64, error) {
	const sql = `UPDATE approvals
		SET token_hash = $1, token_expires_at = $2
		WHERE id = $3 AND shop_id = $4 AND status IN ('pending', 'failed') AND expires_at > $5`
	result, err := q.db.Exec(ctx, sql, arg.TokenHash, arg.TokenExpiresAt, arg.ID, arg.ShopID, arg.Now)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}

// GetApprovalParams adalah parameter GET approval berdasarkan ID dan toko.
type GetApprovalParams struct {
	ID     string
	ShopID string
}

// GetApproval mengambil satu approval milik toko; pgx.ErrNoRows kalau tidak ada.
func (q *Queries) GetApproval(ctx context.Context, arg GetApprovalParams) (Approval, error) {
	const sql = `SELECT id, shop_id, case_id, option, gate, title, effect, irreversible, amount, calls,
		case_revision, payload_hash, status, expires_at, created_at, decided_by, decided_at,
		token_hash, token_expires_at, consumed_endpoints
		FROM approvals WHERE id = $1 AND shop_id = $2`
	row := q.db.QueryRow(ctx, sql, arg.ID, arg.ShopID)
	var a Approval
	err := row.Scan(
		&a.ID, &a.ShopID, &a.CaseID, &a.Option, &a.Gate, &a.Title, &a.Effect, &a.Irreversible,
		&a.Amount, &a.Calls, &a.CaseRevision, &a.PayloadHash, &a.Status, &a.ExpiresAt, &a.CreatedAt,
		&a.DecidedBy, &a.DecidedAt, &a.TokenHash, &a.TokenExpiresAt, &a.ConsumedEndpoints,
	)
	return a, err
}

// StartSendingParams adalah parameter untuk transisi atomic pending/failed → sending.
type StartSendingParams struct {
	ID     string
	ShopID string
	Now    time.Time
}

// StartSendingRow adalah baris yang dikembalikan StartSending setelah berhasil mengklaim approval.
type StartSendingRow struct {
	CaseID      string
	Option      string
	Amount      pgtype.Int8
	Calls       json.RawMessage
	PayloadHash string
	Title       string
	DecidedBy   pgtype.Text
}

// StartSending atomically mengubah status 'pending' atau 'failed' menjadi 'sending'.
// Mengembalikan pgx.ErrNoRows kalau approval tidak ada, bukan milik toko, sudah dikirim/dibatalkan, atau kedaluwarsa.
// Dua panggilan bersamaan: hanya satu berhasil karena UPDATE PostgreSQL serial.
func (q *Queries) StartSending(ctx context.Context, arg StartSendingParams) (StartSendingRow, error) {
	const sql = `UPDATE approvals
		SET status = 'sending'
		WHERE id = $1 AND shop_id = $2 AND status IN ('pending', 'failed') AND expires_at > $3
		RETURNING case_id, option, amount, calls, payload_hash, title, decided_by`
	row := q.db.QueryRow(ctx, sql, arg.ID, arg.ShopID, arg.Now)
	var r StartSendingRow
	err := row.Scan(&r.CaseID, &r.Option, &r.Amount, &r.Calls, &r.PayloadHash, &r.Title, &r.DecidedBy)
	return r, err
}

// MarkApprovalSentParams adalah parameter untuk menandai approval berhasil dikirim.
type MarkApprovalSentParams struct {
	ID        string
	DecidedBy string
	DecidedAt time.Time
}

// MarkApprovalSent menandai approval berhasil dikirim ke marketplace.
func (q *Queries) MarkApprovalSent(ctx context.Context, arg MarkApprovalSentParams) error {
	const sql = `UPDATE approvals SET status = 'sent', decided_by = $2, decided_at = $3 WHERE id = $1`
	_, err := q.db.Exec(ctx, sql, arg.ID, arg.DecidedBy, arg.DecidedAt)
	return err
}

// MarkApprovalFailed menandai approval gagal dikirim ke marketplace; seller boleh mencoba lagi.
func (q *Queries) MarkApprovalFailed(ctx context.Context, id string) error {
	const sql = `UPDATE approvals SET status = 'failed' WHERE id = $1`
	_, err := q.db.Exec(ctx, sql, id)
	return err
}

// CancelPendingApprovalsForCase membatalkan semua approval 'pending' kasus ini kecuali yang dibuat sekarang.
// Dipanggil saat createApproval agar hanya ada satu approval aktif per kasus.
func (q *Queries) CancelPendingApprovalsForCase(ctx context.Context, shopID, caseID, exceptID string) error {
	const sql = `UPDATE approvals SET status = 'cancelled'
		WHERE shop_id = $1 AND case_id = $2 AND id != $3 AND status IN ('pending', 'failed')`
	_, err := q.db.Exec(ctx, sql, shopID, caseID, exceptID)
	return err
}

// GetApprovalForCancel mengambil approval untuk dibatalkan; harus pending/failed dan milik toko.
func (q *Queries) GetApprovalForCancel(ctx context.Context, arg GetApprovalParams) (Approval, error) {
	const sql = `SELECT id, shop_id, case_id, option, gate, title, effect, irreversible, amount, calls,
		case_revision, payload_hash, status, expires_at, created_at, decided_by, decided_at,
		token_hash, token_expires_at, consumed_endpoints
		FROM approvals WHERE id = $1 AND shop_id = $2 AND status NOT IN ('sent')`
	row := q.db.QueryRow(ctx, sql, arg.ID, arg.ShopID)
	var a Approval
	err := row.Scan(
		&a.ID, &a.ShopID, &a.CaseID, &a.Option, &a.Gate, &a.Title, &a.Effect, &a.Irreversible,
		&a.Amount, &a.Calls, &a.CaseRevision, &a.PayloadHash, &a.Status, &a.ExpiresAt, &a.CreatedAt,
		&a.DecidedBy, &a.DecidedAt, &a.TokenHash, &a.TokenExpiresAt, &a.ConsumedEndpoints,
	)
	if err == pgx.ErrNoRows {
		return Approval{}, pgx.ErrNoRows
	}
	return a, err
}

// CancelApproval membatalkan satu approval (pending/failed/sending → cancelled).
func (q *Queries) CancelApproval(ctx context.Context, id, shopID string) error {
	const sql = `UPDATE approvals SET status = 'cancelled', decided_at = now()
		WHERE id = $1 AND shop_id = $2 AND status NOT IN ('sent', 'cancelled')`
	_, err := q.db.Exec(ctx, sql, id, shopID)
	return err
}
