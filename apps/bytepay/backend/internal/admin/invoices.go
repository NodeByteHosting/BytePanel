package admin

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/billing"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type adminInvoice struct {
	*billing.InvoiceSummary
	User *userSummary `json:"user"`
}

func (h *Handlers) Invoices(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoices.viewAny") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 255)
	status, _ := errs.In("status", query, "pending", "paid", "cancelled")
	userID, hasUser := errs.Int("user_id", query, nil, nil)
	overdue, _ := errs.Bool("overdue", query, true)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	where := `1 = 1`
	var args []any
	if status != "" {
		where += ` AND status = ?`
		args = append(args, status)
	}
	if hasUser && userID != 0 {
		where += ` AND user_id = ?`
		args = append(args, userID)
	}
	if overdue {
		now := time.Now().In(h.location)
		where += ` AND status = 'pending' AND due_at < ?`
		args = append(args, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, h.location))
	}
	if settings.Truthy(search) {
		pattern := like(search)
		where += ` AND (number LIKE ? OR EXISTS (SELECT 1 FROM users u WHERE u.id = invoices.user_id AND (u.email LIKE ? OR concat(u.first_name, ' ', u.last_name) LIKE ?))`
		args = append(args, pattern, pattern, pattern)
		if isDigits(search) {
			n, _ := strconv.ParseInt(search, 10, 64)
			where += ` OR id = ?`
			args = append(args, n)
		}
		where += `)`
	}

	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM invoices WHERE `+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	summaries, err := h.billing.InvoiceSummaries(r, where+` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset())...)
	if err != nil {
		h.fail(w, err)
		return
	}
	ids := make([]int64, len(summaries))
	for i, s := range summaries {
		ids[i] = s.ID
	}
	users, err := h.ownerSummaries(ctx, "invoices", ids)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]adminInvoice, 0, len(summaries))
	for _, s := range summaries {
		out = append(out, adminInvoice{InvoiceSummary: s, User: users[s.ID]})
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

func (h *Handlers) ownerSummaries(ctx context.Context, table string, ids []int64) (map[int64]*userSummary, error) {
	out := map[int64]*userSummary{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	err := h.each(ctx,
		`SELECT t.id, u.id, u.first_name, u.last_name, u.email FROM `+table+` t JOIN users u ON u.id = t.user_id WHERE t.id IN (`+placeholders(len(ids))+`)`, args,
		func(rows *sql.Rows) error {
			var id int64
			var u userSummary
			var first, last sql.NullString
			if err := rows.Scan(&id, &u.ID, &first, &last, &u.Email); err != nil {
				return err
			}
			u.Name = first.String + " " + last.String
			out[id] = &u
			return nil
		})
	return out, err
}

func (h *Handlers) InvoiceOptions(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoices.viewAny") {
		return
	}
	ctx := r.Context()
	errs := validate.New(ctx)
	userID, hasUser := errs.Int("user_id", r.URL.Query(), nil, nil)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	currencies, err := h.strings(ctx, `SELECT code FROM currencies ORDER BY code`)
	if err != nil {
		h.fail(w, err)
		return
	}
	services := []map[string]any{}
	if hasUser && userID != 0 {
		if err := h.each(ctx, `SELECT s.id, p.name, s.status, s.price, s.quantity FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.user_id = ? ORDER BY s.id DESC`, []any{userID}, func(rows *sql.Rows) error {
			var id, quantity int64
			var name, price sql.NullString
			var status string
			if err := rows.Scan(&id, &name, &status, &price, &quantity); err != nil {
				return err
			}
			services = append(services, map[string]any{"id": id, "name": nullString(name), "status": status, "price": nullString(price), "quantity": quantity})
			return nil
		}); err != nil {
			h.fail(w, err)
			return
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"currencies":       currencies,
		"default_currency": h.setting(ctx, "default_currency"),
		"services":         services,
	}})
}

