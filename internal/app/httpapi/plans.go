package httpapi

import (
	"errors"
	"net/http"

	"saksiretur/internal/app/auth"
	"saksiretur/internal/app/plans"
	"saksiretur/internal/app/store"
)

type currentPlanUsage struct {
	ID        string `json:"id"`
	Used      int64  `json:"used"`
	Limit     int64  `json:"limit"`
	Remaining int64  `json:"remaining"`
	Month     string `json:"month"`
}

// listPlans is public so the pricing page can render before sign-in. When a valid
// session exists it also includes the current shop's plan and this month's usage.
func (s *server) listPlans(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Plans        []plans.Plan      `json:"plans"`
		Capabilities map[string]bool   `json:"capabilities"`
		Current      *currentPlanUsage `json:"current"`
	}{
		Plans: plans.All(), Capabilities: s.capabilityValues(),
	}

	sess, err := s.auth.Lookup(r.Context(), r)
	if errors.Is(err, auth.ErrNoSession) {
		writeJSON(w, http.StatusOK, out)
		return
	}
	if err != nil {
		s.serverError(w, "cari sesi untuk paket", err)
		return
	}
	shop, err := store.New(s.Pool).GetShop(r.Context(), sess.Shop.ID)
	if err != nil {
		s.serverError(w, "baca paket toko", err)
		return
	}
	p := plans.Get(shop.PlanID)
	usage, err := store.New(s.Pool).CountMonthlyChecks(r.Context(), shop.ID)
	if err != nil {
		s.serverError(w, "baca pemakaian kuota", err)
		return
	}
	month := ""
	if usage.MonthStart.Valid {
		month = usage.MonthStart.Time.Format("2006-01-02")
	}
	limit := plans.ChecksLimit(p, shop.Demo, s.DemoChecksPerMonth)
	remaining := limit - usage.Used
	if remaining < 0 {
		remaining = 0
	}
	out.Current = &currentPlanUsage{ID: p.ID, Used: usage.Used, Limit: limit, Remaining: remaining, Month: month}
	writeJSON(w, http.StatusOK, out)
}
