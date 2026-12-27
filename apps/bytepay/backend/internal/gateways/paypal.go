package gateways

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
)

type PayPal struct {
	db       *sql.DB
	settings *settings.Store
	payments *payments.Recorder
	http     *http.Client
	base     string
	log      *slog.Logger
	saved    *Saved
}

func (p *PayPal) WithSaved(saved *Saved) *PayPal {
	p.saved = saved
	return p
}

func NewPayPal(db *sql.DB, store *settings.Store, recorder *payments.Recorder, base string, log *slog.Logger) *PayPal {
	return &PayPal{db: db, settings: store, payments: recorder, http: &http.Client{Timeout: 30 * time.Second}, base: strings.TrimRight(base, "/"), log: log}
}

var paypalSubscriptionEvents = map[string]bool{
	"BILLING.SUBSCRIPTION.CREATED": true,
	"PAYMENT.SALE.COMPLETED":       true,
}

func (p *PayPal) config(ctx context.Context) (map[string]any, bool, error) {
	var enabled bool
	if err := p.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM extensions WHERE extension = 'PayPal' AND type = 'gateway' AND enabled = 1 AND deleted_at IS NULL)`).Scan(&enabled); err != nil || !enabled {
		return nil, false, err
	}
	var id int64
	if err := p.db.QueryRowContext(ctx, `SELECT id FROM extensions WHERE extension = 'PayPal' AND type = 'gateway' AND deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		return nil, false, err
	}
	cfg, err := p.settings.For(ctx, gatewayMorph, id)
	return cfg, err == nil, err
}

func (p *PayPal) apiURL(cfg map[string]any) string {
	if p.base != "" {
		return p.base
	}
	if settings.Truthy(cfg["test_mode"]) {
		return "https://api-m.sandbox.paypal.com"
	}
	return "https://api-m.paypal.com"
}

func (p *PayPal) token(ctx context.Context, cfg map[string]any) (string, error) {
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.apiURL(cfg)+"/v1/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(text(cfg["client_id"])+":"+text(cfg["client_secret"]))))
	resp, err := p.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return "", errors.New("Failed to generate access token: " + string(raw))
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return text(out["access_token"]), nil
}

func (p *PayPal) call(ctx context.Context, token, method, path string, data any) (map[string]any, error) {
	var body io.Reader
	if method != http.MethodGet {
		raw, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("PayPal-Request-Id", fmt.Sprintf("%x", time.Now().UnixNano()))
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out := map[string]any{}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 4<<20))
	dec.UseNumber()
	_ = dec.Decode(&out)
	return out, nil
}

func serverError(w http.ResponseWriter) {
	laravel.WriteJSON(w, http.StatusInternalServerError, map[string]string{"message": "Server Error"})
}

func header(r *http.Request, name string) any {
	if values := r.Header.Values(name); len(values) > 0 {
		return values[0]
	}
	return nil
}

func index(v any, i int) any {
	list, _ := v.([]any)
	if i < len(list) {
		return list[i]
	}
	return nil
}

func (p *PayPal) Webhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	payload, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		laravel.WriteError(w, http.StatusBadRequest, "Unreadable body.", "")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(payload))
	r = r.WithContext(reqctx.WithClientIP(ctx, laravel.ClientIP(r, p.settings.Strings(ctx, "trusted_proxies"))))
	ctx = r.Context()
	cfg, ok, err := p.config(ctx)
	if err != nil {
		p.log.Error("paypal webhook config", "error", err)
	}
	if !ok {
		reqctx.ToLaravel(w, r)
		return
	}
	var event map[string]any
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	decodeErr := dec.Decode(&event)
	kind, _ := event["event_type"].(string)

	token, err := p.token(ctx, cfg)
	if err != nil {
		p.log.Error("paypal webhook token", "error", err)
		serverError(w)
		return
	}
	var webhookEvent any
	if decodeErr == nil {
		webhookEvent = json.RawMessage(payload)
	}
	verification, err := p.call(ctx, token, http.MethodPost, p.apiURL(cfg)+"/v1/notifications/verify-webhook-signature", map[string]any{
		"auth_algo":         header(r, "PAYPAL-AUTH-ALGO"),
		"cert_url":          header(r, "PAYPAL-CERT-URL"),
		"transmission_id":   header(r, "PAYPAL-TRANSMISSION-ID"),
		"transmission_sig":  header(r, "PAYPAL-TRANSMISSION-SIG"),
		"transmission_time": header(r, "PAYPAL-TRANSMISSION-TIME"),
		"webhook_id":        cfg["webhook_id"],
		"webhook_event":     webhookEvent,
	})
	if err != nil {
		p.log.Error("paypal webhook verification", "error", err)
		serverError(w)
		return
	}
	if verification["verification_status"] != "SUCCESS" {
		laravel.WriteJSON(w, http.StatusBadRequest, map[string]string{"status": "error"})
		return
	}
	if _, has := event["event_type"]; !has {
		serverError(w)
		return
	}
	if paypalSubscriptionEvents[kind] {
		p.log.Info("PayPal webhook: subscription event ignored, subscriptions are not used", "event_type", kind)
	}
	if kind == "VAULT.PAYMENT-TOKEN.DELETED" && p.saved != nil {
		if err := p.saved.RemoveByReference(ctx, r, text(field(event, "resource", "id"))); err != nil {
			p.log.Error("paypal vault webhook", "error", err)
			serverError(w)
			return
		}
	}
	if kind == "PAYMENT.CAPTURE.COMPLETED" {
		orderID := field(event, "resource", "supplementary_data", "related_ids", "order_id")
		if orderID != nil {
			if err := p.capture(ctx, r, cfg, token, text(orderID), text(field(event, "resource", "id"))); err != nil {
				p.log.Error("paypal capture webhook", "error", err)
				serverError(w)
				return
			}
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"status": "success"})
}

func (p *PayPal) capture(ctx context.Context, r *http.Request, cfg map[string]any, token, orderID, transaction string) error {
	order, err := p.call(ctx, token, http.MethodGet, p.apiURL(cfg)+"/v2/checkout/orders/"+url.PathEscape(orderID), nil)
	if err != nil {
		return err
	}
	unit := index(order["purchase_units"], 0)
	invoice := field(unit, "invoice_id")
	if invoice == nil {
		return nil
	}
	var currency string
	err = p.db.QueryRowContext(ctx, `SELECT currency_code FROM invoices WHERE id = ?`, text(invoice)).Scan(&currency)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	captured := index(field(unit, "payments", "captures"), 0)
	if captured == nil {
		return errors.New(`Undefined array key 0`)
	}
	if currency != text(field(captured, "amount", "currency_code")) {
		return nil
	}
	fee := field(captured, "seller_receivable_breakdown", "paypal_fee", "value")
	if fee == nil {
		return errors.New(`Undefined property: stdClass::$seller_receivable_breakdown`)
	}
	return p.payments.Add(ctx, r, payments.Payment{Invoice: text(invoice), Gateway: "PayPal", Amount: text(field(captured, "amount", "value")), Fee: text(fee), TransactionID: transaction})
}
