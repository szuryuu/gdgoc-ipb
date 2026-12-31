package returns

import (
	"saksiretur/internal/app/approval"
	"saksiretur/internal/app/marketplace"
)

// ShopeeClient akan memakai paket marketplace dan model data yang sama dengan MockClient.
// Untuk sementara semua method mengembalikan ErrNotImplemented (method tulis tetap memverifikasi persetujuan dulu).
type ShopeeClient struct {
	unimplemented
	writer
	BaseURL string
	Creds   marketplace.Credentials
}

var _ Client = ShopeeClient{}

func NewShopeeClient(baseURL string, cr marketplace.Credentials, v approval.Verifier) ShopeeClient {
	return ShopeeClient{writer: writer{Verifier: v}, BaseURL: baseURL, Creds: cr}
}
