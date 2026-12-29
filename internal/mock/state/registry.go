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
	K    string `json:"k"`
	At   int64  `json:"at"`
	Auto bool   `json:"auto,omitempty"`
}

// offeredJSON adalah bentuk JSON catatan tawaran di mock.shop_state.
type offeredJSON struct {
	K   string `json:"k"`
	Amt int64  `json:"amt"`
	At  int64  `json:"at"`
}

type askedJSON struct {
	K  string `json:"k"`
	Q  string `json:"q"`
	At int64  `json:"at"`
}

// disputedJSON adalah bentuk JSON catatan banding di mock.shop_state.
type disputedJSON struct {
	K        string `json:"k"`
	Reason   string `json:"reason"`
	At       int64  `json:"at"`
	Result   string `json:"result,omitempty"`
	ResultAt int64  `json:"result_at,omitempty"`
}

// proofsJSON adalah bentuk JSON catatan berkas bukti di mock.shop_state.
type proofsJSON struct {
	K     string      `json:"k"`
	Files []ProofFile `json:"files"`
	At    int64       `json:"at"`
}

type demoJSON struct {
	Return   Return     `json:"return"`
	Order    Order      `json:"order"`
	Evidence []Evidence `json:"evidence"`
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
		r.configureStore(shopID, s)
		return s
	}
	s, err := Load(r.seed, r.now())
	if err != nil {
		// fallback: store kosong tetap punya semua map supaya method tulis tidak nil-panic.
		s = &Store{
			orders:    map[string]Order{},
			evidence:  map[string][]Evidence{},
			confirmed: map[string]confirmedReturn{},
			offered:   map[string]offeredReturn{},
			asked:     map[string]askedReturn{},
			disputed:  map[string]disputedReturn{},
			proofs:    map[string]proofRecord{},
		}
	}
	if r.pool != nil && shopID != "" {
		r.loadFromDB(shopID, s)
	}
	r.configureStore(shopID, s)
	r.stores[shopID] = s
	return s
}

func (r *Registry) configureStore(shopID string, s *Store) {
	if s == nil {
		return
	}
	s.now = r.now
	if r.pool == nil || shopID == "" {
		s.persistAutoAccept = nil
		return
	}
	s.persistAutoAccept = func(returnSN string, at int64) error {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return r.upsertAutoAcceptedEntry(ctx, shopID, returnSN, at)
	}
}

// loadFromDB memuat state confirmed/offered dari mock.shop_state ke store s.
func (r *Registry) loadFromDB(shopID string, s *Store) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var confRaw, offRaw, askRaw, disRaw, prfRaw, demoRaw []byte
	err := r.pool.QueryRow(ctx,
		`SELECT confirmed, offered, buyer_questions, disputes, proofs, demo_returns FROM mock.shop_state WHERE marketplace_shop_id = $1`,
		shopID,
	).Scan(&confRaw, &offRaw, &askRaw, &disRaw, &prfRaw, &demoRaw)
	if err != nil {
		return // belum ada data tersimpan; tidak apa-apa
	}

	var conf map[string]confirmedJSON
	var off map[string]offeredJSON
	var asks map[string]askedJSON
	var dis map[string]disputedJSON
	var prf map[string]proofsJSON
	var demos map[string]demoJSON
	_ = json.Unmarshal(confRaw, &conf)
	_ = json.Unmarshal(offRaw, &off)
	_ = json.Unmarshal(askRaw, &asks)
	_ = json.Unmarshal(disRaw, &dis)
	_ = json.Unmarshal(prfRaw, &prf)
	_ = json.Unmarshal(demoRaw, &demos)

	s.mu.Lock()
	defer s.mu.Unlock()
	for sn, d := range demos {
		if d.Return.ReturnSN == "" || d.Return.ReturnSN != sn || d.Order.OrderSN == "" {
			continue
		}
		s.returns = append(s.returns, d.Return)
		s.orders[d.Order.OrderSN] = d.Order
		s.evidence[sn] = append([]Evidence(nil), d.Evidence...)
	}
	for sn, c := range conf {
		s.confirmed[sn] = confirmedReturn{idempotencyKey: c.K, at: c.At, auto: c.Auto}
		if c.Auto {
			s.updateReturnStatus(sn, "AUTO_ACCEPTED")
		} else {
			s.updateReturnStatus(sn, "ACCEPTED")
		}
	}
	for sn, o := range off {
		s.offered[sn] = offeredReturn{idempotencyKey: o.K, amount: o.Amt, at: o.At}
	}
	for sn, a := range asks {
		s.asked[sn] = askedReturn{idempotencyKey: a.K, question: a.Q, at: a.At}
	}
	for sn, d := range dis {
		s.disputed[sn] = disputedReturn{idempotencyKey: d.K, reason: d.Reason, at: d.At, result: d.Result, resultAt: d.ResultAt}
		if d.Result == "" {
			s.updateReturnStatus(sn, "SELLER_DISPUTE")
		} else {
			for i := range s.returns {
				if s.returns[i].ReturnSN == sn {
					s.returns[i].DisputeResult = d.Result
					if d.ResultAt > 0 {
						s.returns[i].UpdateTime = d.ResultAt
					}
					break
				}
			}
			s.updateReturnStatus(sn, "CLOSED")
		}
	}
	for sn, p := range prf {
		s.proofs[sn] = proofRecord{idempotencyKey: p.K, files: p.Files, at: p.At}
	}
}

