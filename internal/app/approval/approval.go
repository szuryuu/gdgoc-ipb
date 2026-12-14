// Package approval menegakkan persetujuan seller (PRD §9.4): payload_hash, token sekali pakai, dan verifikasinya.
//
// Alurnya: persetujuan dibuat berstatus pending (tabel approvals) dengan payload_hash. Saat seller menyetujui,
// Store.Issue menerbitkan token acak (hanya hash-nya yang disimpan). Adapter marketplace memanggil
// Store.Consume sebelum setiap panggilan tulis; panggilan ditolak kecuali token, hash, dan isi panggilannya sah.
package approval

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"returjaga/internal/app/store"
)

var (
	ErrNoToken         = errors.New("persetujuan: token kosong")
	ErrInvalidToken    = errors.New("persetujuan: token tidak dikenal")
	ErrPayloadMismatch = errors.New("persetujuan: isi panggilan tidak sama dengan yang disetujui")
	ErrExpired         = errors.New("persetujuan: token kedaluwarsa")
	ErrUsed            = errors.New("persetujuan: token sudah dipakai untuk panggilan ini")
	ErrNotIssuable     = errors.New("persetujuan: tidak ditemukan, sudah lewat batas waktu, atau bukan lagi menunggu")
)

// Call adalah satu panggilan tulis ke marketplace, mis. {"returns.offer", {"return_sn": "...", "amount": 19200}}.
type Call struct {
	Endpoint string         `json:"endpoint"`
	Args     map[string]any `json:"args"`
}

// Grant dibawa bersama panggilan tulis: token dari Issue dan payload_hash yang disetujui seller.
// ApprovalID dipakai sebagai idempotency key saat memanggil marketplace.
type Grant struct {
	Token       string
	PayloadHash string
	ApprovalID  string // idempotency key ke marketplace
}

// Verifier dipanggil adapter marketplace sebelum setiap panggilan tulis.
type Verifier interface {
	Consume(ctx context.Context, g Grant, c Call) error
}

// Hash mengikat persetujuan ke isinya: sha256 (hex penuh) dari JSON kanonik.
// Field diserialisasi dalam urutan tetap (struct, bukan map) sehingga hasilnya deterministik.
// Argumen map[string]any pada Calls di-encode dengan kunci terurut alfabetis (perilaku json.Marshal).
// Hash mengikat shop_id dan case_id agar persetujuan tidak bisa dipakai lintas toko atau kasus.
// Antarmuka menampilkan 8 karakter pertama; adapter membandingkan hash 64 karakter penuh.
func Hash(shopID, caseID, option, returnSN string, amount *int64, calls []Call) string {
	b, _ := json.Marshal(struct {
		ShopID   string `json:"shop_id"`
		CaseID   string `json:"case_id"`
		Option   string `json:"option"`
		ReturnSN string `json:"return_sn"`
		Amount   *int64 `json:"amount"`
		Calls    []Call `json:"calls"`
	}{shopID, caseID, option, returnSN, amount, calls}) // kunci map args diurutkan json.Marshal → deterministik
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// TokenHash adalah nilai yang disimpan di approvals.token_hash.
func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type Store struct {
	Pool *pgxpool.Pool
	TTL  time.Duration    // masa berlaku token (APPROVAL_TOKEN_TTL_MINUTES)
	Now  func() time.Time // default time.Now
}

var _ Verifier = (*Store)(nil)

func NewStore(pool *pgxpool.Pool, ttl time.Duration) *Store { return &Store{Pool: pool, TTL: ttl} }

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Issue menerbitkan token baru untuk persetujuan milik shopID yang masih pending dan belum kedaluwarsa.
// Token lama (bila ada) tidak berlaku lagi; endpoint yang sudah terpakai tetap terpakai.
func (s *Store) Issue(ctx context.Context, shopID, approvalID string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	now := s.now()
	exp := now.Add(s.TTL)
	// Izinkan 'pending' dan 'failed' (retry setelah marketplace gagal).
	n, err := store.New(s.Pool).IssueApprovalTokenForRetry(ctx, store.IssueApprovalTokenRetryParams{
		ID: approvalID, ShopID: shopID, TokenHash: pgtype.Text{String: TokenHash(token), Valid: true}, TokenExpiresAt: &exp, Now: now,
	})
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", ErrNotIssuable
	}
	return token, nil
}

