package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"saksiretur/internal/testdb"
)

func newServiceTest(t *testing.T) (*Service, *pgxpool.Pool, *sync.Mutex, *[]string) {
	t.Helper()
	pool := testdb.New(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO shops (id,name,initials,connected,demo) VALUES ('tg-test','Toko Uji','TU',true,true)`); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var messages []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if method == "getMe" {
			io.WriteString(w, `{"ok":true,"result":{"username":"UjiBot"}}`)
			return
		}
		if method == "sendMessage" {
			var body struct {
				Text string `json:"text"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			messages = append(messages, body.Text)
			mu.Unlock()
			io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
			return
		}
		http.Error(w, `{"ok":false,"error_code":404}`, http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	return &Service{Pool: pool, Bot: &Bot{Token: "fake", BaseURL: server.URL, HTTP: server.Client()}, Now: time.Now}, pool, &mu, &messages
}

func update(id int64, text string) Update {
	m := &struct {
		Text string `json:"text"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
	}{}
	m.Text = text
	m.Chat.ID = 77
	m.Chat.Type = "private"
	return Update{ID: id, Message: m}
}

func TestTelegramLinkValidWrongExpiredAndUsed(t *testing.T) {
	t.Run("valid and used", func(t *testing.T) {
		s, pool, _, _ := newServiceTest(t)
		link, err := s.CreateLink(t.Context(), "tg-test")
		if err != nil {
			t.Fatal(err)
		}
		if link.BotUsername != "UjiBot" || !strings.Contains(link.DeepLink, "UjiBot?start="+link.Code) {
			t.Fatalf("link = %+v", link)
		}
		if err := s.handleUpdate(t.Context(), update(1, "/START "+strings.ToLower(link.Code))); err != nil {
			t.Fatal(err)
		}
		var chat int64
		var connected *time.Time
		if err := pool.QueryRow(t.Context(), `SELECT chat_id,connected_at FROM telegram_links WHERE code=$1`, link.Code).Scan(&chat, &connected); err != nil {
			t.Fatal(err)
		}
		if chat != 77 || connected == nil {
			t.Fatalf("claimed link = chat %d, connected %v", chat, connected)
		}
		if err := s.handleUpdate(t.Context(), update(2, link.Code)); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM telegram_links WHERE code=$1`, link.Code).Scan(&n); err != nil || n != 1 {
			t.Fatalf("used link count = %d, %v", n, err)
		}
	})
	t.Run("wrong and expired", func(t *testing.T) {
		s, pool, _, _ := newServiceTest(t)
		fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		s.Now = func() time.Time { return fixed }
		link, err := s.CreateLink(t.Context(), "tg-test")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.handleUpdate(t.Context(), update(1, "ZZZZZZ")); err != nil {
			t.Fatal(err)
		}
		s.Now = func() time.Time { return fixed.Add(16 * time.Minute) }
		if err := s.handleUpdate(t.Context(), update(2, link.Code)); err != nil {
			t.Fatal(err)
		}
		var connected int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM telegram_links WHERE connected_at IS NOT NULL`).Scan(&connected); err != nil || connected != 0 {
			t.Fatalf("connected count = %d, %v", connected, err)
		}
	})
}

func TestTelegramConcurrentCodeCanConnectOnlyOnce(t *testing.T) {
	s, pool, _, _ := newServiceTest(t)
	link, err := s.CreateLink(t.Context(), "tg-test")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := s.handleUpdate(context.Background(), update(int64(i+1), "/start "+link.Code)); err != nil {
				t.Errorf("handle: %v", err)
			}
		}(i)
	}
	wg.Wait()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM telegram_links WHERE code=$1 AND connected_at IS NOT NULL`, link.Code).Scan(&n); err != nil || n != 1 {
		t.Fatalf("connected count = %d, %v", n, err)
	}
}

func TestTelegramWrongCodeLimitIsPerChat(t *testing.T) {
	s, _, _, messages := newServiceTest(t)
	for i := 0; i < 6; i++ {
		if err := s.handleUpdate(t.Context(), update(int64(i+1), "BADBAD")); err != nil {
			t.Fatal(err)
		}
	}
	if len(*messages) != 6 || !strings.Contains((*messages)[5], "Terlalu banyak") {
		t.Fatalf("messages = %v", *messages)
	}
}
