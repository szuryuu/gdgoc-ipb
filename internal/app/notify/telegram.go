// Package notify sends seller notifications and handles Telegram bot links.
package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	apiTimeout        = 10 * time.Second
	pollTimeout       = 35 * time.Second
	linkTTL           = 15 * time.Minute
	attemptWindow     = 15 * time.Minute
	maxFailedAttempts = 5
	codeAlphabet      = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
)

// Bot is a small Telegram Bot API client. BaseURL is overridable for httptest servers.
type Bot struct {
	Token   string
	BaseURL string
	HTTP    *http.Client
}

type apiError struct {
	Code       int
	RetryAfter time.Duration
	message    string
}

func (e *apiError) Error() string { return e.message }

func (b *Bot) call(ctx context.Context, method string, request, result any, timeout time.Duration) error {
	if b == nil || b.Token == "" {
		return errors.New("telegram bot is not configured")
	}
	base := strings.TrimRight(b.BaseURL, "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	body, err := json.Marshal(request)
	if err != nil {
		return errors.New("telegram request could not be encoded")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/bot"+b.Token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return errors.New("telegram request could not be created")
	}
	req.Header.Set("Content-Type", "application/json")
	client := b.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		// net/http errors include the complete request URL, which contains the bot token.
		return errors.New("telegram request failed")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return errors.New("telegram response could not be read")
	}
	var envelope struct {
		OK         bool            `json:"ok"`
		Result     json.RawMessage `json:"result"`
		ErrorCode  int             `json:"error_code"`
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return errors.New("telegram returned an invalid response")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !envelope.OK {
		code := envelope.ErrorCode
		if code == 0 {
			code = resp.StatusCode
		}
		return &apiError{Code: code, RetryAfter: time.Duration(envelope.Parameters.RetryAfter) * time.Second, message: fmt.Sprintf("telegram API returned status %d", code)}
	}
	if result != nil {
		if err := json.Unmarshal(envelope.Result, result); err != nil {
			return errors.New("telegram returned an invalid result")
		}
	}
	return nil
}

type Me struct {
	Username string `json:"username"`
}
type Update struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Text string `json:"text"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
	} `json:"message"`
}

func (b *Bot) GetMe(ctx context.Context) (Me, error) {
	var me Me
	err := b.call(ctx, "getMe", struct{}{}, &me, apiTimeout)
	return me, err
}

func (b *Bot) GetUpdates(ctx context.Context, offset int64) ([]Update, error) {
	var updates []Update
	err := b.call(ctx, "getUpdates", map[string]any{"offset": offset, "timeout": int(pollTimeout.Seconds() - 5), "allowed_updates": []string{"message"}}, &updates, pollTimeout)
	return updates, err
}

// Button is one link under a message.
type Button struct {
	Text string
	URL  string
}

func (b *Bot) SendMessage(ctx context.Context, chatID int64, text string, buttons ...Button) error {
	request := map[string]any{"chat_id": chatID, "text": text}
	var keyboard [][]map[string]string
	for _, button := range buttons {
		if strings.HasPrefix(strings.ToLower(button.URL), "https://") {
			keyboard = append(keyboard, []map[string]string{{"text": button.Text, "url": button.URL}})
		} else {
			request["text"] = request["text"].(string) + "\n" + button.URL
		}
	}
	if len(keyboard) > 0 {
		request["reply_markup"] = map[string]any{"inline_keyboard": keyboard}
	}
	return b.call(ctx, "sendMessage", request, nil, apiTimeout)
}

var ErrBotUnavailable = errors.New("telegram bot is unavailable")

type Service struct {
	Pool       *pgxpool.Pool
	Bot        *Bot
	AppBaseURL string
	Log        *slog.Logger
	Now        func() time.Time

	attemptMu sync.Mutex
	attempts  map[int64]failedAttempts
	wakeMu    sync.Mutex
	wake      chan struct{}
}

type failedAttempts struct {
	started time.Time
	count   int
}

type Link struct {
	DeepLink    string    `json:"deep_link"`
	Code        string    `json:"code"`
	ExpiresAt   time.Time `json:"expires_at"`
	BotUsername string    `json:"bot_username"`
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// CreateLink fetches the username before inserting a fresh, short-lived link.
func (s *Service) CreateLink(ctx context.Context, shopID string) (Link, error) {
	me, err := s.Bot.GetMe(ctx)
	if err != nil {
		return Link{}, fmt.Errorf("%w: %v", ErrBotUnavailable, err)
	}
	if strings.TrimSpace(me.Username) == "" {
		return Link{}, ErrBotUnavailable
	}
	now := s.now()
	expires := now.Add(linkTTL)
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Link{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id string
	if err := tx.QueryRow(ctx, `SELECT id FROM shops WHERE id=$1 FOR UPDATE`, shopID).Scan(&id); err != nil {
		return Link{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM telegram_links WHERE shop_id=$1 AND connected_at IS NULL`, shopID); err != nil {
		return Link{}, err
	}
	var code string
	for i := 0; i < 8; i++ {
		code, err = newCode()
		if err != nil {
			return Link{}, err
		}
		tag, execErr := tx.Exec(ctx, `INSERT INTO telegram_links (code, shop_id, expires_at) VALUES ($1,$2,$3) ON CONFLICT (code) DO NOTHING`, code, shopID, expires)
		if execErr != nil {
			return Link{}, execErr
		}
		if tag.RowsAffected() == 1 {
			break
		}
		code = ""
	}
	if code == "" {
		return Link{}, errors.New("telegram link code could not be generated")
	}
	if err := tx.Commit(ctx); err != nil {
		return Link{}, err
	}
	return Link{DeepLink: "https://t.me/" + me.Username + "?start=" + code, Code: code, ExpiresAt: expires, BotUsername: me.Username}, nil
}

