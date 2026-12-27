package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

type DisplayError struct{ Message string }

func (e *DisplayError) Error() string { return e.Message }

type Agreement struct {
	ID        int64
	Reference string
}

func (s *Stripe) Charge(ctx context.Context, r *http.Request, cfg map[string]any, inv Invoice, amount float64, agreement Agreement, actor *int64) (bool, error) {
	var stored string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM properties WHERE model_type = ? AND model_id = ? AND `key` = 'stripe_id' ORDER BY id LIMIT 1", userMorph, inv.UserID).Scan(&stored)
	if err != nil {
		return false, &DisplayError{"Stripe customer not found"}
	}
	customer, err := s.send(ctx, cfg, http.MethodGet, "/customers/"+stored, nil)
	if err != nil {
		return false, err
	}
	fields := []formField{
		{"amount", strconv.FormatInt(int64(roundHalfAway(amount*100)), 10)},
		{"currency", inv.Currency},
		{"customer", text(customer["id"])},
		{"payment_method", agreement.Reference},
		{"off_session", "true"},
		{"confirm", "true"},
		{"metadata[invoice_id]", strconv.FormatInt(inv.ID, 10)},
		{"metadata[billing_agreement_id]", strconv.FormatInt(agreement.ID, 10)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+"/v1/payment_intents", strings.NewReader(encodeForm(fields)))
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+text(cfg["stripe_secret_key"]))
	req.Header.Set("Stripe-Version", stripeAPIVersion)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.http.Do(req)
	if err != nil {
		return false, &DisplayError{"Could not process payment"}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	intent := map[string]any{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&intent)
	if resp.StatusCode >= 400 {
		if resp.StatusCode == http.StatusBadRequest && field(intent, "error", "type") == "invalid_request_error" && strings.Contains(text(field(intent, "error", "message")), "The currency provided") {
			return false, &DisplayError{"Cannot charge the billing agreement because the card does not support the invoice currency (" + inv.Currency + "). Please use another payment method."}
		}
		return false, &DisplayError{"Could not process payment"}
	}
	if intent["status"] == "succeeded" {
		if err := s.payments.Add(ctx, r, payments.Payment{Invoice: strconv.FormatInt(inv.ID, 10), Gateway: "Stripe", Amount: phpstr.Float(amount), TransactionID: text(intent["id"]), Actor: actor}); err != nil {
			return false, err
		}
	}
	return true, nil
}

func roundHalfAway(f float64) float64 {
	if f < 0 {
		return -roundHalfAway(-f)
	}
	return float64(int64(f + 0.5))
}

func (p *PayPal) Charge(ctx context.Context, cfg map[string]any, inv Invoice, amount float64, agreement Agreement) (bool, error) {
	token, err := p.token(ctx, cfg)
	if err != nil {
		return false, err
	}
	_, err = p.call(ctx, token, http.MethodPost, p.apiURL(cfg)+"/v2/checkout/orders", map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []any{map[string]any{
			"invoice_id": inv.ID,
			"amount":     map[string]any{"currency_code": inv.Currency, "value": phpstr.Float(amount)},
		}},
		"payment_source": map[string]any{"paypal": map[string]any{"vault_id": agreement.Reference}},
	})
	if err != nil {
		return false, err
	}
	return true, nil
}