// upsertConfirmedEntry atomically adds one confirmed entry to mock.shop_state.
// Dipanggil saat s.mu terkunci (dari dalam ConfirmTx via commit func).
func (r *Registry) upsertConfirmedEntry(ctx context.Context, shopID, returnSN, idempotencyKey string) error {
	at := r.now().Unix()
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

func (r *Registry) upsertAutoAcceptedEntry(ctx context.Context, shopID, returnSN string, at int64) error {
	entryJSON, _ := json.Marshal(confirmedJSON{K: "auto-" + returnSN, At: at, Auto: true})
	_, err := r.pool.Exec(ctx, `
		INSERT INTO mock.shop_state (marketplace_shop_id, confirmed, offered)
		VALUES ($1, jsonb_build_object($2::text, $3::jsonb), '{}'::jsonb)
		ON CONFLICT (marketplace_shop_id) DO UPDATE
			SET confirmed = mock.shop_state.confirmed || jsonb_build_object($2::text, $3::jsonb),
				updated_at = now()
	`, shopID, returnSN, entryJSON)
	return err
}

// upsertDisputedEntry atomically adds one disputed entry to mock.shop_state.
func (r *Registry) upsertDisputedEntry(ctx context.Context, shopID, returnSN string, d disputedJSON) error {
	entryJSON, _ := json.Marshal(d)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO mock.shop_state (marketplace_shop_id, confirmed, offered, disputes, proofs)
		VALUES ($1, '{}'::jsonb, '{}'::jsonb, jsonb_build_object($2::text, $3::jsonb), '{}'::jsonb)
		ON CONFLICT (marketplace_shop_id) DO UPDATE
			SET disputes = mock.shop_state.disputes || jsonb_build_object($2::text, $3::jsonb),
				updated_at = now()
	`, shopID, returnSN, entryJSON)
	return err
}

// upsertProofsEntry atomically sets the proofs record for one return in mock.shop_state.
func (r *Registry) upsertProofsEntry(ctx context.Context, shopID, returnSN string, p proofsJSON) error {
	entryJSON, _ := json.Marshal(p)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO mock.shop_state (marketplace_shop_id, confirmed, offered, disputes, proofs)
		VALUES ($1, '{}'::jsonb, '{}'::jsonb, '{}'::jsonb, jsonb_build_object($2::text, $3::jsonb))
		ON CONFLICT (marketplace_shop_id) DO UPDATE
			SET proofs = mock.shop_state.proofs || jsonb_build_object($2::text, $3::jsonb),
				updated_at = now()
	`, shopID, returnSN, entryJSON)
	return err
}

