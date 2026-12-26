// Package state menyimpan data retur dan pesanan marketplace tiruan di memori.
// Data dimuat dari seed saat start dengan waktu relatif terhadap "sekarang", jadi memulai ulang mock sama dengan reset demo.
//
// Nama field di bawah meniru Returns/Order API Shopee v2 dari ingatan, BELUM dicocokkan dengan dokumentasi resmi
// (lihat docs/MOCK_API.md untuk daftar yang masih tebakan).
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrAlreadyDone = errors.New("retur sudah selesai atau ditawarkan")

// ErrDeadlinePassed means the marketplace auto-accepted the return before the seller action.
var ErrDeadlinePassed = errors.New("batas waktu respons retur sudah lewat")

// ErrNoDispute: bukti banding hanya bisa diunggah setelah banding diajukan.
var ErrNoDispute = errors.New("banding belum diajukan")

type Item struct {
	Name      string `json:"name"`
	ItemPrice int64  `json:"item_price"`
	Amount    int    `json:"amount"`
}

type User struct {
	Username string `json:"username"`
}

// Evidence adalah satu berkas bukti pada get_return_detail. Name dipakai get_evidence_file;
// Type "image" (foto) atau "video".
type Evidence struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ReturnDetail menambah daftar bukti pembeli pada Return (get_return_detail).
type ReturnDetail struct {
	Return
	Evidence []Evidence `json:"evidence"`
}

// Return adalah satu entri get_return_list. Image berisi path relatif (/media/x.svg); api menambah alamat server.
type Return struct {
	ReturnSN     string   `json:"return_sn"`
	OrderSN      string   `json:"order_sn"`
	Reason       string   `json:"reason"`
	TextReason   string   `json:"text_reason"`
	Image        []string `json:"image"`
	RefundAmount int64    `json:"refund_amount"`
	Currency     string   `json:"currency"`
	CreateTime   int64    `json:"create_time"`
	UpdateTime   int64    `json:"update_time"`
	DueDate      int64    `json:"due_date"` // 0 = tidak ada tenggat respons
	Status       string   `json:"status"`
	User         User     `json:"user"`
	Item         []Item   `json:"item"`
	// DisputeResult kosong selama belum diputuskan; "won" atau "lost" setelah banding selesai
	// (hanya mock: dipakai casesync untuk outcome banding).
	DisputeResult string `json:"dispute_result,omitempty"`
}

type OrderItem struct {
	ItemName               string `json:"item_name"`
	ModelQuantityPurchased int    `json:"model_quantity_purchased"`
	ModelOriginalPrice     int64  `json:"model_original_price"`
}

type Order struct {
	OrderSN           string      `json:"order_sn"`
	OrderStatus       string      `json:"order_status"`
	CreateTime        int64       `json:"create_time"`
	ShipTime          int64       `json:"ship_time"`
	ActualShippingFee int64       `json:"actual_shipping_fee"`
	TotalAmount       int64       `json:"total_amount"`
	ItemList          []OrderItem `json:"item_list"`
}

// confirmedReturn adalah catatan konfirmasi retur (idempotency per return_sn).
type confirmedReturn struct {
	idempotencyKey string
	at             int64 // Unix timestamp
	auto           bool
}

// offeredReturn adalah catatan tawaran refund sebagian (idempotency per return_sn).
type offeredReturn struct {
	idempotencyKey string
	amount         int64
	at             int64
}

// askedReturn adalah satu pertanyaan G4 per retur.
type askedReturn struct {
	idempotencyKey string
	question       string
	at             int64
}

// disputedReturn adalah catatan banding (idempotency per return_sn).
type disputedReturn struct {
	idempotencyKey string
	reason         string
	at             int64
	result         string // "", "won", "lost"
	resultAt       int64
}

// ProofFile adalah satu berkas bukti yang diunggah lewat upload_proof.
type ProofFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Sha256 string `json:"sha256"`
}

// proofRecord adalah catatan unggahan bukti untuk satu retur.
type proofRecord struct {
	idempotencyKey string
	files          []ProofFile
	at             int64
}

type Store struct {
	mu                sync.Mutex
	returns           []Return
	orders            map[string]Order
	evidence          map[string][]Evidence
	confirmed         map[string]confirmedReturn // return_sn → record
	offered           map[string]offeredReturn   // return_sn → record
	asked             map[string]askedReturn     // return_sn → record
	disputed          map[string]disputedReturn  // return_sn → record
	proofs            map[string]proofRecord     // return_sn → record
	now               func() time.Time
	persistAutoAccept func(returnSN string, at int64) error
}