func (h *Handlers) Invoice(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoices.viewAny") {
		return
	}
	raw := r.PathValue("invoice")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Invoice] `+raw, "")
		return
	}
	h.writeInvoice(w, r, id, http.StatusOK)
}

func (h *Handlers) writeInvoice(w http.ResponseWriter, r *http.Request, id int64, status int) {
	h.writeInvoiceWith(w, r, id, status, nil)
}

func (h *Handlers) writeInvoiceWith(w http.ResponseWriter, r *http.Request, id int64, status int, extra map[string]any) {
	if !authorize(w, r, "admin.invoices.viewAny") {
		return
	}
	ctx := r.Context()
	detail, _, err := h.billing.LoadInvoiceDetail(ctx, id, 0)
	if err != nil {
		h.fail(w, err)
		return
	}
	if detail == nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Invoice] `+strconv.FormatInt(id, 10), "")
		return
	}
	users, err := h.ownerSummaries(ctx, "invoices", []int64{id})
	if err != nil {
		h.fail(w, err)
		return
	}

	var number, currencyCode sql.NullString
	var due sql.NullTime
	if err := h.db.QueryRowContext(ctx, `SELECT number, currency_code, due_at FROM invoices WHERE id = ?`, id).Scan(&number, &currencyCode, &due); err != nil {
		h.fail(w, err)
		return
	}
	currencies, err := money.LoadCurrencies(ctx, h.db, []string{currencyCode.String})
	if err != nil {
		h.fail(w, err)
		return
	}
	currency := currencies[currencyCode.String]

	transactions := []map[string]any{}
	anySucceeded := false
	if err := h.each(ctx,
		`SELECT t.id, t.amount, t.fee, t.status, t.is_credit_transaction, t.transaction_id, t.created_at, e.name
		FROM invoice_transactions t LEFT JOIN extensions e ON e.id = t.gateway_id AND e.type = 'gateway' AND e.deleted_at IS NULL
		WHERE t.invoice_id = ? ORDER BY t.created_at DESC, t.id`, []any{id}, func(rows *sql.Rows) error {
			var txID int64
			var amount, fee, reference, gateway sql.NullString
			var status string
			var credit sql.NullBool
			var created sql.NullTime
			if err := rows.Scan(&txID, &amount, &fee, &status, &credit, &reference, &created, &gateway); err != nil {
				return err
			}
			if status == "succeeded" {
				anySucceeded = true
			}
			name := "Manual"
			if credit.Valid && credit.Bool {
				name = "Account credit"
			} else if gateway.Valid {
				name = gateway.String
			}
			var feeMoney any
			if fee.Valid {
				feeMoney = money.Make(parse(fee.String), currency)
			}
			transactions = append(transactions, map[string]any{
				"id": txID, "amount": money.Make(parse(amount.String), currency), "fee": feeMoney, "status": status,
				"gateway": name, "reference": nullString(reference), "created_at": h.iso8601(created),
			})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}

	gateways := []idName{}
	if err := h.each(ctx, `SELECT id, name FROM extensions WHERE type = 'gateway' AND deleted_at IS NULL ORDER BY name`, nil, func(rows *sql.Rows) error {
		var g idName
		if err := rows.Scan(&g.ID, &g.Name); err != nil {
			return err
		}
		gateways = append(gateways, g)
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}

	items := []map[string]any{}
	if err := h.each(ctx, `SELECT id, description, price, quantity, reference_type, reference_id FROM invoice_items WHERE invoice_id = ? ORDER BY id`, []any{id}, func(rows *sql.Rows) error {
		var itemID, quantity int64
		var description, price, refType sql.NullString
		var refID sql.NullInt64
		if err := rows.Scan(&itemID, &description, &price, &quantity, &refType, &refID); err != nil {
			return err
		}
		var serviceID any
		if refType.String == serviceMorph {
			serviceID = nullInt(refID)
		}
		items = append(items, map[string]any{
			"id": itemID, "description": nullString(description), "price": price.String, "quantity": quantity,
			"service_id": serviceID, "linked": settings.Truthy(refType.String),
		})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	var dueDate *string
	if due.Valid {
		d := due.Time.Format("2006-01-02")
		dueDate = &d
	}

	data := map[string]any{}
	for key, value := range structMap(detail) {
		data[key] = value
	}
	data["user"] = users[id]
	data["transactions_admin"] = transactions
	data["gateways"] = gateways
	data["edit"] = map[string]any{"number": nullString(number), "currency_code": currencyCode.String, "due_at": dueDate, "items": items}
	data["can"] = map[string]bool{
		"update":      can(ctx, "admin.invoices.update"),
		"delete":      can(ctx, "admin.invoices.delete") && len(transactions) == 0,
		"refund":      can(ctx, "admin.invoices.update") && anySucceeded,
		"add_payment": can(ctx, "admin.invoice_transactions.create"),
	}
	payload := map[string]any{"data": data}
	for key, value := range extra {
		payload[key] = value
	}
	laravel.WriteJSON(w, status, payload)
}

func parse(value string) float64 {
	f, _ := strconv.ParseFloat(value, 64)
	return f
}
