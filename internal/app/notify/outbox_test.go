package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/testdb"
)

type telegramResponse struct {
	status int
	body   string
}

type outboxFixture struct {
	service   *Service
	pool      *pgxpool.Pool
	now       time.Time
	mu        sync.Mutex
	responses []telegramResponse
	messages  []map[string]any
}

func newOutboxFixture(t *testing.T, appBase string, responses ...telegramResponse) *outboxFixture {
	t.Helper()
	f := &outboxFixture{pool: testdb.New(t), now: time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC), responses: responses}
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO shops (id,name,initials,connected,demo) VALUES ('outbox-shop','Toko Uji','TU',true,true)`); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.messages = append(f.messages, body)
		response := telegramResponse{status: 200, body: `{"ok":true,"result":{"message_id":1}}`}
		if len(f.responses) > 0 {
			response = f.responses[0]
			f.responses = f.responses[1:]
		}
		w.WriteHeader(response.status)
		io.WriteString(w, response.body)
	}))
	t.Cleanup(server.Close)
	f.service = &Service{Pool: f.pool, Bot: &Bot{Token: "fake-token", BaseURL: server.URL, HTTP: server.Client()}, AppBaseURL: appBase, Now: func() time.Time { return f.now }}
	return f
}

func (f *outboxFixture) connect(t *testing.T, connectedAt time.Time) {
	t.Helper()
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO telegram_links (code,shop_id,chat_id,expires_at,connected_at) VALUES ('BOTLINK','outbox-shop',77,$1,$2)`, connectedAt.Add(24*time.Hour), connectedAt); err != nil {
		t.Fatal(err)
	}
}

func (f *outboxFixture) addCase(t *testing.T, id, status, item, title string, deadline *time.Time) {
	t.Helper()
	seq, _ := strconv.Atoi(strings.TrimPrefix(id, "R-"))
	_, err := f.pool.Exec(t.Context(), `INSERT INTO cases (shop_id,id,seq,return_sn,order_sn,title,reason,item_name,item_price,status,marketplace_status,deadline_at,created_at,synced_at)
		VALUES ('outbox-shop',$1,$2,$3,$4,$5,'Barang rusak',$6,89000,$7,'REQUESTED',$8,$9,$9)`, id, seq, "SN-"+id, "ORDER-"+id, title, item, status, deadline, f.now)
	if err != nil {
		t.Fatal(err)
	}
}

func (f *outboxFixture) enqueue(t *testing.T, id, kind string) {
	t.Helper()
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO telegram_outbox (shop_id,case_id,kind,created_at,next_at) VALUES ('outbox-shop',$1,$2,$3,$3)`, id, kind, f.now); err != nil {
		t.Fatal(err)
	}
}

func TestNewReturnMessageIsPlainTextAndSentOnce(t *testing.T) {
	f := newOutboxFixture(t, "http://localhost:8080")
	f.connect(t, f.now.Add(-3*time.Hour))
	deadline := f.now.Add(95 * time.Minute)
	f.addCase(t, "R-01", "needs_decision", "Lampu <>& LED", "Pembeli bilang kap & retak <", &deadline)
	f.enqueue(t, "R-01", "new_return")
	if !f.service.ProcessOne(t.Context()) {
		t.Fatal("no job processed")
	}
	if f.service.ProcessOne(t.Context()) {
		t.Fatal("sent job was processed twice")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.messages) != 1 {
		t.Fatalf("messages=%d", len(f.messages))
	}
	text := f.messages[0]["text"].(string)
	for _, want := range []string{"Lampu <>& LED", "Pembeli bilang kap & retak <", "Sisa 1 j 35 m", "http://localhost:8080/#/kasus/R-01"} {
		if !strings.Contains(text, want) {
			t.Errorf("message %q missing %q", text, want)
		}
	}
	if f.messages[0]["parse_mode"] != nil {
		t.Fatal("plain text must not set parse_mode")
	}
}

func TestDeadlineQueuedOnceAndAnsweredCaseIsCancelled(t *testing.T) {
	f := newOutboxFixture(t, "https://app.example")
	f.connect(t, f.now.Add(-3*time.Hour))
	deadline := f.now.Add(90 * time.Minute)
	f.addCase(t, "R-01", "needs_decision", "Lampu", "Pembeli bilang retak", &deadline)
	f.service.enqueueDeadlines(t.Context())
	f.service.enqueueDeadlines(t.Context())
	var n int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM telegram_outbox WHERE kind='deadline'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("deadline queue count=%d err=%v", n, err)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE cases SET status='done' WHERE shop_id='outbox-shop' AND id='R-01'`); err != nil {
		t.Fatal(err)
	}
	if !f.service.ProcessOne(t.Context()) {
		t.Fatal("job not processed")
	}
	if len(f.messages) != 0 {
		t.Fatalf("sent deadline for answered case: %v", f.messages)
	}
	var status string
	if err := f.pool.QueryRow(t.Context(), `SELECT status FROM telegram_outbox WHERE kind='deadline'`).Scan(&status); err != nil || status != "cancelled" {
		t.Fatalf("status=%s err=%v", status, err)
	}
}

