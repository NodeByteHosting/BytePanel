package gateways

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/payments"
)

var errUndefined = errors.New("Undefined property: stdClass::$seller_receivable_breakdown")

var paypalOrderID = regexp.MustCompile(`^[A-Z0-9]{8,32}$`)

var numericString = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?[ \t\n\r\v\f]*$`)

func looseEqualsID(v any, id int64) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t == (id != 0)
	case json.Number:
		f, err := t.Float64()
		return err == nil && f == float64(id)
	case string:
		if numericString.MatchString(t) {
			f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
			return err == nil && f == float64(id)
		}
		return t == strconv.FormatInt(id, 10)
	}
	return false
}

type Confirmation struct {
	Invoice Invoice
	Status  string
	Actor   *int64
}

func (s *Stripe) ConfirmPayment(ctx context.Context, r *http.Request, cfg map[string]any, c Confirmation, reference string) error {
	if c.Status != "pending" {
		return nil
	}
	var done bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoice_transactions WHERE invoice_id = ? AND transaction_id = ? AND status = 'succeeded')`, c.Invoice.ID, reference).Scan(&done); err != nil || done {
		return err
	}
	s.log.Info("Stripe confirmPayment: verifying intent with Stripe API", "pi", reference, "invoice_id", c.Invoice.ID)
	intent, err := s.send(ctx, cfg, http.MethodGet, "/payment_intents/"+url.PathEscape(reference), nil)
	if err != nil {
		return err
	}
	if intent["status"] != "succeeded" {
		s.log.Info("Stripe confirmPayment: intent not yet succeeded", "pi", reference, "status", intent["status"])
		return nil
	}
	if metadata := field(intent, "metadata", "invoice_id"); !looseEqualsID(metadata, c.Invoice.ID) {
		s.log.Warn("Stripe confirmPayment: invoice_id mismatch", "pi", reference, "metadata_invoice", metadata, "local_invoice", c.Invoice.ID)
		return nil
	}
	s.log.Info("Stripe confirmPayment: recording payment", "pi", reference, "invoice_id", c.Invoice.ID)
	return s.payments.Add(ctx, r, payments.Payment{Invoice: strconv.FormatInt(c.Invoice.ID, 10), Gateway: "Stripe", Amount: cents(intent["amount"]), TransactionID: reference, Actor: c.Actor})
}

func (p *PayPal) ConfirmPayment(ctx context.Context, r *http.Request, cfg map[string]any, c Confirmation, orderID string) error {
	if c.Status != "pending" || !paypalOrderID.MatchString(orderID) {
		return nil
	}
	token, err := p.token(ctx, cfg)
	if err != nil {
		return err
	}
	path := p.apiURL(cfg) + "/v2/checkout/orders/" + url.PathEscape(orderID)
	order, err := p.call(ctx, token, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if !looseEqualsID(field(index(order["purchase_units"], 0), "invoice_id"), c.Invoice.ID) || order["status"] != "APPROVED" {
		return nil
	}
	order, err = p.call(ctx, token, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	unit := index(order["purchase_units"], 0)
	invoice := field(unit, "invoice_id")
	if invoice == nil || !looseEqualsID(invoice, c.Invoice.ID) || order["status"] == "COMPLETED" || order["status"] != "APPROVED" {
		return nil
	}
	if text(field(unit, "amount", "currency_code")) != c.Invoice.Currency {
		return nil
	}
	captured, err := p.call(ctx, token, http.MethodPost, path+"/capture", map[string]any{"intent": "CAPTURE"})
	if err != nil {
		return err
	}
	capture := index(field(index(captured["purchase_units"], 0), "payments", "captures"), 0)
	if captured["status"] != "COMPLETED" || capture == nil {
		return nil
	}
	fee := field(capture, "seller_receivable_breakdown", "paypal_fee", "value")
	if fee == nil {
		return errUndefined
	}
	return p.payments.Add(ctx, r, payments.Payment{Invoice: text(invoice), Gateway: "PayPal", Amount: text(field(capture, "amount", "value")), Fee: text(fee), TransactionID: text(field(capture, "id")), Actor: c.Actor})
}
