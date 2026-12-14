package state

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// confirmedJSON adalah bentuk JSON catatan konfirmasi di mock.shop_state.
type confirmedJSON struct {
	K  string `json:"k"`
	At int64  `json:"at"`
}

// offeredJSON adalah bentuk JSON catatan tawaran di mock.shop_state.
type offeredJSON struct {
	K   string `json:"k"`
	Amt int64  `json:"amt"`
	At  int64  `json:"at"`
}

// Registry mengelola satu *Store per toko marketplace dengan persistensi opsional ke Postgres.
//
// Urutan persistensi (DB-first): Confirm/Offer menulis ke mock.shop_state terlebih dahulu
// dalam satu upsert atomik, lalu baru memperbarui memori. Kalau upsert gagal, memori tidak
// berubah dan error dikembalikan ke pemanggil. Respons HTTP dikirim setelah commit selesai.
//
// Thread-safe.
type Registry struct {
	mu     sync.Mutex
	stores map[string]*Store
	seed   []byte        // JSON dari seed/cases.json; dipakai untuk tiap toko baru
	pool   *pgxpool.Pool // nil = tidak ada persistensi (tes)
	now    func() time.Time
}

// NewRegistry membuat registry baru. seed adalah berkas cases.json mentah.
// pool boleh nil untuk operasi hanya-memori.
func NewRegistry(seed []byte, pool *pgxpool.Pool, now func() time.Time) *Registry {
	if now == nil {
		now = time.Now
	}
	return &Registry{
		stores: make(map[string]*Store),
		seed:   seed,
		pool:   pool,
		now:    now,
	}
}

// AddStore mendaftarkan store yang sudah dibuat untuk shopID. Dipakai di tes.
func (r *Registry) AddStore(shopID string, s *Store) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stores[shopID] = s
}

// StoreFor mengembalikan Store untuk shopID (lazy-load dari seed + DB bila belum ada).
func (r *Registry) StoreFor(shopID string) *Store {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.storeFor(shopID)
}

// storeFor dipanggil dengan r.mu terkunci.
func (r *Registry) storeFor(shopID string) *Store {
	if s, ok := r.stores[shopID]; ok {
		return s
	}
	s, err := Load(r.seed, r.now())
	if err != nil {
		// Seed divalidasi saat startup; bila Load gagal di sini, kembalikan store kosong.
		s = &Store{
			orders:    map[string]Order{},
			evidence:  map[string][]Evidence{},
			confirmed: map[string]confirmedReturn{},
			offered:   map[string]offeredReturn{},
		}
	}
	if r.pool != nil && shopID != "" {
		r.loadFromDB(shopID, s)
	}
	r.stores[shopID] = s
	return s
}

// loadFromDB memuat state confirmed/offered dari mock.shop_state ke store s.
func (r *Registry) loadFromDB(shopID string, s *Store) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var confRaw, offRaw []byte
	err := r.pool.QueryRow(ctx,
		`SELECT confirmed, offered FROM mock.shop_state WHERE marketplace_shop_id = $1`,
		shopID,
	).Scan(&confRaw, &offRaw)
	if err != nil {
		return // belum ada data tersimpan; tidak apa-apa
	}

	var conf map[string]confirmedJSON
	var off map[string]offeredJSON
	_ = json.Unmarshal(confRaw, &conf)
	_ = json.Unmarshal(offRaw, &off)

	s.mu.Lock()
	defer s.mu.Unlock()
	for sn, c := range conf {
		s.confirmed[sn] = confirmedReturn{idempotencyKey: c.K, at: c.At}
		s.updateReturnStatus(sn, "ACCEPTED")
	}
	for sn, o := range off {
		s.offered[sn] = offeredReturn{idempotencyKey: o.K, amount: o.Amt, at: o.At}
	}
}

// upsertConfirmedEntry atomically adds one confirmed entry to mock.shop_state.
// Dipanggil saat s.mu terkunci (dari dalam ConfirmTx via commit func).
func (r *Registry) upsertConfirmedEntry(ctx context.Context, shopID, returnSN, idempotencyKey string) error {
	at := time.Now().Unix()
	entryJSON, _ := json.Marshal(confirmedJSON{K: idempotencyKey, At: at})
	_, err := r.pool.Exec(ctx, `
		INSERT INTO mock.shop_state (marketplace_shop_id, confirmed, offered)
		VALUES ($1, jsonb_build_object($2::text, $3::jsonb), '{}'::jsonb)
		ON CONFLICT (marketplace_shop_id) DO UPDATE
			SET confirmed = mock.shop_state.confirmed || jsonb_build_object($2::text, $3::jsonb),
				updated_at = now()
	`, shopID, returnSN, entryJSON)
	return err
}

// upsertOfferedEntry atomically adds one offered entry to mock.shop_state.
// Dipanggil saat s.mu terkunci (dari dalam OfferTx via commit func).
func (r *Registry) upsertOfferedEntry(ctx context.Context, shopID, returnSN string, amount int64, idempotencyKey string) error {
	at := time.Now().Unix()
	entryJSON, _ := json.Marshal(offeredJSON{K: idempotencyKey, Amt: amount, At: at})
	_, err := r.pool.Exec(ctx, `
		INSERT INTO mock.shop_state (marketplace_shop_id, confirmed, offered)
		VALUES ($1, '{}'::jsonb, jsonb_build_object($2::text, $3::jsonb))
		ON CONFLICT (marketplace_shop_id) DO UPDATE
			SET offered = mock.shop_state.offered || jsonb_build_object($2::text, $3::jsonb),
				updated_at = now()
	`, shopID, returnSN, entryJSON)
	return err
}

// Confirm mengonfirmasi retur untuk toko.
// DB-first: upsert ke mock.shop_state, lalu perbarui memori.
// Kalau upsert gagal, memori tidak berubah.
func (r *Registry) Confirm(shopID, returnSN, idempotencyKey string) (bool, error) {
	r.mu.Lock()
	s := r.storeFor(shopID)
	r.mu.Unlock()

	var commit func() error
	if r.pool != nil && shopID != "" {
		commit = func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return r.upsertConfirmedEntry(ctx, shopID, returnSN, idempotencyKey)
		}
	}
	return s.ConfirmTx(returnSN, idempotencyKey, commit)
}

// Offer mencatat tawaran refund sebagian untuk toko.
// DB-first: upsert ke mock.shop_state, lalu perbarui memori.
// Kalau upsert gagal, memori tidak berubah.
func (r *Registry) Offer(shopID, returnSN string, amount int64, idempotencyKey string) (bool, error) {
	r.mu.Lock()
	s := r.storeFor(shopID)
	r.mu.Unlock()

	var commit func() error
	if r.pool != nil && shopID != "" {
		commit = func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return r.upsertOfferedEntry(ctx, shopID, returnSN, amount, idempotencyKey)
		}
	}
	return s.OfferTx(returnSN, amount, idempotencyKey, commit)
}
