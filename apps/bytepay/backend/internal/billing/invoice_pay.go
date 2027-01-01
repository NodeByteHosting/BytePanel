package billing

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/invoicing"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	transactionMorph = `App\Models\InvoiceTransaction`
)

func payUnavailable(w http.ResponseWriter, message string) {
	laravel.WriteError(w, http.StatusUnprocessableEntity, message, "payment_unavailable")
}

func (h *Handlers) PayInvoice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := userID(r)
	raw := r.PathValue("invoice")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Invoice`, raw)
		return
	}
	var owned bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoices WHERE id = ? AND user_id = ?)`, id, user).Scan(&owned); err != nil {
		h.fail(w, err)
		return
	}
	if !owned {
		notFound(w, `App\Models\Invoice`, strconv.FormatInt(id, 10))
		return
	}

	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	methodValue, _ := laravel.Field(input, "method")
	method, _ := methodValue.(string)
	switch {
	case methodValue == nil:
		errs.Add("method", "required", nil)
	case method != "credit" && method != "gateway" && method != "saved":
		errs.Add("method", "in", nil)
	}
	gateway, _ := laravel.Field(input, "gateway_id")
	if gateway == nil && method == "gateway" {
		errs.Add("gateway_id", "required_if", map[string]string{"other": "method", "value": "gateway"})
	} else if gateway != nil {
		if s, ok := gateway.(string); ok {
			if _, err := strconv.ParseInt(s, 10, 64); err != nil {
				errs.Add("gateway_id", "integer", nil)
			}
		} else if n, ok := gateway.(interface{ String() string }); !ok {
			errs.Add("gateway_id", "integer", nil)
		} else if _, err := strconv.ParseInt(n.String(), 10, 64); err != nil {
			errs.Add("gateway_id", "integer", nil)
		}
	}
	agreement, _ := laravel.Field(input, "billing_agreement_id")
	if agreement == nil && method == "saved" {
		errs.Add("billing_agreement_id", "required_if", map[string]string{"other": "method", "value": "saved"})
	} else if _, ok := agreement.(string); agreement != nil && !ok {
		errs.Add("billing_agreement_id", "string", nil)
	}
	if v, present := laravel.Field(input, "set_as_default"); present {
		switch b := v.(type) {
		case bool:
		case string:
			if b != "0" && b != "1" {
				errs.Add("set_as_default", "boolean", nil)
			}
		case interface{ String() string }:
			if s := b.String(); s != "0" && s != "1" {
				errs.Add("set_as_default", "boolean", nil)
			}
		default:
			errs.Add("set_as_default", "boolean", nil)
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if method == "gateway" && h.gateways != nil {
		h.payWithGateway(w, r, id, gateway)
		return
	}
	if method == "saved" && h.gateways != nil {
		ulid, _ := agreement.(string)
		makeDefault, _ := laravel.Field(input, "set_as_default")
		h.payWithSavedMethod(w, r, id, ulid, makeDefault)
		return
	}
	if method != "credit" {
		reqctx.ToLaravel(w, r)
		return
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	var status, currency string
	var number, invoiceUpdated sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT status, currency_code, number, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM invoices WHERE id = ? FOR UPDATE`, id).Scan(&status, &currency, &number, &invoiceUpdated); err != nil {
		h.fail(w, err)
		return
	}
	if status != "pending" {
		payUnavailable(w, lang.T(ctx, "This invoice cannot be paid.", nil))
		return
	}
	var deposit bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoice_items WHERE invoice_id = ? AND reference_type = ?)`, id, creditMorph).Scan(&deposit); err != nil {
		h.fail(w, err)
		return
	}
	if deposit {
		payUnavailable(w, lang.T(ctx, "Credit deposits cannot be paid with credit.", nil))
		return
	}
	var creditID int64
	var creditAmount string
	var creditUpdated sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id, amount, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM credits WHERE user_id = ? AND currency_code = ? ORDER BY id LIMIT 1 FOR UPDATE`, user, currency).
		Scan(&creditID, &creditAmount, &creditUpdated)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}
	hasCredit := err == nil
	var total, paid float64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(ROUND(price, 2) * quantity), 0) FROM invoice_items WHERE invoice_id = ?`, id).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM invoice_transactions WHERE invoice_id = ? AND status = 'succeeded'`, id).Scan(&paid); err != nil {
		h.fail(w, err)
		return
	}
	remaining := total - paid
	balance, _ := strconv.ParseFloat(creditAmount, 64)
	if !hasCredit || balance <= 0 || remaining <= 0 {
		payUnavailable(w, lang.T(ctx, "You do not have any credit to apply.", nil))
		return
	}
	var amount any = creditAmount
	applied := balance
	if remaining < balance {
		amount, applied = phpstr.Float(remaining), remaining
	}
	newBalance := balance - applied

	now := time.Now().In(h.location).Truncate(time.Second)
	trusted := h.settings.Strings(ctx, "trusted_proxies")
	if creditAmount != strconv.FormatFloat(newBalance, 'f', -1, 64) {
		if _, err := tx.ExecContext(ctx, `UPDATE credits SET amount = ?, updated_at = ? WHERE id = ?`, newBalance, now, creditID); err != nil {
			h.fail(w, err)
			return
		}
		query, args := audit.Row(r, trusted, h.location, audit.Entry{Event: "updated", AuditableType: creditMorph, AuditableID: creditID,
			Old: phpstr.OrderedObject{{Key: "amount", Value: creditAmount}}, New: phpstr.OrderedObject{{Key: "amount", Value: phpstr.Float(newBalance)}}})
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			h.fail(w, err)
			return
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO invoice_transactions (gateway_id, amount, fee, status, is_credit_transaction, invoice_id, updated_at, created_at) VALUES (NULL, ?, NULL, 'succeeded', 1, ?, ?, ?)`,
		applied, id, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	transactionID, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	paidOff := remaining-applied <= 0
	invoiceOld := map[string]any{"status": status}
	var paidLog *audit.Entry
	if paidOff {
		oldValues := phpstr.OrderedObject{}
		newValues := phpstr.OrderedObject{}
		assigned := number.String
		if !number.Valid || number.String == "" {
			record := func(e audit.Entry) error {
				query, args := audit.Row(r, trusted, h.location, e)
				_, err := tx.ExecContext(ctx, query, args...)
				return err
			}
			if assigned, err = invoicing.NextNumber(ctx, tx, func(key string) any { value, _ := h.settings.Get(ctx, key); return value }, h.location, record); err != nil {
				h.fail(w, err)
				return
			}
			var previous any
			if number.Valid {
				previous = number.String
			}
			oldValues = append(oldValues, phpstr.KeyValue{Key: "number", Value: previous})
			newValues = append(newValues, phpstr.KeyValue{Key: "number", Value: assigned})
			invoiceOld["number"] = previous
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: "status", Value: status})
		newValues = append(newValues, phpstr.KeyValue{Key: "status", Value: "paid"})
		if _, err := tx.ExecContext(ctx, `UPDATE invoices SET status = 'paid', number = ?, updated_at = ? WHERE id = ?`, assigned, now, id); err != nil {
			h.fail(w, err)
			return
		}
		paidLog = &audit.Entry{Event: "updated", AuditableType: `App\Models\Invoice`, AuditableID: id, Old: oldValues, New: newValues}
		if invoiceUpdated.Valid {
			invoiceOld["updated_at"] = invoiceUpdated.String
		}
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}

	url, ip, agent, httpMethod := audit.Origin(r, trusted)
	origin := bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: httpMethod}
	old := map[string]any{"amount": creditAmount}
	if creditUpdated.Valid {
		old["updated_at"] = creditUpdated.String
	}
	events := []bridge.Event{{Model: creditMorph, ID: creditID, Event: "updated", Old: old, UserID: &user}}
	if paidOff {
		events = append(events, bridge.Event{Model: `App\Models\Invoice`, ID: id, Event: "updated", Old: invoiceOld, UserID: &user})
	}
	events = append(events, bridge.Event{Model: transactionMorph, ID: transactionID, Event: "created", UserID: &user})
	var dispatches []bridge.Dispatch
	if paidOff && h.recorder != nil {
		events, dispatches = h.recorder.AfterPaid(ctx, r, id, events)
	}
	if paidLog != nil {
		query, args := audit.Row(r, trusted, h.location, *paidLog)
		if _, err := h.db.ExecContext(ctx, query, args...); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.events.Send(ctx, origin, events, dispatches)
	query, args := audit.Row(r, trusted, h.location, audit.Entry{Event: "created", AuditableType: transactionMorph, AuditableID: transactionID, New: phpstr.OrderedObject{
		{Key: "gateway_id", Value: nil}, {Key: "amount", Value: amount}, {Key: "fee", Value: nil}, {Key: "status", Value: "succeeded"},
		{Key: "is_credit_transaction", Value: true}, {Key: "invoice_id", Value: id}, {Key: "id", Value: transactionID},
	}})
	if _, err := h.db.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}

	result := "partial"
	if paidOff {
		result = "paid"
	}
	detail, _, err := h.LoadInvoiceDetail(ctx, id, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"status": result, "invoice": detail.InvoiceSummary}})
}
