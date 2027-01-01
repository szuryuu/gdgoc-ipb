package notify

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type outboxJob struct {
	ID       int64
	ShopID   string
	CaseID   string
	Kind     string
	Attempts int
}

type messageCase struct {
	ID       string
	ItemName string
	Title    string
	Status   string
	Deadline *time.Time
}

func (s *Service) Wake() {
	ch := s.wakeChannel()
	select {
	case ch <- struct{}{}:
	default:
	}
}

// Keep the channel initialization local to the service so zero-value services remain usable.
func (s *Service) wakeChannel() chan struct{} {
	s.wakeMu.Lock()
	defer s.wakeMu.Unlock()
	if s.wake == nil {
		s.wake = make(chan struct{}, 1)
	}
	return s.wake
}

func (s *Service) RunSender(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.recoverSending(ctx)
		if s.ProcessOne(ctx) {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.wakeChannel():
		}
	}
}

func (s *Service) RunDeadlineScheduler(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	s.enqueueDeadlines(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.enqueueDeadlines(ctx)
		}
	}
}

func (s *Service) recoverSending(ctx context.Context) {
	now := s.now()
	_, err := s.Pool.Exec(ctx, `UPDATE telegram_outbox
		SET status=CASE WHEN attempts >= 5 THEN 'failed' ELSE 'pending' END,
		    next_at=CASE WHEN attempts >= 5 THEN next_at ELSE $1 END, claimed_at=NULL
		WHERE status='sending' AND claimed_at < $2`, now, now.Add(-2*time.Minute))
	if err != nil && ctx.Err() == nil {
		s.log().Warn("Telegram outbox recovery failed", "err", err)
	}
}

func (s *Service) enqueueDeadlines(ctx context.Context) {
	now := s.now()
	tag, err := s.Pool.Exec(ctx, `INSERT INTO telegram_outbox (shop_id, case_id, kind, created_at, next_at)
		SELECT c.shop_id, c.id, 'deadline', $1, $1
		FROM cases c JOIN telegram_links t ON t.shop_id=c.shop_id AND t.connected_at IS NOT NULL
		WHERE c.status IN ('not_checked', 'needs_decision', 'checking', 'check_failed')
		  AND c.deadline_at > $1 AND c.deadline_at <= $1 + interval '2 hours'
		  AND c.deadline_at >= t.connected_at + interval '2 hours'
		ON CONFLICT (shop_id, case_id, kind) DO NOTHING`, now)
	if err != nil {
		if ctx.Err() == nil {
			s.log().Warn("Telegram deadline enqueue failed", "err", err)
		}
		return
	}
	if tag.RowsAffected() > 0 {
		s.Wake()
	}
}