type seedCase struct {
	ReturnSN      string     `json:"return_sn"`
	OrderSN       string     `json:"order_sn"`
	Reason        string     `json:"reason"`
	TextReason    string     `json:"text_reason"`
	Status        string     `json:"status"`
	BuyerUsername string     `json:"buyer_username"`
	RefundAmount  int64      `json:"refund_amount"`
	Image         string     `json:"image"`
	Evidence      []Evidence `json:"evidence"`
	Item          struct {
		Name  string `json:"name"`
		Price int64  `json:"price"`
		Qty   int    `json:"qty"`
	} `json:"item"`
	CreatedMinAgo int  `json:"created_min_ago"`
	UpdatedMinAgo *int `json:"updated_min_ago"`
	DueInMin      int  `json:"due_in_min"`
	Order         struct {
		ShippingFee   int64 `json:"shipping_fee"`
		ShippedMinAgo int   `json:"shipped_min_ago"`
	} `json:"order"`
}

// Load membaca seed (seed/cases.json) dan menghitung semua waktu dari now.
func Load(data []byte, now time.Time) (*Store, error) {
	var seeds []seedCase
	if err := json.Unmarshal(data, &seeds); err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	at := func(min int) int64 { return now.Add(time.Duration(min) * time.Minute).Unix() }
	s := &Store{
		orders:    map[string]Order{},
		now:       func() time.Time { return now },
		evidence:  map[string][]Evidence{},
		confirmed: map[string]confirmedReturn{},
		offered:   map[string]offeredReturn{},
		asked:     map[string]askedReturn{},
		disputed:  map[string]disputedReturn{},
		proofs:    map[string]proofRecord{},
	}
	for _, c := range seeds {
		if c.ReturnSN == "" || c.OrderSN == "" || c.Status == "" {
			return nil, fmt.Errorf("seed: return_sn, order_sn, dan status wajib ada (%q)", c.ReturnSN)
		}
		created := at(-c.CreatedMinAgo)
		updated := created
		if c.UpdatedMinAgo != nil {
			updated = at(-*c.UpdatedMinAgo)
		}
		var due int64
		if c.DueInMin != 0 {
			due = at(c.DueInMin)
		}
		var img []string
		if c.Image != "" {
			img = []string{"/media/" + c.Image + ".svg"}
		}
		// Nama bukti dipakai sebagai nama berkas pada get_evidence_file: tidak boleh memuat jalur.
		for _, e := range c.Evidence {
			if e.Name == "" || e.Type == "" || strings.ContainsAny(e.Name, "/\\") || strings.HasPrefix(e.Name, ".") || strings.Contains(e.Name, "..") {
				return nil, fmt.Errorf("seed: bukti %q pada retur %s tidak sah", e.Name, c.ReturnSN)
			}
		}
		s.evidence[c.ReturnSN] = append([]Evidence{}, c.Evidence...)
		s.returns = append(s.returns, Return{
			ReturnSN: c.ReturnSN, OrderSN: c.OrderSN, Reason: c.Reason, TextReason: c.TextReason, Image: img,
			RefundAmount: c.RefundAmount, Currency: "IDR", CreateTime: created, UpdateTime: updated, DueDate: due,
			Status: c.Status, User: User{Username: c.BuyerUsername},
			Item: []Item{{Name: c.Item.Name, ItemPrice: c.Item.Price, Amount: c.Item.Qty}},
		})
		// Seeded in-progress appeals must behave like an appeal filed during the demo:
		// the developer outcome control may close them even though the seed has no API call history.
		if c.Status == "SELLER_DISPUTE" {
			s.disputed[c.ReturnSN] = disputedReturn{idempotencyKey: "seed-" + c.ReturnSN, reason: "banding contoh", at: updated}
		}
		s.orders[c.OrderSN] = Order{
			OrderSN: c.OrderSN, OrderStatus: "COMPLETED", CreateTime: at(-c.Order.ShippedMinAgo - 1440),
			ShipTime: at(-c.Order.ShippedMinAgo), ActualShippingFee: c.Order.ShippingFee,
			TotalAmount: c.Item.Price*int64(c.Item.Qty) + c.Order.ShippingFee,
			ItemList:    []OrderItem{{ItemName: c.Item.Name, ModelQuantityPurchased: c.Item.Qty, ModelOriginalPrice: c.Item.Price}},
		}
	}
	return s, nil
}

