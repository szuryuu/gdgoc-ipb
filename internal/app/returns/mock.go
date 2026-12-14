package returns

import (
	"context"
	"errors"
	"net/url"
	"strconv"

	"returjaga/internal/app/approval"
	"returjaga/internal/app/marketplace"
)

// MockClient memanggil marketplace tiruan (cmd/mock).
type MockClient struct {
	unimplemented
	writer
	mp *marketplace.Client
}

var _ Client = (*MockClient)(nil)

func NewMockClient(baseURL string, cr marketplace.Credentials, v approval.Verifier) *MockClient {
	return &MockClient{writer: writer{Verifier: v}, mp: marketplace.NewClient(baseURL, cr)}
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
	return &EvidenceBody{Body: f.Body, Size: f.Size}, nil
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
