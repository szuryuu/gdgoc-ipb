// Extra queries untuk tabel cases (tidak digenerate sqlc).
package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

// MarkBuyerQuestionSent atomically consumes the one G4 round and records the outgoing message.
func (q *Queries) MarkBuyerQuestionSent(ctx context.Context, shopID, caseID string, entry json.RawMessage, question string, at time.Time) (bool, error) {
	const sql = `UPDATE cases SET status = 'awaiting_buyer', buyer_reply_status = 'waiting',
		buyer_thread = jsonb_build_array($3::jsonb), pending_question = $4, buyer_question_sent_at = $5,
		revision = revision + 1
		WHERE shop_id = $1 AND id = $2 AND status = 'needs_decision'
		  AND buyer_reply_status = 'none' AND COALESCE(jsonb_array_length(buyer_thread), 0) = 0
		  AND jsonb_typeof(analysis) = 'object' AND jsonb_typeof(analysis->'ask') = 'object'`
	result, err := q.db.Exec(ctx, sql, shopID, caseID, entry, question, at)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 1, nil
}

// CancelBuyerQuestion releases a waiting case to the seller and consumes the G4 round.
func (q *Queries) CancelBuyerQuestion(ctx context.Context, shopID, caseID string) (bool, error) {
	result, err := q.db.Exec(ctx, `UPDATE cases SET status = 'needs_decision', buyer_reply_status = 'cancelled',
		pending_question = NULL, buyer_question_sent_at = NULL, revision = revision + 1
		WHERE shop_id = $1 AND id = $2 AND status = 'awaiting_buyer'`, shopID, caseID)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 1, nil
}

var ErrBuyerReplyUnavailable = errors.New("case is not awaiting a buyer reply")

// IngestBuyerReply deduplicates, stores the untrusted reply, and queues its text-only reevaluation atomically.
func IngestBuyerReply(ctx context.Context, pool *pgxpool.Pool, shopID, returnSN, dedupeKey, source string, entry json.RawMessage) (found, duplicate, updated bool, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, false, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var caseID, status, replyStatus string
	err = tx.QueryRow(ctx, `SELECT id, status, buyer_reply_status FROM cases WHERE shop_id = $1 AND return_sn = $2 FOR UPDATE`, shopID, returnSN).
		Scan(&caseID, &status, &replyStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, false, nil
	}
	if err != nil {
		return false, false, false, err
	}
	found = true
	result, err := tx.Exec(ctx, `INSERT INTO buyer_reply_receipts (shop_id, return_sn, dedupe_key, source)
		VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, shopID, returnSN, dedupeKey, source)
	if err != nil {
		return found, false, false, err
	}
	if result.RowsAffected() == 0 {
		if err := tx.Commit(ctx); err != nil {
			return found, false, false, err
		}
		return found, true, false, nil
	}
	if status != "awaiting_buyer" || replyStatus != "waiting" {
		return found, false, false, ErrBuyerReplyUnavailable
	}
	if _, err := tx.Exec(ctx, `UPDATE cases SET status = 'needs_decision', buyer_reply_status = 'answered', suggestion = NULL,
		buyer_thread = buyer_thread || jsonb_build_array($3::jsonb), pending_question = NULL,
		buyer_question_sent_at = NULL, revision = revision + 1
		WHERE shop_id = $1 AND id = $2`, shopID, caseID, entry); err != nil {
		return found, false, false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO agent_runs (shop_id, case_id, kind, status, check_state, check_step)
		VALUES ($1, $2, 'reeval_after_reply', 'queued', 'reevaluating', 'reply')
		ON CONFLICT (shop_id, case_id) DO UPDATE SET kind = 'reeval_after_reply', status = 'queued',
			attempt = 0, next_at = NULL, error = NULL, started_at = NULL, finished_at = NULL,
			check_state = 'reevaluating', check_step = 'reply', recovery_attempts = 0`, shopID, caseID); err != nil {
		return found, false, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return found, false, false, err
	}
	return found, false, true, nil
}

// TimeoutBuyerReplies returns overdue G4 cases to the seller without creating a new analysis run.
func TimeoutBuyerReplies(ctx context.Context, pool *pgxpool.Pool, now time.Time, maxWait, deadlineBuffer time.Duration) (int64, error) {
	result, err := pool.Exec(ctx, `UPDATE cases SET status = 'needs_decision', buyer_reply_status = 'timeout',
		pending_question = NULL, buyer_question_sent_at = NULL, revision = revision + 1
		WHERE status = 'awaiting_buyer' AND buyer_reply_status = 'waiting'
		  AND (buyer_question_sent_at <= $1 OR (deadline_at IS NOT NULL AND deadline_at <= $2))`,
		now.Add(-maxWait), now.Add(deadlineBuffer))
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}
