package billing

import (
	"database/sql"
	"net/http"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const recent = 5

type dashboardCounts struct {
	ActiveServices int64 `json:"active_services"`
	UnpaidInvoices int   `json:"unpaid_invoices"`
	OpenTickets    int64 `json:"open_tickets"`
}

type dashboard struct {
	Counts         dashboardCounts   `json:"counts"`
	Outstanding    []money.Money     `json:"outstanding"`
	Credits        []money.Money     `json:"credits"`
	CreditsEnabled bool              `json:"credits_enabled"`
	Services       []*ServiceSummary `json:"services"`
	UnpaidInvoices []*InvoiceSummary `json:"unpaid_invoices"`
}

func (h *Handlers) Dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := userID(r)

	unpaid, err := h.InvoiceSummaries(r, `user_id = ? AND status = 'pending' ORDER BY id DESC`, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	services, err := h.ServiceSummaries(r, `user_id = ? AND status != 'cancelled' ORDER BY created_at DESC LIMIT ?`, user, recent)
	if err != nil {
		h.fail(w, err)
		return
	}

	out := dashboard{
		Outstanding:    []money.Money{},
		Credits:        []money.Money{},
		CreditsEnabled: settings.Truthy(h.setting(r, "credits_enabled")),
		Services:       services,
		UnpaidInvoices: unpaid[:min(recent, len(unpaid))],
	}
	out.Counts.UnpaidInvoices = len(unpaid)
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM services WHERE user_id = ? AND status = 'active'`, user).Scan(&out.Counts.ActiveServices); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tickets WHERE user_id = ? AND status != 'closed'`, user).Scan(&out.Counts.OpenTickets); err != nil {
		h.fail(w, err)
		return
	}

	var order []string
	groups := map[string][]*InvoiceSummary{}
	for _, inv := range unpaid {
		if _, ok := groups[inv.currencyCode]; !ok {
			order = append(order, inv.currencyCode)
		}
		groups[inv.currencyCode] = append(groups[inv.currencyCode], inv)
	}
	for _, code := range order {
		sum := 0.0
		for _, inv := range groups[code] {
			sum += inv.total - inv.paid
		}
		out.Outstanding = append(out.Outstanding, money.Make(sum, groups[code][0].currency))
	}

	rows, err := h.db.QueryContext(ctx, `SELECT currency_code, amount FROM credits WHERE user_id = ? ORDER BY id`, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	type credit struct {
		code   string
		amount float64
	}
	var credits []credit
	var codes []string
	for rows.Next() {
		var c credit
		var amount sql.NullString
		if err := rows.Scan(&c.code, &amount); err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		c.amount = parseFloat(amount)
		if c.amount > 0 {
			credits = append(credits, c)
			codes = append(codes, c.code)
		}
	}
	rows.Close()
	currencies, err := h.currencies(ctx, unique(codes))
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, c := range credits {
		out.Credits = append(out.Credits, money.Make(c.amount, currencies[c.code]))
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) setting(r *http.Request, key string) any {
	value, _ := h.settings.Get(r.Context(), key)
	return value
}