// ConfirmTx mencatat konfirmasi retur dengan urutan: commit → memori.
// commit dipanggil saat s.mu terkunci, sebelum memori diperbarui.
// Kalau commit gagal, memori tidak berubah dan error dikembalikan ke pemanggil.
// commit nil berarti tanpa persistensi (pakai langsung di tes).
// Panggilan pertama dengan idempotencyKey baru mengembalikan true;
// panggilan berikutnya dengan key yang sama mengembalikan false (idempotent).
// ErrAlreadyDone bila return_sn sudah ditawarkan atau dikonfirmasi dengan key berbeda.
func (s *Store) ConfirmTx(sn, idempotencyKey string, commit func() error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoAcceptOverdueLocked()
	if r, ok := s.confirmed[sn]; ok && r.auto {
		return false, ErrDeadlinePassed
	}
	if r, ok := s.confirmed[sn]; ok {
		if r.idempotencyKey == idempotencyKey {
			return false, nil // sudah dilakukan, idempotent
		}
		return false, ErrAlreadyDone // key berbeda = duplikat yang tidak sah
	}
	if _, ok := s.offered[sn]; ok {
		return false, ErrAlreadyDone // sudah ditawarkan
	}
	if commit != nil {
		if err := commit(); err != nil {
			return false, err // DB gagal → memori tidak berubah
		}
	}
	s.confirmed[sn] = confirmedReturn{idempotencyKey: idempotencyKey, at: s.nowUnix()}
	s.updateReturnStatus(sn, "ACCEPTED") // pemetaan ke appStatus 'done' di casesync.go
	return true, nil
}

// Confirm adalah ConfirmTx tanpa persistensi. Dipakai langsung di tes.
func (s *Store) Confirm(sn, idempotencyKey string) (bool, error) {
	return s.ConfirmTx(sn, idempotencyKey, nil)
}

// OfferTx mencatat tawaran refund sebagian dengan urutan: commit → memori.
// Lihat ConfirmTx untuk semantik commit.
func (s *Store) OfferTx(sn string, amount int64, idempotencyKey string, commit func() error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoAcceptOverdueLocked()
	if r, ok := s.confirmed[sn]; ok && r.auto {
		return false, ErrDeadlinePassed
	}
	if r, ok := s.offered[sn]; ok {
		if r.idempotencyKey == idempotencyKey {
			return false, nil // idempotent
		}
		return false, ErrAlreadyDone
	}
	if _, ok := s.confirmed[sn]; ok {
		return false, ErrAlreadyDone
	}
	if commit != nil {
		if err := commit(); err != nil {
			return false, err // DB gagal → memori tidak berubah
		}
	}
	s.offered[sn] = offeredReturn{idempotencyKey: idempotencyKey, amount: amount, at: s.nowUnix()}
	// Status REQUESTED dipertahankan: pembeli belum membalas tawaran.
	// Aplikasi sudah mengatur status 'waiting_buyer' di DB, dan sync REQUESTED menjaga statusnya.
	return true, nil
}

// Offer adalah OfferTx tanpa persistensi. Dipakai langsung di tes.
func (s *Store) Offer(sn string, amount int64, idempotencyKey string) (bool, error) {
	return s.OfferTx(sn, amount, idempotencyKey, nil)
}

// AskBuyerTx mencatat pertanyaan G4 sekali per retur.
func (s *Store) AskBuyerTx(sn, question, idempotencyKey string, commit func() error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.asked[sn]; ok {
		if a.idempotencyKey == idempotencyKey && a.question == question {
			return false, nil
		}
		return false, ErrAlreadyDone
	}
	if commit != nil {
		if err := commit(); err != nil {
			return false, err
		}
	}
	s.asked[sn] = askedReturn{idempotencyKey: idempotencyKey, question: question, at: s.nowUnix()}
	return true, nil
}

// AskBuyer adalah AskBuyerTx tanpa persistensi. Dipakai langsung di tes.
func (s *Store) AskBuyer(sn, question, idempotencyKey string) (bool, error) {
	return s.AskBuyerTx(sn, question, idempotencyKey, nil)
}

