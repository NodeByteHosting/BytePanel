package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/gateways"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) WithPayments(recorder *payments.Recorder) *Handlers {
	h.payments = recorder
	return h
}

func phpInputNumber(value any) any {
	if n, ok := value.(json.Number); ok {
		if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
			return i
		}
		f, _ := n.Float64()
		return phpstr.Float(f)
	}
	return value
}

func (h *Handlers) AddInvoicePayment(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoice_transactions.create") {
		return
	}
	ctx := r.Context()
	raw := r.PathValue("invoice")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || h.payments == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	amount, ok := requiredNumeric(errs, input, "amount", 0.01, math.MaxFloat64)
	if !ok {
		reqctx.ToLaravel(w, r)
		return
	}
	gateway, ok := nullableInteger(errs, input, "gateway_id", noLimit, noLimit)
	if !ok {
		reqctx.ToLaravel(w, r)
		return
	}
	var gatewayID int64
	if gateway.value != nil {
		if n, isInt := integerValue(gateway.value); isInt {
			gatewayID = n
			exists, err := h.rowExists(r, "extensions", n)
			if err != nil {
				h.fail(w, err)
				return
			}
			if !exists {
				errs.Add("gateway_id", "exists", nil)
			}
		}
	}
	reference := nullableString(errs, input, "reference", 255)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	var status string
	err = h.db.QueryRowContext(ctx, `SELECT status FROM invoices WHERE id = ?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+invoiceMorph+"] "+raw, "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if status != "pending" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Only unpaid invoices can take payments.", "")
		return
	}
	extension := ""
	if gatewayID != 0 {
		var name string
		err := h.db.QueryRowContext(ctx, `SELECT extension FROM extensions WHERE id = ? AND type = 'gateway' AND deleted_at IS NULL`, gatewayID).Scan(&name)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			h.fail(w, err)
			return
		}
		extension = name
	}
	actor, _ := reqctx.UserID(ctx)
	if err := h.payments.Add(ctx, r, payments.Payment{Invoice: strconv.FormatInt(id, 10), Gateway: extension, Amount: phpInputNumber(amount.value), TransactionID: reference.text(), Actor: &actor}); err != nil {
		h.fail(w, err)
		return
	}
	h.writeInvoice(w, r, id, http.StatusOK)
}

type refundGateways struct {
	stripe *gateways.Stripe
	paypal *gateways.PayPal
	mollie *gateways.Mollie
}

func (h *Handlers) WithMollie(m *gateways.Mollie) *Handlers {
	if h.gateways != nil {
		h.gateways.mollie = m
	}
	return h
}

func (h *Handlers) invoiceCurrency(ctx context.Context, id int64) string {
	var code string
	h.db.QueryRowContext(ctx, "SELECT currency_code FROM invoices WHERE id = ?", id).Scan(&code)
	return code
}

func (h *Handlers) WithGateways(stripe *gateways.Stripe, paypal *gateways.PayPal) *Handlers {
	h.gateways = &refundGateways{stripe: stripe, paypal: paypal}
	return h
}

func (h *Handlers) RefundInvoice(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoices.update") {
		return
	}
	if h.payments == nil || h.gateways == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	id, ok := h.findID(w, r, "invoice", "invoices", invoiceMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	list, err := h.payments.SucceededTransactions(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(list) == 0 {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This invoice has no payments to refund.", "")
		return
	}
	for _, t := range list {
		if !t.Credit && t.GatewayID.Valid && payments.Refundable(t.Extension) && t.Extension != "Stripe" && t.Extension != "PayPal" && (t.Extension != "Mollie" || h.gateways.mollie == nil) {
			reqctx.ToLaravel(w, r)
			return
		}
	}
	actor, _ := reqctx.UserID(ctx)
	result, err := h.payments.Refund(ctx, r, id, &actor, func(ctx context.Context, t payments.Transaction) (string, error) {
		cfg, err := h.settings.For(ctx, `App\Models\Gateway`, t.GatewayID.Int64)
		if err != nil {
			return "", err
		}
		if t.Extension == "Stripe" {
			return h.gateways.stripe.Refund(ctx, cfg, t)
		}
		if t.Extension == "Mollie" {
			return h.gateways.mollie.Refund(ctx, cfg, t, h.invoiceCurrency(ctx, id))
		}
		return h.gateways.paypal.Refund(ctx, cfg, t)
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeInvoiceWith(w, r, id, http.StatusOK, map[string]any{"refunds": result})
}
