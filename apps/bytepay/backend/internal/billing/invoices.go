package billing

import (
	"database/sql"
	"net/http"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
)

type InvoiceSummary struct {
	ID                int64             `json:"id"`
	Number            *string           `json:"number"`
	Proforma          bool              `json:"proforma"`
	Status            string            `json:"status"`
	PaymentProcessing bool              `json:"payment_processing"`
	Total             money.Money       `json:"total"`
	Remaining         money.Money       `json:"remaining"`
	Description       *string           `json:"description"`
	ItemCount         int               `json:"item_count"`
	DueAt             *string           `json:"due_at"`
	CreatedAt         laravel.Timestamp `json:"created_at"`

	currencyCode string
	currency     *money.Currency
	total        float64
	paid         float64
}

func (h *Handlers) ListInvoices(w http.ResponseWriter, r *http.Request) {
	q, ok := h.parseList(w, r, "pending", "paid", "cancelled")
	if !ok {
		return
	}
	ctx := r.Context()
	user := userID(r)

	where := `user_id = ?`
	args := []any{user}
	if q.status != "" {
		where += ` AND status = ?`
		args = append(args, q.status)
	}

	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM invoices WHERE `+where, args...).Scan(&q.page.Total); err != nil {
		h.fail(w, err)
		return
	}

	invoices, err := h.InvoiceSummaries(r, where+` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, q.page.PerPage, q.page.Offset())...)
	if err != nil {
		h.fail(w, err)
		return
	}

	laravel.WriteJSON(w, http.StatusOK, q.page.Resource(ctx, invoices, len(invoices)))
}

func (h *Handlers) InvoiceSummaries(r *http.Request, where string, args ...any) ([]*InvoiceSummary, error) {
	ctx := r.Context()
	rows, err := h.db.QueryContext(ctx, `SELECT id, number, status, currency_code, due_at, created_at FROM invoices WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	invoices := []*InvoiceSummary{}
	index := map[int64]*InvoiceSummary{}
	ids := []int64{}
	codes := []string{}
	for rows.Next() {
		inv := &InvoiceSummary{}
		var number sql.NullString
		var due sql.NullTime
		if err := rows.Scan(&inv.ID, &number, &inv.Status, &inv.currencyCode, &due, &inv.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		if number.Valid {
			inv.Number = &number.String
		}
		inv.DueAt = dateString(due)
		invoices = append(invoices, inv)
		index[inv.ID] = inv
		ids = append(ids, inv.ID)
		codes = append(codes, inv.currencyCode)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(ids) > 0 {
		if err := h.loadInvoiceLines(r, ids, index); err != nil {
			return nil, err
		}
	}

	currencies, err := h.currencies(ctx, unique(codes))
	if err != nil {
		return nil, err
	}
	proforma := h.settings.Bool(ctx, "invoice_proforma", false)
	for _, inv := range invoices {
		inv.currency = currencies[inv.currencyCode]
		inv.Proforma = (inv.Number == nil || *inv.Number == "") && proforma
		inv.Total = money.Make(inv.total, inv.currency)
		inv.Remaining = money.Make(inv.total-inv.paid, inv.currency)
	}
	return invoices, nil
}

func (h *Handlers) loadInvoiceLines(r *http.Request, ids []int64, index map[int64]*InvoiceSummary) error {
	ctx := r.Context()
	rows, err := h.db.QueryContext(ctx,
		`SELECT invoice_id, description, price, quantity FROM invoice_items WHERE invoice_id IN (`+placeholders(len(ids))+`) ORDER BY id`,
		anys(ids)...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var invoiceID int64
		var description, price sql.NullString
		var quantity float64
		if err := rows.Scan(&invoiceID, &description, &price, &quantity); err != nil {
			rows.Close()
			return err
		}
		inv := index[invoiceID]
		if inv.ItemCount == 0 && description.Valid {
			d := description.String
			inv.Description = &d
		}
		inv.ItemCount++
		inv.total += parseFloat(price) * quantity
	}
	rows.Close()

	rows, err = h.db.QueryContext(ctx,
		`SELECT invoice_id, amount, status FROM invoice_transactions WHERE invoice_id IN (`+placeholders(len(ids))+`) ORDER BY id`,
		anys(ids)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var invoiceID int64
		var amount sql.NullString
		var status string
		if err := rows.Scan(&invoiceID, &amount, &status); err != nil {
			return err
		}
		inv := index[invoiceID]
		switch status {
		case "succeeded":
			inv.paid += parseFloat(amount)
		case "processing":
			if inv.Status == "pending" {
				inv.PaymentProcessing = true
			}
		}
	}
	return rows.Err()
}
