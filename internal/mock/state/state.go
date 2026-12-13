// Package state menyimpan data retur dan pesanan marketplace tiruan di memori.
// Data dimuat dari seed saat start dengan waktu relatif terhadap "sekarang", jadi memulai ulang mock sama dengan reset demo.
//
// Nama field di bawah meniru Returns/Order API Shopee v2 dari ingatan, BELUM dicocokkan dengan dokumentasi resmi
// (lihat docs/MOCK_API.md untuk daftar yang masih tebakan).
package state

import (
	"encoding/json"
	"fmt"
	"time"
)

type Item struct {
	Name      string `json:"name"`
	ItemPrice int64  `json:"item_price"`
	Amount    int    `json:"amount"`
}

type User struct {
	Username string `json:"username"`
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

type Store struct {
	returns []Return
	orders  map[string]Order
}

type seedCase struct {
	ReturnSN      string `json:"return_sn"`
	OrderSN       string `json:"order_sn"`
	Reason        string `json:"reason"`
	TextReason    string `json:"text_reason"`
	Status        string `json:"status"`
	BuyerUsername string `json:"buyer_username"`
	RefundAmount  int64  `json:"refund_amount"`
	Image         string `json:"image"`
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
	s := &Store{orders: map[string]Order{}}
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
		s.returns = append(s.returns, Return{
			ReturnSN: c.ReturnSN, OrderSN: c.OrderSN, Reason: c.Reason, TextReason: c.TextReason, Image: img,
			RefundAmount: c.RefundAmount, Currency: "IDR", CreateTime: created, UpdateTime: updated, DueDate: due,
			Status: c.Status, User: User{Username: c.BuyerUsername},
			Item: []Item{{Name: c.Item.Name, ItemPrice: c.Item.Price, Amount: c.Item.Qty}},
		})
		s.orders[c.OrderSN] = Order{
			OrderSN: c.OrderSN, OrderStatus: "COMPLETED", CreateTime: at(-c.Order.ShippedMinAgo - 1440),
			ShipTime: at(-c.Order.ShippedMinAgo), ActualShippingFee: c.Order.ShippingFee,
			TotalAmount: c.Item.Price*int64(c.Item.Qty) + c.Order.ShippingFee,
			ItemList:    []OrderItem{{ItemName: c.Item.Name, ModelQuantityPurchased: c.Item.Qty, ModelOriginalPrice: c.Item.Price}},
		}
	}
	return s, nil
}

// Returns mengembalikan satu halaman (page 0-based) dan apakah masih ada halaman berikutnya.
func (s *Store) Returns(page, size int) (list []Return, more bool) {
	if s == nil || size <= 0 || page < 0 {
		return []Return{}, false
	}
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

func (s *Store) Order(sn string) (Order, bool) {
	if s == nil {
		return Order{}, false
	}
	o, ok := s.orders[sn]
	return o, ok
}