// DisputeTx mencatat banding dengan urutan: commit → memori (lihat ConfirmTx untuk semantik commit).
// Key yang sama = idempotent; key berbeda atau retur sudah diproses = ErrAlreadyDone.
func (s *Store) DisputeTx(sn, reason, idempotencyKey string, commit func() error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoAcceptOverdueLocked()
	if r, ok := s.confirmed[sn]; ok && r.auto {
		return false, ErrDeadlinePassed
	}
	if r, ok := s.disputed[sn]; ok {
		if r.idempotencyKey == idempotencyKey {
			return false, nil // idempotent
		}
		return false, ErrAlreadyDone
	}
	if _, ok := s.confirmed[sn]; ok {
		return false, ErrAlreadyDone
	}
	if _, ok := s.offered[sn]; ok {
		return false, ErrAlreadyDone
	}
	if commit != nil {
		if err := commit(); err != nil {
			return false, err // DB gagal → memori tidak berubah
		}
	}
	s.disputed[sn] = disputedReturn{idempotencyKey: idempotencyKey, reason: reason, at: s.nowUnix()}
	s.updateReturnStatus(sn, "SELLER_DISPUTE")
	return true, nil
}

// Dispute adalah DisputeTx tanpa persistensi. Dipakai langsung di tes.
func (s *Store) Dispute(sn, reason, idempotencyKey string) (bool, error) {
	return s.DisputeTx(sn, reason, idempotencyKey, nil)
}

// UploadProofTx mencatat berkas bukti banding; banding harus sudah diajukan (ErrNoDispute kalau belum).
func (s *Store) UploadProofTx(sn, idempotencyKey string, files []ProofFile, commit func() error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.proofs[sn]; ok && r.idempotencyKey == idempotencyKey {
		return false, nil // idempotent
	}
	if _, ok := s.disputed[sn]; !ok {
		return false, ErrNoDispute
	}
	if commit != nil {
		if err := commit(); err != nil {
			return false, err
		}
	}
	s.proofs[sn] = proofRecord{idempotencyKey: idempotencyKey, files: append([]ProofFile(nil), files...), at: s.nowUnix()}
	return true, nil
}

// UploadProof adalah UploadProofTx tanpa persistensi.
func (s *Store) UploadProof(sn, idempotencyKey string, files []ProofFile) (bool, error) {
	return s.UploadProofTx(sn, idempotencyKey, files, nil)
}

// SetDisputeResultTx menetapkan hasil banding (won/lost) dan menutup retur. Hasil pertama yang menang;
// panggilan berikutnya idempotent. ErrNoDispute bila banding tidak ada.
func (s *Store) SetDisputeResultTx(sn, result string, commit func() error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoAcceptOverdueLocked()
	d, ok := s.disputed[sn]
	if !ok {
		return false, ErrNoDispute
	}
	if d.result != "" {
		return false, nil // idempotent
	}
	if result != "won" && result != "lost" {
		return false, fmt.Errorf("hasil banding harus won atau lost")
	}
	if commit != nil {
		if err := commit(); err != nil {
			return false, err
		}
	}
	d.result, d.resultAt = result, s.nowUnix()
	s.disputed[sn] = d
	for i := range s.returns {
		if s.returns[i].ReturnSN == sn {
			s.returns[i].DisputeResult = result
			s.returns[i].UpdateTime = d.resultAt
			break
		}
	}
	s.updateReturnStatus(sn, "CLOSED")
	return true, nil
}

// SetDisputeResult adalah SetDisputeResultTx tanpa persistensi.
func (s *Store) SetDisputeResult(sn, result string) (bool, error) {
	return s.SetDisputeResultTx(sn, result, nil)
}

// Disputed mengembalikan catatan banding retur ini (nil bila belum ada).
func (s *Store) Disputed(sn string) *disputedReturn {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.disputed[sn]; ok {
		c := d
		return &c
	}
	return nil
}

// updateReturnStatus memperbarui status retur; harus dipanggil saat mu terkunci.
func (s *Store) updateReturnStatus(sn, status string) {
	for i := range s.returns {
		if s.returns[i].ReturnSN == sn {
			s.returns[i].Status = status
			s.returns[i].UpdateTime = s.nowUnix()
			break
		}
	}
}

func (s *Store) nowUnix() int64 {
	if s.now != nil {
		return s.now().Unix()
	}
	return time.Now().Unix()
}