func TestDeadlineExactlyAtConnectionThresholdIsQueued(t *testing.T) {
	f := newOutboxFixture(t, "https://app.example")
	f.connect(t, f.now)
	deadline := f.now.Add(2 * time.Hour)
	f.addCase(t, "R-01", "needs_decision", "Lampu", "Pembeli bilang retak", &deadline)
	f.service.enqueueDeadlines(t.Context())
	var n int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM telegram_outbox WHERE kind='deadline'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("deadline queue count=%d err=%v", n, err)
	}
}

func TestDeadlineAlreadyPassedBeforeTelegramConnectionIsSkipped(t *testing.T) {
	f := newOutboxFixture(t, "https://app.example")
	f.connect(t, f.now.Add(-10*time.Minute))
	deadline := f.now.Add(time.Hour)
	f.addCase(t, "R-01", "needs_decision", "Lampu", "Pembeli bilang retak", &deadline)
	f.service.enqueueDeadlines(t.Context())
	var n int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM telegram_outbox WHERE kind='deadline'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("deadline queue count=%d err=%v", n, err)
	}
}

func TestDeadlineMessageSendsOnceWithCaseButton(t *testing.T) {
	f := newOutboxFixture(t, "https://app.example")
	f.connect(t, f.now.Add(-3*time.Hour))
	deadline := f.now.Add(118 * time.Minute)
	f.addCase(t, "R-01", "needs_decision", "Lampu", "Pembeli bilang retak", &deadline)
	f.enqueue(t, "R-01", "deadline")
	if !f.service.ProcessOne(t.Context()) || f.service.ProcessOne(t.Context()) {
		t.Fatal("expected exactly one send")
	}
	if len(f.messages) != 1 {
		t.Fatalf("messages=%d", len(f.messages))
	}
	text := f.messages[0]["text"].(string)
	if !strings.Contains(text, "Tenggat hampir habis: Lampu") || !strings.Contains(text, "otomatis disetujui") {
		t.Fatalf("text=%q", text)
	}
	markup, _ := json.Marshal(f.messages[0]["reply_markup"])
	if !strings.Contains(string(markup), "https://app.example/#/kasus/R-01") {
		t.Fatalf("button=%s", markup)
	}
}

func TestTelegramNetworkFailureIsRetried(t *testing.T) {
	f := newOutboxFixture(t, "https://app.example")
	f.connect(t, f.now.Add(-3*time.Hour))
	f.addCase(t, "R-01", "needs_decision", "Lampu", "Retur", nil)
	f.enqueue(t, "R-01", "new_return")
	calls := 0
	f.service.Bot.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("temporary network failure")
		}
		return http.DefaultTransport.RoundTrip(r)
	})}
	f.service.ProcessOne(t.Context())
	var next time.Time
	if err := f.pool.QueryRow(t.Context(), `SELECT next_at FROM telegram_outbox`).Scan(&next); err != nil {
		t.Fatal(err)
	}
	if !next.Equal(f.now.Add(time.Second)) {
		t.Fatalf("retry at %v", next)
	}
	f.now = next
	if !f.service.ProcessOne(t.Context()) {
		t.Fatal("network retry was not processed")
	}
	var status string
	if err := f.pool.QueryRow(t.Context(), `SELECT status FROM telegram_outbox`).Scan(&status); err != nil || status != "sent" {
		t.Fatalf("status=%s err=%v", status, err)
	}
}

