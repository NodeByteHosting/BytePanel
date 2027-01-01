package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type fraudSummary struct {
	Status   string  `json:"status"`
	Score    *int64  `json:"score"`
	Decision *string `json:"decision"`
	Held     bool    `json:"held"`
}

type orderService struct {
	id, quantity  int64
	label, status string
	product, plan sql.NullString
	price         float64
}

type orderRow struct {
	id       int64
	user     *userSummary
	code     string
	held     bool
	created  sql.NullTime
	services []orderService
	fraud    *fraudSummary
	check    *fraudCheck
}

type fraudCheck struct {
	reference, ip, context, decision sql.NullString
	response                         sql.NullString
	decider                          *userSummary
	decided, created                 sql.NullTime
}

func (h *Handlers) loadOrders(ctx context.Context, query string, args []any, detailed bool) ([]*orderRow, error) {
	var orders []*orderRow
	if err := h.each(ctx, query, args, func(rows *sql.Rows) error {
		o := &orderRow{}
		var userID sql.NullInt64
		var first, last, email sql.NullString
		if err := rows.Scan(&o.id, &o.code, &o.held, &o.created, &userID, &first, &last, &email); err != nil {
			return err
		}
		o.user = summaryOf(userID, first, last, email)
		orders = append(orders, o)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, o := range orders {
		if err := h.each(ctx,
			`SELECT s.id, s.label, s.status, s.quantity, s.price, p.name, pl.name FROM services s
			LEFT JOIN products p ON p.id = s.product_id LEFT JOIN plans pl ON pl.id = s.plan_id
			WHERE s.order_id = ? ORDER BY s.id`, []any{o.id}, func(rows *sql.Rows) error {
				var s orderService
				var label, price sql.NullString
				if err := rows.Scan(&s.id, &label, &s.status, &s.quantity, &price, &s.product, &s.plan); err != nil {
					return err
				}
				s.label = s.product.String + " #" + strconv.FormatInt(s.id, 10)
				if settings.Truthy(label.String) {
					s.label = label.String
				}
				s.price = parse(price.String)
				o.services = append(o.services, s)
				return nil
			}); err != nil {
			return nil, err
		}

		var status string
		var score sql.NullInt64
		check := &fraudCheck{}
		var deciderID sql.NullInt64
		var dFirst, dLast, dEmail sql.NullString
		err := h.db.QueryRowContext(ctx,
			`SELECT f.status, f.score, f.decision, f.reference, f.ip_address, f.context, f.response, f.decided_at, f.created_at,
				u.id, u.first_name, u.last_name, u.email
			FROM fraud_checks f LEFT JOIN users u ON u.id = f.decided_by WHERE f.order_id = ? ORDER BY f.id DESC LIMIT 1`, o.id,
		).Scan(&status, &score, &check.decision, &check.reference, &check.ip, &check.context, &check.response, &check.decided, &check.created,
			&deciderID, &dFirst, &dLast, &dEmail)
		switch {
		case err == nil:
			o.fraud = &fraudSummary{Status: status, Decision: nullString(check.decision), Held: o.held}
			if score.Valid {
				o.fraud.Score = &score.Int64
			}
			check.decider = summaryOf(deciderID, dFirst, dLast, dEmail)
			o.check = check
		case !errors.Is(err, sql.ErrNoRows):
			return nil, err
		}
	}
	return orders, nil
}

func (h *Handlers) orderSummary(o *orderRow, currencies map[string]*money.Currency) map[string]any {
	products := []string{}
	seen := map[string]bool{}
	total := 0.0
	for _, s := range o.services {
		total += s.price * float64(s.quantity)
		if s.product.Valid && settings.Truthy(s.product.String) && !seen[s.product.String] {
			seen[s.product.String] = true
			products = append(products, s.product.String)
		}
	}
	var fraud any
	if o.fraud != nil {
		fraud = o.fraud
	}
	return map[string]any{
		"id": o.id, "user": o.user, "products": products, "service_count": len(o.services),
		"total": money.Make(total, currencies[o.code]), "fraud": fraud, "created_at": h.iso8601(o.created),
	}
}

const orderSelect = `SELECT o.id, o.currency_code, o.fraud_hold, o.created_at, u.id, u.first_name, u.last_name, u.email FROM orders o LEFT JOIN users u ON u.id = o.user_id`

func (h *Handlers) Orders(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.orders.viewAny") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 255)
	userID, hasUser := errs.Int("user_id", query, nil, nil)
	empty, _ := errs.Bool("empty", query, true)
	review, _ := errs.Bool("review", query, true)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	where := ` WHERE 1 = 1`
	var args []any
	if review {
		where += ` AND o.fraud_hold = 1`
	}
	if hasUser && userID != 0 {
		where += ` AND o.user_id = ?`
		args = append(args, userID)
	}
	if empty {
		where += ` AND NOT EXISTS (SELECT 1 FROM services s WHERE s.order_id = o.id)`
	} else {
		where += ` AND EXISTS (SELECT 1 FROM services s WHERE s.order_id = o.id)`
	}
	if settings.Truthy(search) {
		pattern := like(search)
		where += ` AND (EXISTS (SELECT 1 FROM users su WHERE su.id = o.user_id AND (su.email LIKE ? OR concat(su.first_name, ' ', su.last_name) LIKE ?))`
		args = append(args, pattern, pattern)
		if isDigits(search) {
			n, _ := strconv.ParseInt(search, 10, 64)
			where += ` OR o.id = ?`
			args = append(args, n)
		}
		where += `)`
	}

	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders o`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	orders, err := h.loadOrders(ctx, orderSelect+where+` ORDER BY o.id DESC LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset()), false)
	if err != nil {
		h.fail(w, err)
		return
	}
	currencies, err := h.orderCurrencies(ctx, orders)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	for _, o := range orders {
		out = append(out, h.orderSummary(o, currencies))
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

func (h *Handlers) orderCurrencies(ctx context.Context, orders []*orderRow) (map[string]*money.Currency, error) {
	codes := make([]string, 0, len(orders))
	for _, o := range orders {
		codes = append(codes, o.code)
	}
	return money.LoadCurrencies(ctx, h.db, codes)
}

func (h *Handlers) Order(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.orders.viewAny") {
		return
	}
	ctx := r.Context()
	raw := r.PathValue("order")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Order] `+raw, "")
		return
	}
	orders, err := h.loadOrders(ctx, orderSelect+` WHERE o.id = ?`, []any{id}, true)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(orders) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Order] `+strconv.FormatInt(id, 10), "")
		return
	}
	o := orders[0]
	currencies, err := h.orderCurrencies(ctx, orders)
	if err != nil {
		h.fail(w, err)
		return
	}
	data := h.orderSummary(o, currencies)

	services := []map[string]any{}
	invoiceIDs := []int64{}
	seen := map[int64]bool{}
	for _, s := range o.services {
		services = append(services, map[string]any{
			"id": s.id, "label": s.label, "status": s.status, "product": nullString(s.product), "plan": nullString(s.plan),
			"quantity": s.quantity, "price": money.Make(s.price*float64(s.quantity), currencies[o.code]),
		})
		if err := h.each(ctx, `SELECT ii.invoice_id FROM invoice_items ii JOIN invoices i ON i.id = ii.invoice_id WHERE ii.reference_type = ? AND ii.reference_id = ? ORDER BY ii.id`, []any{serviceMorph, s.id}, func(rows *sql.Rows) error {
			var invoiceID int64
			if err := rows.Scan(&invoiceID); err != nil {
				return err
			}
			if !seen[invoiceID] {
				seen[invoiceID] = true
				invoiceIDs = append(invoiceIDs, invoiceID)
			}
			return nil
		}); err != nil {
			h.fail(w, err)
			return
		}
	}
	data["services"] = services
	data["invoice_ids"] = invoiceIDs

	var fraud any
	if o.check != nil {
		c := o.check
		var response map[string]any
		if c.response.Valid {
			json.Unmarshal([]byte(c.response.String), &response)
		}
		var country any
		if geo, ok := response["ip_geolocation"].(map[string]any); ok {
			country = geo["country_name"]
		}
		rules := []string{}
		switch v := response["fraudlabspro_rules"].(type) {
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok {
					rules = append(rules, s)
				}
			}
		case map[string]any:
			for _, item := range v {
				if s, ok := item.(string); ok {
					rules = append(rules, s)
				}
			}
		case string:
			rules = append(rules, v)
		}
		remaining, err := h.remainingCredits(ctx)
		if err != nil {
			h.fail(w, err)
			return
		}
		fraud = map[string]any{
			"status": o.fraud.Status, "score": o.fraud.Score, "decision": o.fraud.Decision, "held": o.fraud.Held,
			"reference": nullString(c.reference), "ip_address": nullString(c.ip), "context": nullString(c.context),
			"country": country, "rules": rules, "decided_by": c.decider,
			"decided_at": h.iso8601(c.decided), "created_at": h.iso8601(c.created), "credits_remaining": remaining,
		}
	}
	data["fraud"] = fraud
	data["can_review"] = can(ctx, "admin.orders.update")

	hasPayments := false
	if len(invoiceIDs) > 0 {
		args := make([]any, len(invoiceIDs))
		for i, v := range invoiceIDs {
			args[i] = v
		}
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoice_transactions WHERE invoice_id IN (`+placeholders(len(args))+`) AND status = 'succeeded')`, args...).Scan(&hasPayments); err != nil {
			h.fail(w, err)
			return
		}
	}
	data["has_payments"] = hasPayments
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (h *Handlers) remainingCredits(ctx context.Context) (any, error) {
	var raw sql.NullString
	err := h.db.QueryRowContext(ctx, `SELECT response FROM fraud_checks ORDER BY id DESC LIMIT 1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || !raw.Valid {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var response map[string]any
	if json.Unmarshal([]byte(raw.String), &response) != nil {
		return nil, nil
	}
	switch v := response["remaining_credits"].(type) {
	case float64:
		return int64(v), nil
	case string:
		trimmed := strings.TrimSpace(v)
		if f, err := strconv.ParseFloat(trimmed, 64); err == nil && trimmed != "" {
			return int64(f), nil
		}
	}
	return nil, nil
}