func (r *Registry) upsertAskedEntry(ctx context.Context, shopID, returnSN, question, idempotencyKey string) error {
	at := r.now().Unix()
	entryJSON, _ := json.Marshal(askedJSON{K: idempotencyKey, Q: question, At: at})
	_, err := r.pool.Exec(ctx, `
		INSERT INTO mock.shop_state (marketplace_shop_id, confirmed, offered, buyer_questions)
		VALUES ($1, '{}'::jsonb, '{}'::jsonb, jsonb_build_object($2::text, $3::jsonb))
		ON CONFLICT (marketplace_shop_id) DO UPDATE
			SET buyer_questions = mock.shop_state.buyer_questions || jsonb_build_object($2::text, $3::jsonb),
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

// RegisterDemo mendaftarkan retur demo dan menyimpan metadata bukti ke DB sebelum memori berubah.
func (r *Registry) RegisterDemo(shopID string, ret Return, order Order, evidence []Evidence) error {
	// Registration and every API read use the same public per-shop resolver.
	s := r.StoreFor(shopID)

	var commit func() error
	if r.pool != nil && shopID != "" {
		commit = func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return r.upsertDemoEntry(ctx, shopID, ret, order, evidence)
		}
	}
	return s.RegisterDemoTx(ret, order, evidence, commit)
}

func (r *Registry) upsertDemoEntry(ctx context.Context, shopID string, ret Return, order Order, evidence []Evidence) error {
	entryJSON, _ := json.Marshal(demoJSON{Return: ret, Order: order, Evidence: evidence})
	_, err := r.pool.Exec(ctx, `
		INSERT INTO mock.shop_state (marketplace_shop_id, demo_returns)
		VALUES ($1, jsonb_build_object($2::text, $3::jsonb))
		ON CONFLICT (marketplace_shop_id) DO UPDATE
			SET demo_returns = mock.shop_state.demo_returns || jsonb_build_object($2::text, $3::jsonb),
				updated_at = now()
	`, shopID, ret.ReturnSN, entryJSON)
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

// AskBuyer mencatat pertanyaan G4 untuk toko (DB-first seperti Confirm).
func (r *Registry) AskBuyer(shopID, returnSN, question, idempotencyKey string) (bool, error) {
	r.mu.Lock()
	s := r.storeFor(shopID)
	r.mu.Unlock()

	var commit func() error
	if r.pool != nil && shopID != "" {
		commit = func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return r.upsertAskedEntry(ctx, shopID, returnSN, question, idempotencyKey)
		}
	}
	return s.AskBuyerTx(returnSN, question, idempotencyKey, commit)
}

// Dispute mencatat banding untuk toko (DB-first seperti Confirm).
func (r *Registry) Dispute(shopID, returnSN, reason, idempotencyKey string) (bool, error) {
	r.mu.Lock()
	s := r.storeFor(shopID)
	r.mu.Unlock()

	var commit func() error
	if r.pool != nil && shopID != "" {
		commit = func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return r.upsertDisputedEntry(ctx, shopID, returnSN, disputedJSON{K: idempotencyKey, Reason: reason, At: time.Now().Unix()})
		}
	}
	return s.DisputeTx(returnSN, reason, idempotencyKey, commit)
}

// UploadProof mencatat berkas bukti banding untuk toko (DB-first seperti Confirm).
func (r *Registry) UploadProof(shopID, returnSN, idempotencyKey string, files []ProofFile) (bool, error) {
	r.mu.Lock()
	s := r.storeFor(shopID)
	r.mu.Unlock()

	var commit func() error
	if r.pool != nil && shopID != "" {
		commit = func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return r.upsertProofsEntry(ctx, shopID, returnSN, proofsJSON{K: idempotencyKey, Files: files, At: time.Now().Unix()})
		}
	}
	return s.UploadProofTx(returnSN, idempotencyKey, files, commit)
}

// SetDisputeResult menetapkan hasil banding untuk toko (DB-first seperti Confirm).
func (r *Registry) SetDisputeResult(shopID, returnSN, result string) (bool, error) {
	r.mu.Lock()
	s := r.storeFor(shopID)
	r.mu.Unlock()

	var commit func() error
	if r.pool != nil && shopID != "" {
		// Catatan banding dibaca sebelum transaksi (idempotency key dan alasan dipertahankan di DB).
		d := s.Disputed(returnSN)
		if d == nil {
			return false, ErrNoDispute
		}
		commit = func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return r.upsertDisputedEntry(ctx, shopID, returnSN, disputedJSON{K: d.idempotencyKey, Reason: d.reason, At: d.at, Result: result, ResultAt: time.Now().Unix()})
		}
	}
	return s.SetDisputeResultTx(returnSN, result, commit)
}