func TestTelegramRetries429RetryAfter5xxAndStopsAfterFive(t *testing.T) {
	f := newOutboxFixture(t, "https://app.example",
		telegramResponse{429, `{"ok":false,"error_code":429,"parameters":{"retry_after":17}}`},
		telegramResponse{500, `{"ok":false,"error_code":500}`},
		telegramResponse{502, `{"ok":false,"error_code":502}`},
		telegramResponse{503, `{"ok":false,"error_code":503}`},
		telegramResponse{500, `{"ok":false,"error_code":500}`})
	f.connect(t, f.now.Add(-3*time.Hour))
	f.addCase(t, "R-01", "needs_decision", "Lampu", "Retur", nil)
	f.enqueue(t, "R-01", "new_return")
	f.service.ProcessOne(t.Context())
	var next time.Time
	if err := f.pool.QueryRow(t.Context(), `SELECT next_at FROM telegram_outbox`).Scan(&next); err != nil {
		t.Fatal(err)
	}
	if !next.Equal(f.now.Add(17 * time.Second)) {
		t.Fatalf("retry at %v, want %v", next, f.now.Add(17*time.Second))
	}
	f.now = next
	for i := 1; i < 5; i++ {
		f.service.ProcessOne(t.Context())
		f.now = f.now.Add(time.Hour)
	}
	var status string
	var attempts int
	if err := f.pool.QueryRow(t.Context(), `SELECT status,attempts FROM telegram_outbox`).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || attempts != 5 {
		t.Fatalf("status=%s attempts=%d", status, attempts)
	}
	if len(f.messages) != 5 {
		t.Fatalf("HTTP attempts=%d", len(f.messages))
	}
}

func TestTelegram403UnlinksShopAndStopsRetrying(t *testing.T) {
	f := newOutboxFixture(t, "https://app.example", telegramResponse{403, `{"ok":false,"error_code":403}`})
	f.connect(t, f.now.Add(-3*time.Hour))
	f.addCase(t, "R-01", "needs_decision", "Lampu", "Retur", nil)
	f.enqueue(t, "R-01", "new_return")
	f.service.ProcessOne(t.Context())
	var links int
	var status string
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM telegram_links WHERE connected_at IS NOT NULL`).Scan(&links); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(t.Context(), `SELECT status FROM telegram_outbox`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if links != 0 || status != "failed" {
		t.Fatalf("links=%d status=%s", links, status)
	}
}

func TestMoreThanThreeNewReturnsAreOneSummary(t *testing.T) {
	f := newOutboxFixture(t, "https://app.example")
	f.connect(t, f.now.Add(-3*time.Hour))
	for i := 1; i <= 4; i++ {
		id := fmt.Sprintf("R-%02d", i)
		f.addCase(t, id, "needs_decision", fmt.Sprintf("Barang %d", i), "Retur", nil)
		f.enqueue(t, id, "new_return")
	}
	if !f.service.ProcessOne(t.Context()) {
		t.Fatal("no job processed")
	}
	if len(f.messages) != 1 {
		t.Fatalf("summary messages=%d", len(f.messages))
	}
	if !strings.Contains(f.messages[0]["text"].(string), "Ada 4 retur baru") {
		t.Fatalf("summary=%v", f.messages[0])
	}
	markup := fmt.Sprint(f.messages[0]["reply_markup"])
	if strings.Count(markup, "Buka") != 1 || !strings.Contains(markup, "https://app.example/#/antrean") {
		t.Fatalf("summary buttons=%s", markup)
	}
}

func TestDeadlineCoversCasesNotCheckedYet(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	deadline := now.Add(time.Hour)
	for status, want := range map[string]bool{"not_checked": true, "needs_decision": true, "checking": true, "check_failed": true, "done": false, "appeal_in_progress": false, "waiting_buyer": false} {
		if got := deadlineStillPending(messageCase{Status: status, Deadline: &deadline}, now); got != want {
			t.Errorf("%s: pending=%v, want %v", status, got, want)
		}
	}
}
