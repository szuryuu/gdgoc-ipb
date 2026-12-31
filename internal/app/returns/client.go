// Package returns adalah adapter ke Returns API marketplace.
// Ganti mock dengan marketplace asli cukup lewat MARKETPLACE_BASE_URL dan kredensial.
package returns

import (
	"context"
	"errors"
	"io"
	"net/http"

	"saksiretur/internal/app/approval"
)

var (
	ErrNotImplemented = errors.New("belum diimplementasikan")
	ErrNoVerifier     = errors.New("klien returns dibuat tanpa verifier persetujuan; panggilan tulis ditolak")
)

// Return meniru satu entri get_return_list. Nama field dari ingatan, belum dicocokkan dengan dokumentasi resmi
// (docs/MOCK_API.md). Nominal dalam rupiah; waktu dalam detik Unix; DueDate 0 berarti tidak ada tenggat respons.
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
	DueDate      int64    `json:"due_date"`
	Status       string   `json:"status"`
	User         struct {
		Username string `json:"username"`
	} `json:"user"`
	Item []Item `json:"item"`
	// DisputeResult kosong sampai marketplace menutup banding ("won" atau "lost", mock saja).
	DisputeResult string `json:"dispute_result"`
}

type Item struct {
	Name      string `json:"name"`
	ItemPrice int64  `json:"item_price"`
	Amount    int    `json:"amount"`
}

// EvidenceFile adalah satu berkas bukti dari get_return_detail. Name dipakai get_evidence_file;
// Type "image" (foto) atau "video".
type EvidenceFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ReturnDetail menambah daftar bukti pembeli pada Return.
type ReturnDetail struct {
	Return
	Evidence []EvidenceFile `json:"evidence"`
}

// ListParams: PageNo berbasis 0; PageSize 0 = bawaan server.
type ListParams struct {
	PageNo, PageSize int
}

type Tracking struct{}

// ProofFile adalah isi satu berkas yang diunggah ke upload_proof.
type ProofFile struct {
	Name string
	Data []byte
}

// Proof adalah daftar nama berkas yang disetujui (ikut payload_hash) dan isi berkas yang dikirim.
type Proof struct {
	Files   []string  // nama yang tercantum di persetujuan, mis. ["paket-bukti-….pdf", "2 potongan video packing"]
	Frames  []any     // daftar frame yang dikonfirmasi, sama persis dengan args yang disetujui
	PDFHash string    // sha256 isi PDF (kode persetujuan dikosongkan), sama dengan args yang disetujui
	File    ProofFile // isi PDF paket bukti; dikirim sebagai multipart
}

// EvidenceBody adalah isi satu berkas bukti dari marketplace. Size -1 bila marketplace tidak memberi
// Content-Length; pemanggil wajib menutup Body.
type EvidenceBody struct {
	Body       io.ReadCloser
	Size       int64
	StatusCode int
	Header     http.Header
}

// Client menyediakan tool returns.* untuk model agen (get_return_list, get_return_detail,
// confirm, offer, dispute, upload_proof, accept_offer).
//
// Method tulis (Confirm, Offer, Dispute, UploadProof, AcceptOffer) memverifikasi Grant ke tabel approvals lewat
// approval.Verifier SEBELUM apa pun dikirim: token tidak ada/salah, hash atau isi panggilan beda,
// kedaluwarsa, atau sudah dipakai berarti ditolak. Penolakan terjadi di sini, bukan di prompt.
type Client interface {
	GetReturnList(ctx context.Context, p ListParams) ([]Return, error)
	GetReturnDetail(ctx context.Context, returnSN string) (ReturnDetail, error)
	// GetEvidenceFile mengambil isi satu berkas bukti; pemanggil wajib menutup Body hasilnya.
	GetEvidenceFile(ctx context.Context, returnSN, name string) (*EvidenceBody, error)
	GetReverseTrackingInfo(ctx context.Context, returnSN string) (Tracking, error)

	Confirm(ctx context.Context, returnSN string, g approval.Grant) error                  // G1
	Offer(ctx context.Context, returnSN string, amount int64, g approval.Grant) error      // G1
	Dispute(ctx context.Context, returnSN, reason string, g approval.Grant) error          // G2
	UploadProof(ctx context.Context, returnSN string, proof Proof, g approval.Grant) error // G2
	AcceptOffer(ctx context.Context, returnSN string, g approval.Grant) error              // G3
}