// Consume memeriksa dan memakai token untuk satu panggilan. Pemeriksaan dan penandaan "terpakai"
// terjadi dalam satu transaksi dengan baris approvals terkunci, jadi dua panggilan serentak tidak bisa
// sama-sama lolos. Panggilan sah hanya bila: token dikenal, hash cocok, call ada di daftar yang disetujui
// (endpoint dan argumennya sama), endpoint itu belum dipakai, dan token belum kedaluwarsa.
func (s *Store) Consume(ctx context.Context, g Grant, c Call) error {
	if g.Token == "" {
		return ErrNoToken
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op setelah Commit
	q := store.New(tx)

	row, err := q.LockApprovalByToken(ctx, pgtype.Text{String: TokenHash(g.Token), Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if row.PayloadHash != g.PayloadHash {
		return ErrPayloadMismatch
	}
	if !approved(row.Calls, c) {
		return ErrPayloadMismatch
	}
	if slices.Contains(row.ConsumedEndpoints, c.Endpoint) {
		return ErrUsed
	}
	if row.TokenExpiresAt == nil || !s.now().Before(*row.TokenExpiresAt) {
		return ErrExpired
	}
	if err := q.MarkEndpointConsumed(ctx, store.MarkEndpointConsumedParams{ID: row.ID, Endpoint: c.Endpoint}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// approved: apakah c termasuk panggilan yang disetujui (endpoint sama, argumen sama setelah dinormalkan lewat JSON).
func approved(stored json.RawMessage, c Call) bool {
	var calls []Call
	if err := json.Unmarshal(stored, &calls); err != nil {
		return false
	}
	want, err := normalize(c.Args)
	if err != nil {
		return false
	}
	for _, sc := range calls {
		if sc.Endpoint != c.Endpoint {
			continue
		}
		have, err := normalize(sc.Args)
		if err == nil && reflect.DeepEqual(have, want) {
			return true
		}
	}
	return false
}

// StartSendingAndIssue adalah operasi atomic: mengubah status 'pending'/'failed' → 'sending',
// menyimpan token_hash dan sending_at dalam satu UPDATE, lalu mengembalikan token plaintext.
// Dua goroutine yang memanggil ini bersamaan: hanya SATU UPDATE berhasil (PostgreSQL serial);
// goroutine yang kalah mendapat pgx.ErrNoRows dan harus mengembalikan 409 TANPA memanggil marketplace.
func (s *Store) StartSendingAndIssue(ctx context.Context, shopID, approvalID string) (token string, row store.StartSendingRow, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	now := s.now()
	exp := now.Add(s.TTL)
	tokHash := TokenHash(tok)

	const sql = `UPDATE approvals
		SET status = 'sending', token_hash = $1, token_expires_at = $2, sending_at = $3
		WHERE id = $4 AND shop_id = $5 AND status IN ('pending','failed') AND expires_at > $3
		RETURNING case_id, option, amount, calls, payload_hash, title, decided_by`

	if err = s.Pool.QueryRow(ctx, sql, tokHash, exp, now, approvalID, shopID).
		Scan(&row.CaseID, &row.Option, &row.Amount, &row.Calls, &row.PayloadHash, &row.Title, &row.DecidedBy); err != nil {
		return
	}
	return tok, row, nil
}

// RecoverStuckSends menandai approval yang macet di status 'sending' (lebih tua dari maxAge)
// sebagai 'failed' dan menghapus consumed_endpoints agar seller bisa mencoba lagi.
// Dipanggil saat app start dan secara berkala.
func (s *Store) RecoverStuckSends(ctx context.Context, maxAge time.Duration) (int, error) {
	const sql = `UPDATE approvals
		SET status = 'failed', consumed_endpoints = '{}'
		WHERE status = 'sending' AND sending_at IS NOT NULL AND sending_at < $1`
	cutoff := s.now().Add(-maxAge)
	result, err := s.Pool.Exec(ctx, sql, cutoff)
	if err != nil {
		return 0, err
	}
	return int(result.RowsAffected()), nil
}

// RollbackConsume menghapus endpoint dari consumed_endpoints sehingga bisa dicoba lagi.
// Dipanggil saat marketplace gagal setelah Consume berhasil (token masih berlaku).
func (s *Store) RollbackConsume(ctx context.Context, approvalID, endpoint string) error {
	const sql = `UPDATE approvals
		SET consumed_endpoints = array_remove(consumed_endpoints, $1::text)
		WHERE id = $2`
	_, err := s.Pool.Exec(ctx, sql, endpoint, approvalID)
	return err
}

func normalize(args map[string]any) (any, error) {
	b, err := json.Marshal(args)
	if err != nil {
		return nil, fmt.Errorf("argumen: %w", err)
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	return v, nil
}