// autoAcceptOverdueLocked makes marketplace state durable before reads or seller actions.
// Caller must hold s.mu.
func (s *Store) autoAcceptOverdueLocked() {
	now := s.nowUnix()
	for i := range s.returns {
		r := &s.returns[i]
		if r.Status != "REQUESTED" || r.DueDate == 0 || now < r.DueDate {
			continue
		}
		if _, ok := s.confirmed[r.ReturnSN]; ok {
			continue
		}
		if _, ok := s.offered[r.ReturnSN]; ok {
			continue
		}
		if _, ok := s.disputed[r.ReturnSN]; ok {
			continue
		}
		if s.persistAutoAccept != nil {
			if err := s.persistAutoAccept(r.ReturnSN, r.DueDate); err != nil {
				continue
			}
		}
		s.confirmed[r.ReturnSN] = confirmedReturn{idempotencyKey: "auto-" + r.ReturnSN, at: r.DueDate, auto: true}
		r.Status = "AUTO_ACCEPTED"
		r.UpdateTime = r.DueDate
	}
}

// Returns mengembalikan satu halaman (page 0-based) dan apakah masih ada halaman berikutnya.
func (s *Store) Returns(page, size int) (list []Return, more bool) {
	if s == nil || size <= 0 || page < 0 {
		return []Return{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoAcceptOverdueLocked()
	start := page * size
	if start >= len(s.returns) {
		return []Return{}, false
	}
	end := start + size
	if end > len(s.returns) {
		end = len(s.returns)
	}
	return append([]Return(nil), s.returns[start:end]...), end < len(s.returns)
}

// Orders mengembalikan satu halaman pesanan terkirim terbaru.
func (s *Store) Orders(page, size int) (list []Order, more bool) {
	if s == nil || size <= 0 || page < 0 {
		return []Order{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := make([]Order, 0, len(s.orders))
	for _, o := range s.orders {
		if o.ShipTime > 0 {
			all = append(all, o)
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].ShipTime != all[j].ShipTime {
			return all[i].ShipTime > all[j].ShipTime
		}
		return all[i].OrderSN < all[j].OrderSN
	})
	start := page * size
	if start >= len(all) {
		return []Order{}, false
	}
	end := start + size
	if end > len(all) {
		end = len(all)
	}
	return append([]Order(nil), all[start:end]...), end < len(all)
}

func (s *Store) Order(sn string) (Order, bool) {
	if s == nil {
		return Order{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[sn]
	return o, ok
}

// Detail mengembalikan detail retur bersama daftar bukti; retur tak dikenal menghasilkan false.
func (s *Store) Detail(sn string) (ReturnDetail, bool) {
	if s == nil {
		return ReturnDetail{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoAcceptOverdueLocked()
	for _, r := range s.returns {
		if r.ReturnSN == sn {
			return ReturnDetail{Return: r, Evidence: s.evidence[sn]}, true
		}
	}
	return ReturnDetail{}, false
}

// HasEvidence: nama berkas bukti hanya sah bila tercatat pada retur itu.
func (s *Store) HasEvidence(sn, name string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.evidence[sn] {
		if e.Name == name {
			return true
		}
	}
	return false
}

// RegisterDemo menambahkan satu retur dan pesanan yang dibuat lewat endpoint demo bertanda tangan.
// Berkasnya ditulis handler API; Store hanya menyimpan metadata yang boleh diambil marketplace.
func (s *Store) RegisterDemoTx(r Return, order Order, evidence []Evidence, commit func() error) error {
	if s == nil || r.ReturnSN == "" || r.OrderSN == "" || len(r.Item) != 1 || r.Item[0].Name == "" || r.Item[0].ItemPrice < 1 {
		return fmt.Errorf("retur demo tidak lengkap")
	}
	for _, e := range evidence {
		if e.Name == "" || (e.Type != "video" && e.Type != "image") || strings.ContainsAny(e.Name, "/\\") || strings.HasPrefix(e.Name, ".") || strings.Contains(e.Name, "..") {
			return fmt.Errorf("bukti demo %q tidak sah", e.Name)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, old := range s.returns {
		if old.ReturnSN == r.ReturnSN || old.OrderSN == r.OrderSN {
			return fmt.Errorf("nomor retur atau pesanan sudah ada")
		}
	}
	if commit != nil {
		if err := commit(); err != nil {
			return err
		}
	}
	s.returns = append(s.returns, r)
	s.orders[order.OrderSN] = order
	s.evidence[r.ReturnSN] = append([]Evidence(nil), evidence...)
	return nil
}

// RegisterDemo menambahkan data demo tanpa persistensi; dipakai oleh tes memory-only.
func (s *Store) RegisterDemo(r Return, order Order, evidence []Evidence) error {
	return s.RegisterDemoTx(r, order, evidence, nil)
}
