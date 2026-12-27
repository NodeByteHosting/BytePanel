package admin

import (
	"context"
	"database/sql"
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const dashboardDays = 30

func (h *Handlers) Dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now().In(h.location)
	since := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, h.location).AddDate(0, 0, -dashboardDays)
	data := laravel.OrderedMap{}

	if can(ctx, "admin.invoices.viewAny") {
		revenue, err := h.revenue(ctx, since, now)
		if err != nil {
			h.fail(w, err)
			return
		}
		unpaid, err := h.unpaidSummary(ctx, now)
		if err != nil {
			h.fail(w, err)
			return
		}
		data = append(data, laravel.Pair{Key: "revenue", Value: revenue}, laravel.Pair{Key: "unpaid_invoices", Value: unpaid})
	}

	if can(ctx, "admin.services.viewAny") {
		counts := map[string]int64{}
		if err := h.each(ctx, `SELECT status, COUNT(*) FROM services GROUP BY status`, nil, func(rows *sql.Rows) error {
			var status string
			var n int64
			if err := rows.Scan(&status, &n); err != nil {
				return err
			}
			counts[status] = n
			return nil
		}); err != nil {
			h.fail(w, err)
			return
		}
		var recent int64
		if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM services WHERE created_at >= ?`, since).Scan(&recent); err != nil {
			h.fail(w, err)
			return
		}
		data = append(data, laravel.Pair{Key: "services", Value: map[string]int64{
			"active": counts["active"], "pending": counts["pending"], "suspended": counts["suspended"], "new": recent,
		}})
	}

	if can(ctx, "admin.tickets.viewAny") {
		var open, replied int64
		if err := h.db.QueryRowContext(ctx, `SELECT COUNT(CASE WHEN status = 'open' THEN 1 END), COUNT(CASE WHEN status = 'replied' THEN 1 END) FROM tickets`).Scan(&open, &replied); err != nil {
			h.fail(w, err)
			return
		}
		latest := []map[string]any{}
		if err := h.each(ctx,
			`SELECT t.id, t.subject, t.priority, t.department, t.updated_at, u.id, u.first_name, u.last_name, u.email
			FROM tickets t LEFT JOIN users u ON u.id = t.user_id WHERE t.status = 'open' ORDER BY t.updated_at DESC LIMIT 6`, nil, func(rows *sql.Rows) error {
				var id int64
				var subject, priority string
				var department, first, last, email sql.NullString
				var updated sql.NullTime
				var userID sql.NullInt64
				if err := rows.Scan(&id, &subject, &priority, &department, &updated, &userID, &first, &last, &email); err != nil {
					return err
				}
				latest = append(latest, map[string]any{
					"id": id, "subject": subject, "priority": priority, "department": nullString(department),
					"user": summaryOf(userID, first, last, email), "updated_at": h.iso8601(updated),
				})
				return nil
			}); err != nil {
			h.fail(w, err)
			return
		}
		data = append(data, laravel.Pair{Key: "tickets", Value: map[string]any{"open": open, "replied": replied, "latest_open": latest}})
	}

	if can(ctx, "admin.users.viewAny") {
		var total, recent int64
		if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(CASE WHEN created_at >= ? THEN 1 END) FROM users`, since).Scan(&total, &recent); err != nil {
			h.fail(w, err)
			return
		}
		data = append(data, laravel.Pair{Key: "users", Value: map[string]int64{"total": total, "new": recent}})
	}

	if can(ctx, "admin.orders.viewAny") {
		orders, err := h.latestOrders(ctx, since)
		if err != nil {
			h.fail(w, err)
			return
		}
		data = append(data, laravel.Pair{Key: "orders", Value: orders})
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func summaryOf(id sql.NullInt64, first, last, email sql.NullString) *userSummary {
	if !id.Valid {
		return nil
	}
	return &userSummary{ID: id.Int64, Name: first.String + " " + last.String, Email: email.String}
}

func (h *Handlers) revenue(ctx context.Context, since, now time.Time) (map[string]any, error) {
	previous := since.AddDate(0, 0, -dashboardDays)
	defaultCurrency := h.setting(ctx, "default_currency")
	defaultCode, _ := settings.PHPString(defaultCurrency)
	const base = ` FROM invoice_transactions t JOIN invoices i ON i.id = t.invoice_id WHERE t.status = 'succeeded' AND t.is_credit_transaction = 0`

	type sums struct{ total, fees float64 }
	current := map[string]sums{}
	var order []string
	if err := h.each(ctx, `SELECT i.currency_code, SUM(t.amount), SUM(COALESCE(t.fee, 0))`+base+` AND t.created_at >= ? GROUP BY i.currency_code ORDER BY i.currency_code`, []any{since}, func(rows *sql.Rows) error {
		var code string
		var total, fees sql.NullFloat64
		if err := rows.Scan(&code, &total, &fees); err != nil {
			return err
		}
		current[code] = sums{total.Float64, fees.Float64}
		order = append(order, code)
		return nil
	}); err != nil {
		return nil, err
	}
	before := map[string]float64{}
	if err := h.each(ctx, `SELECT i.currency_code, SUM(t.amount)`+base+` AND t.created_at BETWEEN ? AND ? GROUP BY i.currency_code ORDER BY i.currency_code`, []any{previous, since}, func(rows *sql.Rows) error {
		var code string
		var total sql.NullFloat64
		if err := rows.Scan(&code, &total); err != nil {
			return err
		}
		before[code] = total.Float64
		if _, ok := current[code]; !ok {
			found := false
			for _, c := range order {
				if c == code {
					found = true
				}
			}
			if !found {
				order = append(order, code)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	currencies, err := money.LoadCurrencies(ctx, h.db, order)
	if err != nil {
		return nil, err
	}
	totals := []map[string]any{}
	for _, code := range order {
		c := currencies[code]
		totals = append(totals, map[string]any{
			"currency": code,
			"total":    money.Make(current[code].total, c),
			"net":      money.Make(current[code].total-current[code].fees, c),
			"previous": money.Make(before[code], c),
		})
	}
	sort.SliceStable(totals, func(i, j int) bool {
		return totals[i]["currency"] == defaultCode && totals[j]["currency"] != defaultCode
	})

	daily := map[string]float64{}
	if err := h.each(ctx, `SELECT DATE(t.created_at), SUM(t.amount)`+base+` AND t.created_at >= ? AND i.currency_code = ? GROUP BY DATE(t.created_at)`, []any{since, defaultCurrency}, func(rows *sql.Rows) error {
		var day string
		var total sql.NullFloat64
		if err := rows.Scan(&day, &total); err != nil {
			return err
		}
		if len(day) >= 10 {
			day = day[:10]
		}
		daily[day] = total.Float64
		return nil
	}); err != nil {
		return nil, err
	}
	series := []map[string]any{}
	for day := since; !day.After(now); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		series = append(series, map[string]any{"date": key, "amount": phpRound(daily[key], 2)})
	}
	return map[string]any{"days": dashboardDays, "currency": defaultCurrency, "totals": totals, "series": series}, nil
}

func phpRound(value float64, places int) float64 {
	f, _ := strconv.ParseFloat(money.Round(value, int32(places)).String(), 64)
	if f == 0 {
		return math.Copysign(0, 1)
	}
	return f
}

func (h *Handlers) unpaidSummary(ctx context.Context, now time.Time) (map[string]any, error) {
	type row struct {
		code    string
		due     sql.NullTime
		items   string
		paid    string
		balance float64
	}
	var list []row
	if err := h.each(ctx,
		`SELECT i.currency_code, i.due_at,
			(SELECT COALESCE(GROUP_CONCAT(CONCAT(ii.price, '*', ii.quantity) ORDER BY ii.id SEPARATOR ','), '') FROM invoice_items ii WHERE ii.invoice_id = i.id),
			(SELECT COALESCE(GROUP_CONCAT(t.amount ORDER BY t.id SEPARATOR ','), '') FROM invoice_transactions t WHERE t.invoice_id = i.id AND t.status = 'succeeded')
		FROM invoices i WHERE i.status = 'pending' ORDER BY i.id`, nil, func(rows *sql.Rows) error {
			var r row
			if err := rows.Scan(&r.code, &r.due, &r.items, &r.paid); err != nil {
				return err
			}
			r.balance = invoiceTotal(r.items) - sumList(r.paid)
			list = append(list, r)
			return nil
		}); err != nil {
		return nil, err
	}

	overdue := 0
	var order []string
	totals := map[string]float64{}
	for _, r := range list {
		if r.due.Valid && dateInLocation(r.due.Time, h.location).Before(now) {
			overdue++
		}
		if _, ok := totals[r.code]; !ok {
			order = append(order, r.code)
		}
		totals[r.code] += r.balance
	}
	currencies, err := money.LoadCurrencies(ctx, h.db, order)
	if err != nil {
		return nil, err
	}
	out := []money.Money{}
	for _, code := range order {
		out = append(out, money.Make(totals[code], currencies[code]))
	}
	return map[string]any{"count": len(list), "overdue": overdue, "totals": out}, nil
}

func (h *Handlers) latestOrders(ctx context.Context, since time.Time) (map[string]any, error) {
	var recent int64
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE created_at >= ?`, since).Scan(&recent); err != nil {
		return nil, err
	}
	type order struct {
		id       int64
		user     *userSummary
		code     string
		created  sql.NullTime
		products []string
		total    float64
	}
	var list []*order
	if err := h.each(ctx,
		`SELECT o.id, o.currency_code, o.created_at, u.id, u.first_name, u.last_name, u.email FROM orders o LEFT JOIN users u ON u.id = o.user_id
		WHERE EXISTS (SELECT 1 FROM services s WHERE s.order_id = o.id) ORDER BY o.id DESC LIMIT 6`, nil, func(rows *sql.Rows) error {
			o := &order{}
			var userID sql.NullInt64
			var first, last, email sql.NullString
			if err := rows.Scan(&o.id, &o.code, &o.created, &userID, &first, &last, &email); err != nil {
				return err
			}
			o.user = summaryOf(userID, first, last, email)
			list = append(list, o)
			return nil
		}); err != nil {
		return nil, err
	}

	var codes []string
	for _, o := range list {
		seen := map[string]bool{}
		o.products = []string{}
		if err := h.each(ctx, `SELECT s.price, s.quantity, p.name FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.order_id = ? ORDER BY s.id`, []any{o.id}, func(rows *sql.Rows) error {
			var price sql.NullFloat64
			var quantity float64
			var name sql.NullString
			if err := rows.Scan(&price, &quantity, &name); err != nil {
				return err
			}
			o.total += price.Float64 * quantity
			if name.Valid && name.String != "" && name.String != "0" && !seen[name.String] {
				seen[name.String] = true
				o.products = append(o.products, name.String)
			}
			return nil
		}); err != nil {
			return nil, err
		}
		codes = append(codes, o.code)
	}
	currencies, err := money.LoadCurrencies(ctx, h.db, codes)
	if err != nil {
		return nil, err
	}
	latest := []map[string]any{}
	for _, o := range list {
		latest = append(latest, map[string]any{
			"id": o.id, "user": o.user, "products": o.products,
			"total": money.Make(o.total, currencies[o.code]), "created_at": h.iso8601(o.created),
		})
	}
	return map[string]any{"new": recent, "latest": latest}, nil
}
