package billing

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/pricing"
)

const (
	serviceMorph = `App\Models\Service`
	upgradeMorph = `App\Models\ServiceUpgrade`
	userMorph    = `App\Models\User`
)

type InvoiceDetail struct {
	*InvoiceSummary
	IssuedTo     issuedTo             `json:"issued_to"`
	BillTo       any                  `json:"bill_to"`
	Items        []invoiceItem        `json:"items"`
	Totals       invoiceTotals        `json:"totals"`
	Transactions []invoiceTransaction `json:"transactions"`
}

type issuedTo struct {
	Name  string            `json:"name"`
	Lines []json.RawMessage `json:"lines"`
}

type invoiceItem struct {
	ID          int64       `json:"id"`
	Description *string     `json:"description"`
	Quantity    int64       `json:"quantity"`
	Price       money.Money `json:"price"`
	Total       money.Money `json:"total"`
	ServiceID   *int64      `json:"service_id"`
}

type invoiceTotals struct {
	Tax      *invoiceTax `json:"tax"`
	Subtotal money.Money `json:"subtotal"`
	Total    money.Money `json:"total"`
}

type invoiceTax struct {
	Name   *string     `json:"name"`
	Rate   *float64    `json:"rate"`
	Amount money.Money `json:"amount"`
}

type invoiceTransaction struct {
	ID              int64             `json:"id"`
	TransactionID   *string           `json:"transaction_id"`
	Gateway         *string           `json:"gateway"`
	PaidWithCredits bool              `json:"paid_with_credits"`
	Amount          money.Money       `json:"amount"`
	Status          string            `json:"status"`
	CreatedAt       laravel.Timestamp `json:"created_at"`
}

type snapshot struct {
	name, properties, taxName, taxRate, billTo sql.NullString
}

