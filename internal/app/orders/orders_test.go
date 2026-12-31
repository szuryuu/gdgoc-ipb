package orders_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/orders"
	"saksiretur/internal/mock/api"
	"saksiretur/internal/mock/state"
	"saksiretur/seed"
)

func TestMockClientGetOrderDetail(t *testing.T) {
	data, _ := seed.FS.ReadFile("cases.json")
	st, err := state.Load(data, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.New(api.Config{PartnerID: "1", PartnerKey: "k", Store: st}))
	defer srv.Close()
	ctx := context.Background()

	c := orders.NewMockClient(srv.URL, marketplace.Credentials{PartnerID: "1", PartnerKey: "k", ShopID: "2"})
	o, err := c.GetOrderDetail(ctx, "261209HC4P7R1D")
	if err != nil {
		t.Fatal(err)
	}
	if o.OrderSN != "261209HC4P7R1D" || o.ActualShippingFee != 11000 || o.TotalAmount != 100000 || len(o.ItemList) != 1 ||
		o.ItemList[0].ItemName != "Botol minum 1 L + tutup" || o.ShipTime == 0 {
		t.Errorf("pesanan salah: %+v", o)
	}

	if _, err := c.GetOrderDetail(ctx, "TIDAK-ADA"); !errors.Is(err, orders.ErrNotFound) {
		t.Errorf("pesanan tak dikenal: %v, want ErrNotFound", err)
	}
	list, err := c.ListOrders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 8 || list[0].OrderSN != "261210GL8Q1N4S" {
		t.Fatalf("daftar pesanan: len=%d first=%+v", len(list), list)
	}

	bad := orders.NewMockClient(srv.URL, marketplace.Credentials{PartnerID: "1", PartnerKey: "salah"})
	var me *marketplace.Error
	if _, err := bad.GetOrderDetail(ctx, "261209HC4P7R1D"); !errors.As(err, &me) || me.Status != 403 {
		t.Errorf("kunci salah: %v, want *marketplace.Error 403", err)
	}
}