func newCode() (string, error) {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	code := make([]byte, len(raw))
	for i, b := range raw {
		code[i] = codeAlphabet[int(b)%len(codeAlphabet)]
	}
	return string(code), nil
}

func (s *Service) Connected(ctx context.Context, shopID string) (bool, error) {
	var connected bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM telegram_links WHERE shop_id=$1 AND connected_at IS NOT NULL)`, shopID).Scan(&connected)
	return connected, err
}

// Run performs long polling in one goroutine and exits with ctx.
func (s *Service) Run(ctx context.Context) {
	var offset int64
	backoff := time.Second
	conflictWarned := false
	for ctx.Err() == nil {
		updates, err := s.Bot.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			var apiErr *apiError
			if errors.As(err, &apiErr) && apiErr.Code == http.StatusConflict {
				if !conflictWarned {
					s.log().Warn("Telegram bot polling conflict: another process is polling this bot")
					conflictWarned = true
				}
			} else {
				s.log().Warn("Telegram bot polling failed", "err", err)
			}
			if !sleep(ctx, backoff) {
				return
			}
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
			continue
		}
		backoff, conflictWarned = time.Second, false
		for _, update := range updates {
			if update.ID >= offset {
				offset = update.ID + 1
			}
			if err := s.handleUpdate(ctx, update); err != nil && ctx.Err() == nil {
				s.log().Warn("Telegram update handling failed", "err", err)
			}
		}
	}
}

func (s *Service) handleUpdate(ctx context.Context, update Update) error {
	if update.Message == nil || update.Message.Chat.Type != "private" {
		return nil
	}
	chatID := update.Message.Chat.ID
	text := strings.TrimSpace(update.Message.Text)
	parts := strings.Fields(text)
	if len(parts) > 0 && strings.EqualFold(strings.Split(parts[0], "@")[0], "/stop") {
		_, err := s.Pool.Exec(ctx, `DELETE FROM telegram_links WHERE chat_id=$1 AND connected_at IS NOT NULL`, chatID)
		if err != nil {
			return err
		}
		return s.sendReply(ctx, chatID, "Notifikasi Telegram sudah diputuskan.")
	}
	var code string
	if len(parts) > 0 && strings.EqualFold(strings.Split(parts[0], "@")[0], "/start") {
		if len(parts) == 2 {
			code = parts[1]
		}
	} else if len(parts) == 1 {
		code = parts[0]
	}
	if len(code) != 6 {
		return s.sendReply(ctx, chatID, "Untuk menghubungkan toko, buat kode baru di halaman Notifikasi Telegram lalu kirim kodenya ke sini.")
	}
	if !s.allowAttempt(chatID) {
		return s.sendReply(ctx, chatID, "Terlalu banyak kode yang salah. Tunggu 15 menit, lalu buat kode baru di halaman Notifikasi Telegram.")
	}
	_, err := s.consumeCode(ctx, strings.ToUpper(code), chatID)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, errInvalidCode) {
		s.failedAttempt(chatID)
		return s.sendReply(ctx, chatID, "Kode salah, kedaluwarsa, atau sudah dipakai. Buat kode baru di halaman Notifikasi Telegram.")
	}
	if err != nil {
		return err
	}
	s.attemptMu.Lock()
	delete(s.attempts, chatID)
	s.attemptMu.Unlock()
	return s.sendReply(ctx, chatID, "Toko sudah terhubung. Notifikasi retur akan dikirim ke sini.")
}

var errInvalidCode = errors.New("telegram link is invalid")

func (s *Service) consumeCode(ctx context.Context, code string, chatID int64) (string, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var shopID string
	if err := tx.QueryRow(ctx, `SELECT shop_id FROM telegram_links WHERE code=$1`, code).Scan(&shopID); err != nil {
		return "", err
	}
	// Lock the shop first, matching CreateLink's lock order and serializing competing codes.
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id FROM shops WHERE id=$1 FOR UPDATE`, shopID).Scan(&locked); err != nil {
		return "", err
	}
	var expires time.Time
	var connectedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT expires_at, connected_at FROM telegram_links WHERE code=$1 AND shop_id=$2 FOR UPDATE`, code, shopID).Scan(&expires, &connectedAt); err != nil {
		return "", err
	}
	if connectedAt != nil || !s.now().Before(expires) {
		return "", errInvalidCode
	}
	if _, err := tx.Exec(ctx, `UPDATE telegram_links SET chat_id=$2, connected_at=$3 WHERE code=$1`, code, chatID, s.now()); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM telegram_links WHERE shop_id=$1 AND code<>$2`, shopID, code); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return shopID, nil
}

func (s *Service) allowAttempt(chatID int64) bool {
	s.attemptMu.Lock()
	defer s.attemptMu.Unlock()
	if s.attempts == nil {
		s.attempts = make(map[int64]failedAttempts)
	}
	a := s.attempts[chatID]
	if s.now().Sub(a.started) >= attemptWindow {
		delete(s.attempts, chatID)
		return true
	}
	return a.count < maxFailedAttempts
}

func (s *Service) failedAttempt(chatID int64) {
	s.attemptMu.Lock()
	defer s.attemptMu.Unlock()
	if s.attempts == nil {
		s.attempts = make(map[int64]failedAttempts)
	}
	a := s.attempts[chatID]
	if a.started.IsZero() || s.now().Sub(a.started) >= attemptWindow {
		a = failedAttempts{started: s.now()}
	}
	a.count++
	s.attempts[chatID] = a
}

func (s *Service) sendReply(ctx context.Context, chatID int64, text string) error {
	if err := s.Bot.SendMessage(ctx, chatID, text); err != nil {
		return fmt.Errorf("send Telegram reply: %w", err)
	}
	return nil
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
