package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"saksiretur/internal/app/httpapi"
	"saksiretur/internal/app/notify"
	"saksiretur/internal/testdb"
	"saksiretur/web"
)

func TestTelegramAPIUsesBotUsernameAndDatabaseStatus(t *testing.T) {
	pool := testdb.New(t)
	bot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path[len(r.URL.Path)-5:] != "getMe" {
			t.Errorf("unexpected Telegram method %q", r.URL.Path)
		}
		io.WriteString(w, `{"ok":true,"result":{"username":"LiveUjiBot"}}`)
	}))
	defer bot.Close()
	service := &notify.Service{Pool: pool, Bot: &notify.Bot{Token: "fake-token", BaseURL: bot.URL, HTTP: bot.Client()}}
	h, err := httpapi.New(httpapi.Deps{Static: web.FS, Pool: pool, WebAPIMode: "http", SessionSecret: "telegram-test", Telegram: service})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{h: h, pool: pool}
	cookies := e.login(t)
	caps := decode(t, e.do(http.MethodGet, "/api/capabilities", nil, false))
	if caps["telegram"] != true {
		t.Fatalf("telegram capability = %v", caps["telegram"])
	}
	rec := e.do(http.MethodPost, "/api/telegram/link", cookies, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("link: %d %s", rec.Code, rec.Body)
	}
	link := decode(t, rec)
	if link["bot_username"] != "LiveUjiBot" || link["code"] == nil || link["expires_at"] == nil || link["deep_link"] == nil {
		t.Fatalf("link response=%v", link)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE telegram_links SET chat_id=77,connected_at=now() WHERE code=$1`, link["code"]); err != nil {
		t.Fatal(err)
	}
	status := decode(t, e.do(http.MethodGet, "/api/telegram/status", cookies, false))
	if status["connected"] != true {
		t.Fatalf("status=%v", status)
	}
	session := decode(t, e.do(http.MethodGet, "/api/session", cookies, false))
	if session["telegram"].(map[string]any)["connected"] != true {
		t.Fatalf("session=%v", session["telegram"])
	}
}
