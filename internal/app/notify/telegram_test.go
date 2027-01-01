package notify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBotMethodsAndLocalButtonFallback(t *testing.T) {
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/botfake-token/") {
			t.Errorf("unexpected bot path: %s", r.URL.Path)
		}
		switch strings.TrimPrefix(r.URL.Path[strings.LastIndex(r.URL.Path, "/"):], "/") {
		case "getMe":
			io.WriteString(w, `{"ok":true,"result":{"username":"ExampleBot"}}`)
		case "getUpdates":
			io.WriteString(w, `{"ok":true,"result":[{"update_id":8,"message":{"text":"K7Q2M9","chat":{"id":77,"type":"private"}}}]}`)
		case "sendMessage":
			_ = json.NewDecoder(r.Body).Decode(&sent)
			io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	bot := &Bot{Token: "fake-token", BaseURL: server.URL, HTTP: server.Client()}
	me, err := bot.GetMe(context.Background())
	if err != nil || me.Username != "ExampleBot" {
		t.Fatalf("getMe = %+v, %v", me, err)
	}
	updates, err := bot.GetUpdates(context.Background(), 8)
	if err != nil || len(updates) != 1 || updates[0].ID != 8 {
		t.Fatalf("getUpdates = %+v, %v", updates, err)
	}
	if err := bot.SendMessage(context.Background(), 123, "retur", Button{Text: "Buka kasus", URL: "http://localhost:8080/#/kasus/R-01"}); err != nil {
		t.Fatal(err)
	}
	if sent["reply_markup"] != nil {
		t.Fatalf("local URL got inline keyboard: %v", sent)
	}
	if !strings.Contains(sent["text"].(string), "http://localhost:8080/#/kasus/R-01") {
		t.Fatalf("local URL not in text: %v", sent)
	}
	if err := bot.SendMessage(context.Background(), 123, "retur", Button{Text: "Buka kasus", URL: "https://example.test/#/kasus/R-01"}); err != nil {
		t.Fatal(err)
	}
	if sent["reply_markup"] == nil {
		t.Fatalf("HTTPS URL missing inline keyboard: %v", sent)
	}
}

func TestBotRedactsTokenFromErrorsAndLogs(t *testing.T) {
	const token = "123456:private-token"
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("dial failed for " + r.URL.String())
	})
	bot := &Bot{Token: token, BaseURL: "https://api.telegram.org", HTTP: &http.Client{Transport: transport}}
	if _, err := bot.GetMe(context.Background()); err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("error leaks token: %v", err)
	}

	var output strings.Builder
	ctx, cancel := context.WithCancel(context.Background())
	logger := slog.New(slog.NewTextHandler(cancelWriter{out: &output, cancel: cancel}, nil))
	service := &Service{Bot: bot, Log: logger}
	service.Run(ctx)
	if strings.Contains(output.String(), token) {
		t.Fatalf("log leaks token: %s", output.String())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type cancelWriter struct {
	out    *strings.Builder
	cancel context.CancelFunc
}

func (w cancelWriter) Write(p []byte) (int, error) {
	n, err := w.out.Write(p)
	w.cancel()
	return n, err
}
