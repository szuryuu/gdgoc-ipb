package returns

import (
	"context"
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