func NumericRoute(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, segment := range []string{"invoice", "service", "ticket"} {
			value := r.PathValue(segment)
			if value == "" {
				continue
			}
			if strings.Trim(value, "0123456789") != "" {
				laravel.WriteError(w, http.StatusNotFound, "The route "+strings.TrimPrefix(r.URL.Path, "/")+" could not be found.", "")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handlers) ShowInvoice(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("invoice")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Invoice`, raw)
		return
	}
	detail, _, err := h.LoadInvoiceDetail(r.Context(), id, userID(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	if detail == nil {
		notFound(w, `App\Models\Invoice`, strconv.FormatInt(id, 10))
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": detail})
}

func (h *Handlers) LoadInvoiceDetail(ctx context.Context, id, owner int64) (*InvoiceDetail, int64, error) {
	inv := &InvoiceSummary{}
	var number sql.NullString
	var due sql.NullTime
	var user int64
	query := `SELECT id, user_id, number, status, currency_code, due_at, created_at FROM invoices WHERE id = ?`
	args := []any{id}
	if owner != 0 {
		query += ` AND user_id = ?`
		args = append(args, owner)
	}
	err := h.db.QueryRowContext(ctx, query, args...).Scan(&inv.ID, &user, &number, &inv.Status, &inv.currencyCode, &due, &inv.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if number.Valid {
		inv.Number = &number.String
	}
	inv.DueAt = dateString(due)

	currencies, err := h.currencies(ctx, []string{inv.currencyCode})
	if err != nil {
		return nil, 0, err
	}
	currency := currencies[inv.currencyCode]
	inv.currency = currency

	detail := &InvoiceDetail{InvoiceSummary: inv, Items: []invoiceItem{}, Transactions: []invoiceTransaction{}}
	if err := h.loadDetailItems(ctx, detail, currency); err != nil {
		return nil, 0, err
	}
	if err := h.loadDetailTransactions(ctx, detail, currency); err != nil {
		return nil, 0, err
	}

	inv.Proforma = (inv.Number == nil || *inv.Number == "") && h.settings.Bool(ctx, "invoice_proforma", false)
	inv.Total = money.Make(inv.total, currency)
	inv.Remaining = money.Make(inv.total-inv.paid, currency)

	snap, err := h.snapshot(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	useSnapshot := h.settings.Bool(ctx, "invoice_snapshot", true)

	if err := h.fillIssuedTo(ctx, detail, user, snap, useSnapshot); err != nil {
		return nil, 0, err
	}

	if useSnapshot && snap != nil && truthy(snap.billTo) {
		detail.BillTo = snap.billTo.String
	} else if value, ok := h.settings.Get(ctx, "bill_to_text"); ok && value != nil {
		detail.BillTo = value
	} else if value, ok := h.settings.Get(ctx, "company_name"); ok && value != nil {
		detail.BillTo = value
	}

	var tax *pricing.TaxRate
	taxAmount := 0.0
	if h.settings.Bool(ctx, "tax_enabled", false) {
		if useSnapshot && snap != nil && truthy(snap.taxName) {
			rate, _ := strconv.ParseFloat(snap.taxRate.String, 64)
			tax = &pricing.TaxRate{Name: snap.taxName.String, Rate: rate}
		} else if tax, err = pricing.UserTax(ctx, h.db, user); err != nil {
			return nil, 0, err
		}
	}
	if tax != nil {
		taxAmount = parseNumber(money.NumberFormat(inv.total-(inv.total/(1+tax.Rate/100)), 2, ".", ""))
	}
	detail.Totals.Total = money.Make(inv.total, currency)
	if taxAmount > 0 {
		name, rate := tax.Name, tax.Rate
		detail.Totals.Tax = &invoiceTax{Name: &name, Rate: &rate, Amount: money.Make(taxAmount, currency)}
		detail.Totals.Subtotal = money.Make(parseNumber(money.NumberFormat(inv.total-taxAmount, 2, ".", "")), currency)
	} else {
		detail.Totals.Subtotal = money.Make(inv.total, currency)
	}
	return detail, user, nil
}
func (h *Handlers) loadDetailItems(ctx context.Context, detail *InvoiceDetail, currency *money.Currency) error {
	rows, err := h.db.QueryContext(ctx,
		`SELECT i.id, i.description, i.price, i.quantity, i.reference_type, i.reference_id, u.service_id
		FROM invoice_items i
		LEFT JOIN service_upgrades u ON i.reference_type = ? AND u.id = i.reference_id
		WHERE i.invoice_id = ? ORDER BY i.id`, upgradeMorph, detail.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item invoiceItem
		var description, price, refType sql.NullString
		var refID, upgradeService sql.NullInt64
		if err := rows.Scan(&item.ID, &description, &price, &item.Quantity, &refType, &refID, &upgradeService); err != nil {
			return err
		}
		if description.Valid {
			item.Description = &description.String
		}
		amount := parseFloat(price)
		line := amount * float64(item.Quantity)
		item.Price = money.Make(amount, currency)
		item.Total = money.Make(line, currency)
		switch refType.String {
		case serviceMorph:
			if refID.Valid {
				item.ServiceID = &refID.Int64
			}
		case upgradeMorph:
			if upgradeService.Valid {
				item.ServiceID = &upgradeService.Int64
			}
		}

		if detail.ItemCount == 0 && description.Valid {
			d := description.String
			detail.Description = &d
		}
		detail.ItemCount++
		detail.total += line
		detail.Items = append(detail.Items, item)
	}
	return rows.Err()
}

func (h *Handlers) loadDetailTransactions(ctx context.Context, detail *InvoiceDetail, currency *money.Currency) error {
	rows, err := h.db.QueryContext(ctx,
		`SELECT t.id, t.transaction_id, t.is_credit_transaction, t.amount, t.status, t.created_at, e.name
		FROM invoice_transactions t
		LEFT JOIN extensions e ON e.id = t.gateway_id AND e.type = 'gateway' AND e.deleted_at IS NULL
		WHERE t.invoice_id = ? ORDER BY t.created_at DESC, t.id`, detail.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tx invoiceTransaction
		var transactionID, amount, gateway sql.NullString
		var credit sql.NullBool
		if err := rows.Scan(&tx.ID, &transactionID, &credit, &amount, &tx.Status, &tx.CreatedAt, &gateway); err != nil {
			return err
		}
		if transactionID.Valid {
			tx.TransactionID = &transactionID.String
		}
		tx.PaidWithCredits = credit.Valid && credit.Bool
		if !tx.PaidWithCredits && gateway.Valid {
			tx.Gateway = &gateway.String
		}
		tx.Amount = money.Make(parseFloat(amount), currency)

		switch tx.Status {
		case "succeeded":
			detail.paid += parseFloat(amount)
		case "processing":
			if detail.Status == "pending" {
				detail.PaymentProcessing = true
			}
		}
		detail.Transactions = append(detail.Transactions, tx)
	}
	return rows.Err()
}

func (h *Handlers) snapshot(ctx context.Context, invoiceID int64) (*snapshot, error) {
	var s snapshot
	err := h.db.QueryRowContext(ctx,
		`SELECT name, properties, tax_name, tax_rate, bill_to FROM invoice_snapshots WHERE invoice_id = ? ORDER BY id LIMIT 1`, invoiceID,
	).Scan(&s.name, &s.properties, &s.taxName, &s.taxRate, &s.billTo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (h *Handlers) fillIssuedTo(ctx context.Context, detail *InvoiceDetail, user int64, snap *snapshot, useSnapshot bool) error {
	if useSnapshot && snap != nil && truthy(snap.name) {
		detail.IssuedTo.Name = snap.name.String
	} else {
		var first, last sql.NullString
		if err := h.db.QueryRowContext(ctx, `SELECT first_name, last_name FROM users WHERE id = ?`, user).Scan(&first, &last); err != nil {
			return err
		}
		detail.IssuedTo.Name = first.String + " " + last.String
	}

	detail.IssuedTo.Lines = []json.RawMessage{}
	if useSnapshot && snap != nil && snap.properties.Valid {
		if values, ok := snapshotLines(snap.properties.String); ok {
			detail.IssuedTo.Lines = values
			return nil
		}
	}

	rows, err := h.db.QueryContext(ctx,
		`SELECT p.value FROM properties p
		WHERE p.model_type = ? AND p.model_id = ?
		AND EXISTS (SELECT 1 FROM custom_properties c WHERE c.id = p.custom_property_id AND c.show_on_invoice = 1)
		ORDER BY p.id`, userMorph, user)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var value sql.NullString
		if err := rows.Scan(&value); err != nil {
			return err
		}
		if value.Valid && phpTrim(value.String) != "" {
			encoded, _ := json.Marshal(value.String)
			detail.IssuedTo.Lines = append(detail.IssuedTo.Lines, encoded)
		}
	}
	return rows.Err()
}

func snapshotLines(raw string) ([]json.RawMessage, bool) {
	var decoded any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil || !truthyValue(decoded) {
		return nil, false
	}

	var values []json.RawMessage
	trimmed := bytes.TrimSpace([]byte(raw))
	switch trimmed[0] {
	case '{':
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.Token()
		for dec.More() {
			dec.Token()
			var value json.RawMessage
			if err := dec.Decode(&value); err != nil {
				return nil, false
			}
			values = append(values, value)
		}
	case '[':
		if err := json.Unmarshal(trimmed, &values); err != nil {
			return nil, false
		}
	default:
		values = []json.RawMessage{trimmed}
	}

	out := []json.RawMessage{}
	for _, value := range values {
		if filled(value) {
			out = append(out, value)
		}
	}
	return out, true
}

func filled(raw json.RawMessage) bool {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return false
	}
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return phpTrim(v) != ""
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return true
}

func truthyValue(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return truthyString(v)
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return true
}

func truthy(value sql.NullString) bool {
	return value.Valid && truthyString(value.String)
}

func truthyString(value string) bool {
	return value != "" && value != "0"
}

func phpTrim(value string) string {
	return strings.Trim(value, " \t\n\r\x00\x0B")
}

func parseNumber(value string) float64 {
	f, _ := strconv.ParseFloat(value, 64)
	return f
}

func notFound(w http.ResponseWriter, model, id string) {
	laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+model+"] "+id, "")
}
