// Package orders adalah adapter ke Order API marketplace (tool orders.get_order_detail, PRD §9.2).
// Hanya membaca, jadi tidak butuh persetujuan.
package orders

import (
	"context"
	"errors"
	"net/url"

	"returjaga/internal/app/marketplace"
)

var ErrNotFound = errors.New("pesanan tidak ditemukan")

// Order meniru satu entri get_order_detail. Nama field dari ingatan, belum dicocokkan dengan dokumentasi resmi.
// Nominal dalam rupiah; waktu dalam detik Unix.
type Order struct {
	OrderSN           string `json:"order_sn"`
	OrderStatus       string `json:"order_status"`
	CreateTime        int64  `json:"create_time"`
	ShipTime          int64  `json:"ship_time"`
	ActualShippingFee int64  `json:"actual_shipping_fee"`
	TotalAmount       int64  `json:"total_amount"`
	ItemList          []struct {
		ItemName               string `json:"item_name"`
		ModelQuantityPurchased int    `json:"model_quantity_purchased"`
		ModelOriginalPrice     int64  `json:"model_original_price"`
	} `json:"item_list"`
}

type Client interface {
	GetOrderDetail(ctx context.Context, orderSN string) (Order, error)
}

// MockClient memanggil marketplace tiruan (cmd/mock).
type MockClient struct{ mp *marketplace.Client }

var _ Client = (*MockClient)(nil)

func NewMockClient(baseURL string, cr marketplace.Credentials) *MockClient {
	return &MockClient{mp: marketplace.NewClient(baseURL, cr)}
}

func (c *MockClient) GetOrderDetail(ctx context.Context, orderSN string) (Order, error) {
	var out struct {
		OrderList []Order `json:"order_list"`
	}
	if err := c.mp.Get(ctx, "/api/v2/order/get_order_detail", url.Values{"order_sn_list": {orderSN}}, &out); err != nil {
		return Order{}, err
	}
	for _, o := range out.OrderList {
		if o.OrderSN == orderSN {
			return o, nil
		}
	}
	return Order{}, ErrNotFound
}
