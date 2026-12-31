package returns

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/marketplace"
)

// MockClient memanggil marketplace tiruan (cmd/mock).
type MockClient struct {
	unimplemented
	writer
	mp *marketplace.Client
}

var _ Client = (*MockClient)(nil)

// DemoFile is a validated local upload forwarded to the signed mock-only demo endpoint.
type DemoFile struct {
	Name string
	Data []byte
}

// DemoReturn holds the minimal marketplace facts used to create a synthetic buyer return.
type DemoReturn struct {
	ItemName, OrderSN, Reason, Complaint string
	Price                                int64
	BuyerVideo                           DemoFile
	PackingVideo                         *DemoFile
	BuyerPhotos                          []DemoFile
}

// DemoCreator is intentionally separate from Client: real marketplace clients never expose it.
type DemoCreator interface {
	CreateDemoReturn(context.Context, DemoReturn) (string, error)
}

func NewMockClient(baseURL string, cr marketplace.Credentials, v approval.Verifier) *MockClient {
	return &MockClient{writer: writer{Verifier: v}, mp: marketplace.NewClient(baseURL, cr)}
}

// CreateDemoReturn calls the mock's DEMO_MODE-only signed endpoint. The app then synchronizes
// the new return through the ordinary read API; it never writes a case row directly.
func (c *MockClient) CreateDemoReturn(ctx context.Context, in DemoReturn) (string, error) {
	files := []marketplace.MultipartFile{{Field: "buyer_video", Name: in.BuyerVideo.Name, Data: in.BuyerVideo.Data}}
	if in.PackingVideo != nil {
		files = append(files, marketplace.MultipartFile{Field: "packing_video", Name: in.PackingVideo.Name, Data: in.PackingVideo.Data})
	}
	for _, photo := range in.BuyerPhotos {
		files = append(files, marketplace.MultipartFile{Field: "buyer_photos", Name: photo.Name, Data: photo.Data})
	}
	var out struct {
		ReturnSN string `json:"return_sn"`
	}
	err := c.mp.PostMultipart(ctx, "/api/v2/demo/create_return", nil, map[string]string{
		"item_name": in.ItemName, "order_sn": in.OrderSN, "reason": in.Reason,
		"complaint": in.Complaint, "price": strconv.FormatInt(in.Price, 10),
	}, files, &out)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out.ReturnSN) == "" {
		return "", errors.New("mock tidak mengembalikan nomor retur")
	}
	return out.ReturnSN, nil
}

func (c *MockClient) GetReturnList(ctx context.Context, p ListParams) ([]Return, error) {
	q := url.Values{"page_no": {strconv.Itoa(p.PageNo)}}
	if p.PageSize > 0 {
		q.Set("page_size", strconv.Itoa(p.PageSize))
	}
	var out struct {
		More   bool     `json:"more"`
		Return []Return `json:"return"`
	}
	if err := c.mp.Get(ctx, "/api/v2/returns/get_return_list", q, &out); err != nil {
		return nil, err
	}
	if out.Return == nil {
		out.Return = []Return{}
	}
	return out.Return, nil
}

func (c *MockClient) GetReturnDetail(ctx context.Context, returnSN string) (ReturnDetail, error) {
	var out ReturnDetail
	if err := c.mp.Get(ctx, "/api/v2/returns/get_return_detail", url.Values{"return_sn": {returnSN}}, &out); err != nil {
		return ReturnDetail{}, err
	}
	if out.Evidence == nil {
		out.Evidence = []EvidenceFile{}
	}
	return out, nil
}

func (c *MockClient) GetEvidenceFile(ctx context.Context, returnSN, name string) (*EvidenceBody, error) {
	f, err := c.mp.GetFile(ctx, "/api/v2/returns/get_evidence_file", url.Values{"return_sn": {returnSN}, "name": {name}})
	if err != nil {
		return nil, err
	}
	return &EvidenceBody{Body: f.Body, Size: f.Size, StatusCode: f.StatusCode, Header: f.Header}, nil
}

func (c *MockClient) GetEvidenceFileRange(ctx context.Context, returnSN, name, rangeHeader string) (*EvidenceBody, error) {
	f, err := c.mp.GetFileRange(ctx, "/api/v2/returns/get_evidence_file", url.Values{"return_sn": {returnSN}, "name": {name}}, rangeHeader)
	if err != nil {
		return nil, err
	}
	return &EvidenceBody{Body: f.Body, Size: f.Size, StatusCode: f.StatusCode, Header: f.Header}, nil
}