// BuyerQuestioner mengirim satu pertanyaan G4 ke pembeli. Tidak semua marketplace sudah mendukungnya.
type BuyerQuestioner interface {
	AskBuyer(context.Context, string, string, string) error
}

// EvidenceRangeClient meneruskan Range dari endpoint media ke marketplace bila tersedia.
type EvidenceRangeClient interface {
	GetEvidenceFileRange(context.Context, string, string, string) (*EvidenceBody, error)
}

// DemoDisputer hanya ada di mock (DEMO_MODE): menetapkan hasil banding untuk demo.
type DemoDisputer interface {
	SetDisputeResult(ctx context.Context, returnSN, result string) error
}

// unimplemented menyediakan method baca yang belum diisi implementasi yang menyematnya.
type unimplemented struct{}

func (unimplemented) GetReturnList(context.Context, ListParams) ([]Return, error) {
	return nil, ErrNotImplemented
}
func (unimplemented) GetReturnDetail(context.Context, string) (ReturnDetail, error) {
	return ReturnDetail{}, ErrNotImplemented
}
func (unimplemented) GetEvidenceFile(context.Context, string, string) (*EvidenceBody, error) {
	return nil, ErrNotImplemented
}
func (unimplemented) GetReverseTrackingInfo(context.Context, string) (Tracking, error) {
	return Tracking{}, ErrNotImplemented
}

// writer menyediakan method tulis: verifikasi persetujuan dulu, lalu (belum ada) panggilan ke marketplace.
// Token yang lolos verifikasi sudah ditandai terpakai; selama panggilannya belum ada, hasilnya ErrNotImplemented.
type writer struct{ Verifier approval.Verifier }

func (w writer) authorize(ctx context.Context, g approval.Grant, endpoint string, args map[string]any) error {
	if w.Verifier == nil {
		return ErrNoVerifier
	}
	return w.Verifier.Consume(ctx, g, approval.Call{Endpoint: endpoint, Args: args})
}

func (w writer) Confirm(ctx context.Context, sn string, g approval.Grant) error {
	if err := w.authorize(ctx, g, "returns.confirm", map[string]any{"return_sn": sn}); err != nil {
		return err
	}
	return ErrNotImplemented
}

func (w writer) Offer(ctx context.Context, sn string, amount int64, g approval.Grant) error {
	if err := w.authorize(ctx, g, "returns.offer", map[string]any{"return_sn": sn, "amount": amount}); err != nil {
		return err
	}
	return ErrNotImplemented
}

func (w writer) Dispute(ctx context.Context, sn, reason string, g approval.Grant) error {
	if err := w.authorize(ctx, g, "returns.dispute", map[string]any{"return_sn": sn, "reason": reason}); err != nil {
		return err
	}
	return ErrNotImplemented
}

func (w writer) UploadProof(ctx context.Context, sn string, p Proof, g approval.Grant) error {
	files := p.Files
	if files == nil {
		files = []string{}
	}
	if err := w.authorize(ctx, g, "returns.upload_proof", map[string]any{"return_sn": sn, "files": files, "frames": p.Frames, "pdf_sha256": p.PDFHash}); err != nil {
		return err
	}
	return ErrNotImplemented
}

func (w writer) AcceptOffer(ctx context.Context, sn string, g approval.Grant) error {
	if err := w.authorize(ctx, g, "returns.accept_offer", map[string]any{"return_sn": sn}); err != nil {
		return err
	}
	return ErrNotImplemented
}
