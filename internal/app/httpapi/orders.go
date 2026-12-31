package httpapi

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/marketplace"
	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/store"
)

type orderPickerItem struct {
	OrderSN      string  `json:"order_sn"`
	ItemName     string  `json:"item_name"`
	ShipTime     string  `json:"ship_time"`
	HasPacking   bool    `json:"has_packing"`
	CaseID       *string `json:"case_id"`
	DecisionSent bool    `json:"decision_sent"`
}

func (s *server) listOrders(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			writeInvalid(w, "limit", "Batas pesanan harus antara 1 dan 100.")
			return
		}
	}

	storeQueries := store.New(s.Pool)
	shop, err := storeQueries.GetShop(r.Context(), sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca toko untuk daftar pesanan", err)
		return
	}
	if !shop.Connected || !shop.MarketplaceShopID.Valid || s.OrdersFor == nil {
		writeError(w, http.StatusForbidden, "shop_not_connected", "Tokomu belum terhubung.", false)
		return
	}

	// Sinkron awal mengisi metadata kasus untuk halaman unggah; pencarian berikutnya cukup membaca DB.
	if q == "" && s.ReturnsFor != nil {
		if syncErr := s.syncer.SyncIfStale(r.Context(), sess.Shop.ID, queueSyncInterval); syncErr != nil && !errors.Is(syncErr, context.Canceled) {
			s.Log.Warn("sinkron kasus sebelum daftar pesanan gagal", "err", syncErr)
		}
	}

	client := s.OrdersFor(shop.MarketplaceShopID.String)
	if client == nil {
		s.serverError(w, "siapkan klien daftar pesanan", errors.New("klien pesanan kosong"))
		return
	}
	all, err := client.ListOrders(r.Context())
	if err != nil {
		var marketplaceErr *marketplace.Error
		if errors.As(err, &marketplaceErr) {
			writeError(w, http.StatusBadGateway, "marketplace_error", "Daftar pesanan belum bisa diambil. Coba lagi sebentar lagi.", true)
			return
		}
		s.serverError(w, "ambil daftar pesanan", err)
		return
	}

	qLower := strings.ToLower(q)
	filtered := make([]orders.Order, 0, len(all))
	for _, order := range all {
		itemName := orderItemName(order)
		if qLower != "" && !strings.Contains(strings.ToLower(order.OrderSN), qLower) && !strings.Contains(strings.ToLower(itemName), qLower) {
			continue
		}
		filtered = append(filtered, order)
	}

	orderSNs := make([]string, 0, len(filtered))
	for _, order := range filtered {
		orderSNs = append(orderSNs, order.OrderSN)
	}
	metadata, err := storeQueries.ListOrderPickerMetadata(r.Context(), sess.Shop.ID, orderSNs)
	if err != nil {
		s.serverError(w, "baca metadata daftar pesanan", err)
		return
	}

	items := make([]orderPickerItem, 0, len(filtered))
	for _, order := range filtered {
		m := metadata[order.OrderSN]
		var caseID *string
		if m.CaseID.Valid {
			id := m.CaseID.String
			caseID = &id
		}
		items = append(items, orderPickerItem{
			OrderSN:      order.OrderSN,
			ItemName:     orderItemName(order),
			ShipTime:     time.Unix(order.ShipTime, 0).UTC().Format(time.RFC3339),
			HasPacking:   m.HasPacking,
			CaseID:       caseID,
			DecisionSent: m.DecisionSent,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].HasPacking != items[j].HasPacking {
			return !items[i].HasPacking
		}
		return items[i].ShipTime > items[j].ShipTime
	})
	if len(items) > limit {
		items = items[:limit]
	}
	if items == nil {
		items = []orderPickerItem{}
	}
	writeJSON(w, http.StatusOK, map[string][]orderPickerItem{"orders": items})
}

func orderItemName(order orders.Order) string {
	if len(order.ItemList) == 0 || strings.TrimSpace(order.ItemList[0].ItemName) == "" {
		return "Barang tidak diketahui"
	}
	return order.ItemList[0].ItemName
}