// Confirm memanggil marketplace tiruan confirm setelah memverifikasi grant.
func (c *MockClient) Confirm(ctx context.Context, sn string, g approval.Grant) error {
	if err := c.writer.authorize(ctx, g, "returns.confirm", map[string]any{"return_sn": sn}); err != nil {
		return err
	}
	err := c.mp.Post(ctx, "/api/v2/returns/confirm", nil, map[string]any{
		"return_sn":       sn,
		"idempotency_key": g.ApprovalID,
	}, nil)
	if isAlreadyDone(err) {
		return nil // idempotent: mock sudah mencatat
	}
	return err
}

// Offer memanggil marketplace tiruan offer setelah memverifikasi grant.
func (c *MockClient) Offer(ctx context.Context, sn string, amount int64, g approval.Grant) error {
	if err := c.writer.authorize(ctx, g, "returns.offer", map[string]any{"return_sn": sn, "amount": amount}); err != nil {
		return err
	}
	err := c.mp.Post(ctx, "/api/v2/returns/offer", nil, map[string]any{
		"return_sn":       sn,
		"amount":          amount,
		"idempotency_key": g.ApprovalID,
	}, nil)
	if isAlreadyDone(err) {
		return nil
	}
	return err
}

// isAlreadyDone: mock mengembalikan 409 already_done kalau retur sudah dikonfirmasi/ditawarkan
// dengan key berbeda (bug di klien). Idempotency key yang sama menghasilkan 200 (sudah ditangani di atas).
func isAlreadyDone(err error) bool {
	var me *marketplace.Error
	return errors.As(err, &me) && me.Code == "already_done"
}

// AskBuyer mengirim pertanyaan G4 ke marketplace tiruan. Endpoint ini bukan aksi approval marketplace.
func (c *MockClient) AskBuyer(ctx context.Context, appShopID, sn, question string) error {
	return c.mp.Post(ctx, "/api/v2/returns/ask", nil, map[string]any{
		"shop_id": appShopID, "return_sn": sn, "question": question, "idempotency_key": "g4-" + sn,
	}, nil)
}

// Dispute mengajukan banding ke marketplace tiruan setelah memverifikasi grant.
func (c *MockClient) Dispute(ctx context.Context, sn, reason string, g approval.Grant) error {
	if err := c.writer.authorize(ctx, g, "returns.dispute", map[string]any{"return_sn": sn, "reason": reason}); err != nil {
		return err
	}
	err := c.mp.Post(ctx, "/api/v2/returns/dispute", nil, map[string]any{
		"return_sn":       sn,
		"reason":          reason,
		"idempotency_key": g.ApprovalID,
	}, nil)
	if isAlreadyDone(err) {
		return nil // idempotent: mock sudah mencatat
	}
	return err
}

// UploadProof mengunggah PDF paket bukti ke marketplace tiruan setelah memverifikasi grant.
func (c *MockClient) UploadProof(ctx context.Context, sn string, p Proof, g approval.Grant) error {
	files := p.Files
	if files == nil {
		files = []string{}
	}
	if err := c.writer.authorize(ctx, g, "returns.upload_proof", map[string]any{"return_sn": sn, "files": files, "frames": p.Frames, "pdf_sha256": p.PDFHash}); err != nil {
		return err
	}
	err := c.mp.PostMultipart(ctx, "/api/v2/returns/upload_proof", nil, map[string]string{
		"return_sn": sn, "idempotency_key": g.ApprovalID,
	}, []marketplace.MultipartFile{{Field: "proof_files", Name: p.File.Name, Data: p.File.Data}}, nil)
	if isAlreadyDone(err) {
		return nil // idempotent
	}
	return err
}

// SetDisputeResult menetapkan hasil banding (won/lost) di mock untuk keperluan demo.
func (c *MockClient) SetDisputeResult(ctx context.Context, returnSN, result string) error {
	return c.mp.Post(ctx, "/api/v2/demo/set_dispute_result", nil, map[string]any{
		"return_sn": returnSN, "result": result,
	}, nil)
}

var _ DemoDisputer = (*MockClient)(nil)