// ProcessOne claims and sends one outbox item (or a >3-return summary). It is exposed for deterministic tests.
func (s *Service) ProcessOne(ctx context.Context) bool {
	jobs, err := s.claimBatch(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	if err != nil {
		if ctx.Err() == nil {
			s.log().Warn("Telegram outbox claim failed", "err", err)
		}
		return false
	}
	if len(jobs) == 0 {
		return false
	}
	chatID, err := s.connectedChat(ctx, jobs[0].ShopID)
	if err != nil {
		s.retry(ctx, jobs, err, nil)
		return true
	}
	if chatID == nil {
		s.finish(ctx, jobs, "cancelled")
		return true
	}
	cases, err := s.messageCases(ctx, jobs)
	if err != nil {
		s.retry(ctx, jobs, err, nil)
		return true
	}
	if jobs[0].Kind == "deadline" {
		if len(cases) == 0 || !deadlineStillPending(cases[0], s.now()) {
			s.finish(ctx, jobs, "cancelled")
			return true
		}
	}
	text, buttons := s.compose(jobs[0].Kind, cases)
	if text == "" {
		s.finish(ctx, jobs, "cancelled")
		return true
	}
	if err := s.Bot.SendMessage(ctx, *chatID, text, buttons...); err != nil {
		var apiErr *apiError
		if errors.As(err, &apiErr) && apiErr.Code == 403 {
			if _, dbErr := s.Pool.Exec(ctx, `DELETE FROM telegram_links WHERE shop_id=$1 AND connected_at IS NOT NULL`, jobs[0].ShopID); dbErr != nil {
				s.log().Warn("Telegram blocked-link cleanup failed", "shop", jobs[0].ShopID, "err", dbErr)
			}
			s.finish(ctx, jobs, "failed")
			return true
		}
		s.retry(ctx, jobs, err, apiErr)
		return true
	}
	s.finishSent(ctx, jobs)
	return true
}

func (s *Service) claimBatch(ctx context.Context) ([]outboxJob, error) {
	now := s.now()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var first outboxJob
	err = tx.QueryRow(ctx, `SELECT id,shop_id,case_id,kind,attempts FROM telegram_outbox
		WHERE status='pending' AND attempts < 5 AND next_at <= $1
		ORDER BY next_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`, now).Scan(&first.ID, &first.ShopID, &first.CaseID, &first.Kind, &first.Attempts)
	if err != nil {
		return nil, err
	}
	ids := []int64{first.ID}
	if first.Kind == "new_return" && first.Attempts == 0 {
		rows, queryErr := tx.Query(ctx, `SELECT id FROM telegram_outbox
			WHERE shop_id=$1 AND kind='new_return' AND status='pending' AND attempts=0 AND next_at <= $2
			ORDER BY id FOR UPDATE SKIP LOCKED`, first.ShopID, now)
		if queryErr != nil {
			return nil, queryErr
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			ids = appendUniqueID(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(ids) <= 3 {
			ids = []int64{first.ID}
		}
	}
	rows, err := tx.Query(ctx, `UPDATE telegram_outbox SET status='sending', attempts=attempts+1, claimed_at=$2
		WHERE id=ANY($1) AND status='pending' RETURNING id,shop_id,case_id,kind,attempts`, ids, now)
	if err != nil {
		return nil, err
	}
	jobs := make([]outboxJob, 0, len(ids))
	for rows.Next() {
		var job outboxJob
		if err := rows.Scan(&job.ID, &job.ShopID, &job.CaseID, &job.Kind, &job.Attempts); err != nil {
			rows.Close()
			return nil, err
		}
		jobs = append(jobs, job)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return jobs, nil
}

func appendUniqueID(ids []int64, id int64) []int64 {
	for _, old := range ids {
		if old == id {
			return ids
		}
	}
	return append(ids, id)
}

func (s *Service) connectedChat(ctx context.Context, shopID string) (*int64, error) {
	var chatID *int64
	err := s.Pool.QueryRow(ctx, `SELECT chat_id FROM telegram_links WHERE shop_id=$1 AND connected_at IS NOT NULL ORDER BY connected_at DESC LIMIT 1`, shopID).Scan(&chatID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return chatID, err
}

func (s *Service) messageCases(ctx context.Context, jobs []outboxJob) ([]messageCase, error) {
	ids := make([]string, 0, len(jobs))
	for _, job := range jobs {
		ids = append(ids, job.CaseID)
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,item_name,title,status,deadline_at FROM cases WHERE shop_id=$1 AND id=ANY($2) ORDER BY seq`, jobs[0].ShopID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []messageCase
	for rows.Next() {
		var c messageCase
		if err := rows.Scan(&c.ID, &c.ItemName, &c.Title, &c.Status, &c.Deadline); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func deadlineStillPending(c messageCase, now time.Time) bool {
	if c.Deadline == nil || !c.Deadline.After(now) {
		return false
	}
	switch c.Status {
	case "not_checked", "needs_decision", "checking", "check_failed":
		return true
	}
	return false
}

func (s *Service) compose(kind string, cases []messageCase) (string, []Button) {
	if len(cases) == 0 {
		return "", nil
	}
	if kind == "deadline" {
		c := cases[0]
		if !deadlineStillPending(c, s.now()) {
			return "", nil
		}
		return fmt.Sprintf("Tenggat hampir habis: %s\nSisa %s. Retur yang tidak dijawab otomatis disetujui.", c.ItemName, remaining(c.Deadline.Sub(s.now()))), []Button{{Text: "Buka kasus", URL: s.caseURL(c.ID)}}
	}
	if len(cases) <= 3 {
		c := cases[0]
		if c.Title == "" {
			c.Title = "Pembeli mengajukan retur."
		}
		line := strings.TrimSpace(c.Title)
		message := fmt.Sprintf("Retur baru: %s\n%s", c.ItemName, line)
		if c.Deadline != nil {
			message += fmt.Sprintf("\nSisa %s untuk menjawab.", remaining(deadlineRemaining(c.Deadline, s.now())))
		}
		return message, []Button{{Text: "Buka kasus", URL: s.caseURL(c.ID)}}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Ada %d retur baru di antrean:", len(cases))
	for i, c := range cases {
		if i == 10 {
			fmt.Fprintf(&b, "\n… dan %d retur lainnya.", len(cases)-10)
			break
		}
		fmt.Fprintf(&b, "\n• %s", c.ItemName)
	}
	// One button: ten identical "Buka kasus" buttons would not say which case they open.
	return b.String(), []Button{{Text: "Buka antrean", URL: s.appURL("/#/antrean")}}
}

func deadlineRemaining(deadline *time.Time, now time.Time) time.Duration {
	if deadline == nil {
		return 0
	}
	left := deadline.Sub(now)
	if left < 0 {
		return 0
	}
	return left
}

func remaining(d time.Duration) string {
	minutes := int(d / time.Minute)
	return fmt.Sprintf("%d j %02d m", minutes/60, minutes%60)
}

func (s *Service) caseURL(caseID string) string {
	return s.appURL("/#/kasus/" + url.PathEscape(caseID))
}

func (s *Service) appURL(path string) string {
	base := strings.TrimRight(s.AppBaseURL, "/")
	if base == "" {
		base = "http://localhost:8080"
	}
	return base + path
}

func (s *Service) retry(ctx context.Context, jobs []outboxJob, err error, apiErr *apiError) {
	now := s.now()
	for _, job := range jobs {
		if job.Attempts >= 5 {
			if _, dbErr := s.Pool.Exec(ctx, `UPDATE telegram_outbox SET status='failed', claimed_at=NULL WHERE id=$1`, job.ID); dbErr != nil {
				s.log().Warn("Telegram outbox failure update failed", "shop", job.ShopID, "case", job.CaseID, "err", dbErr)
			}
			continue
		}
		delay := time.Duration(1<<(job.Attempts-1)) * time.Second
		if apiErr != nil && apiErr.RetryAfter > delay {
			delay = apiErr.RetryAfter
		}
		if _, dbErr := s.Pool.Exec(ctx, `UPDATE telegram_outbox SET status='pending', next_at=$2, claimed_at=NULL WHERE id=$1`, job.ID, now.Add(delay)); dbErr != nil {
			s.log().Warn("Telegram outbox retry update failed", "shop", job.ShopID, "case", job.CaseID, "err", dbErr)
		}
	}
	s.log().Warn("Telegram notification delivery failed", "shop", jobs[0].ShopID, "case", jobs[0].CaseID, "err", err)
}

func (s *Service) finish(ctx context.Context, jobs []outboxJob, status string) {
	ids := make([]int64, 0, len(jobs))
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE telegram_outbox SET status=$2,claimed_at=NULL WHERE id=ANY($1)`, ids, status); err != nil {
		s.log().Warn("Telegram outbox update failed", "shop", jobs[0].ShopID, "err", err)
	}
}

func (s *Service) finishSent(ctx context.Context, jobs []outboxJob) {
	ids := make([]int64, 0, len(jobs))
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE telegram_outbox SET status='sent',sent_at=$2,claimed_at=NULL WHERE id=ANY($1)`, ids, s.now()); err != nil {
		s.log().Warn("Telegram outbox sent update failed", "shop", jobs[0].ShopID, "err", err)
	}
}
