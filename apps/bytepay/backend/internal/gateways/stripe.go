package gateways

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const (
	gatewayMorph     = `App\Models\Gateway`
	stripeAPIVersion = "2025-07-30.basil"
)

type Stripe struct {
	db       *sql.DB
	settings *settings.Store
	payments *payments.Recorder
	http     *http.Client
	base     string
	location *time.Location
	events   *bridge.Client
	saved    *Saved
	log      *slog.Logger
}

func NewStripe(db *sql.DB, store *settings.Store, recorder *payments.Recorder, base string, location *time.Location, events *bridge.Client, log *slog.Logger) *Stripe {
	return &Stripe{db: db, settings: store, payments: recorder, http: &http.Client{Timeout: 30 * time.Second}, base: strings.TrimRight(base, "/"), location: location, events: events, log: log}
}

func (s *Stripe) config(ctx context.Context) (map[string]any, bool, error) {
	var enabled bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM extensions WHERE extension = 'Stripe' AND type = 'gateway' AND enabled = 1 AND deleted_at IS NULL)`).Scan(&enabled); err != nil || !enabled {
		return nil, false, err
	}
	var id int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM extensions WHERE extension = 'Stripe' AND type = 'gateway' AND deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		return nil, false, err
	}
	cfg, err := s.settings.For(ctx, gatewayMorph, id)
	return cfg, err == nil, err
}

func text(v any) string {
	if n, ok := v.(json.Number); ok {
		return n.String()
	}
	s, _ := settings.PHPString(v)
	return s
}

func signatureParts(header string) (string, string) {
	var timestamp, signature string
	for _, part := range strings.Split(header, ",") {
		switch {
		case strings.HasPrefix(part, "t="):
			timestamp = part[2:]
		case strings.HasPrefix(part, "v1="):
			signature = part[3:]
		}
	}
	return timestamp, signature
}

func ValidStripeSignature(payload []byte, header, secret string) bool {
	timestamp, signature := signatureParts(header)
	if timestamp == "" || timestamp == "0" || signature == "" || signature == "0" || secret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	return hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(signature))
}

func field(v any, path ...string) any {
	for _, key := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[key]
	}
	return v
}

func cents(v any) any {
	if n, ok := v.(json.Number); ok {
		if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
			return payments.Cents(i)
		}
		f, _ := n.Float64()
		return f / 100
	}
	return int64(0)
}

func (s *Stripe) request(ctx context.Context, cfg map[string]any, path string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/v1"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+text(cfg["stripe_secret_key"]))
	req.Header.Set("Stripe-Version", stripeAPIVersion)
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP request returned status code %d", resp.StatusCode)
	}
	out := map[string]any{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&out)
	return out, nil
}

var stripeSubscriptionEvents = map[string]bool{
	"setup_intent.succeeded":         true,
	"subscription_schedule.canceled": true,
	"invoice.created":                true,
	"invoice.payment_succeeded":      true,
}

func (s *Stripe) Webhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	payload, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		laravel.WriteError(w, http.StatusBadRequest, "Unreadable body.", "")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(payload))
	r = r.WithContext(reqctx.WithClientIP(ctx, laravel.ClientIP(r, s.settings.Strings(ctx, "trusted_proxies"))))
	ctx = r.Context()
	cfg, ok, err := s.config(ctx)
	if err != nil {
		s.log.Error("stripe webhook config", "error", err)
	}
	if !ok {
		reqctx.ToLaravel(w, r)
		return
	}
	secret := text(cfg["stripe_webhook_secret"])
	header := r.Header.Get("Stripe-Signature")
	if !ValidStripeSignature(payload, header, secret) {
		s.log.Warn("Stripe webhook: invalid signature", "has_header", header != "", "has_secret", secret != "" && secret != "0")
		laravel.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid signature"})
		return
	}
	var event map[string]any
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	_ = dec.Decode(&event)
	kind, _ := event["type"].(string)
	if kind == "setup_intent.succeeded" && s.saved != nil && field(event, "data", "object", "metadata", "is_billing_agreement") == "1" {
		if err := s.SetupAgreement(ctx, r, cfg, s.saved, field(event, "data", "object").(map[string]any)); err != nil {
			s.log.Error("Stripe webhook: unhandled exception during event processing", "event_type", kind, "message", err.Error())
		}
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.WriteHeader(http.StatusOK)
		return
	}
	if stripeSubscriptionEvents[kind] {
		s.log.Info("Stripe webhook: subscription event ignored, subscriptions are not used", "event_type", kind)
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := s.handle(ctx, r, cfg, kind, field(event, "data", "object")); err != nil {
		s.log.Error("Stripe webhook: unhandled exception during event processing", "event_type", kind, "message", err.Error())
	}
	w.Header().Set("Content-Type", "text/html; charset=UTF-8")
	w.WriteHeader(http.StatusOK)
}

func (s *Stripe) handle(ctx context.Context, r *http.Request, cfg map[string]any, kind string, object any) error {
	switch kind {
	case "payment_intent.processing", "payment_intent.succeeded", "payment_intent.payment_failed":
		invoice := field(object, "metadata", "invoice_id")
		id := text(field(object, "id"))
		if invoice == nil {
			if kind == "payment_intent.succeeded" {
				s.log.Info("Stripe webhook: payment_intent.succeeded has no invoice_id in metadata", "pi", id)
			}
			return nil
		}
		status := map[string]string{"payment_intent.processing": payments.Processing, "payment_intent.succeeded": payments.Succeeded, "payment_intent.payment_failed": payments.Failed}[kind]
		amount := cents(field(object, "amount"))
		if kind == "payment_intent.succeeded" {
			s.log.Info("Stripe webhook: processing payment_intent.succeeded", "pi", id, "invoice_id", text(invoice), "amount", amount)
		}
		err := s.payments.Add(ctx, r, payments.Payment{Invoice: text(invoice), Gateway: "Stripe", Amount: amount, TransactionID: id, Status: status})
		if err == nil && kind == "payment_intent.succeeded" {
			s.log.Info("Stripe webhook: addPayment completed", "pi", id)
		}
		return err
	case "charge.updated":
		intent, _ := field(object, "payment_intent").(string)
		if intent == "" {
			return nil
		}
		var exists bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoice_transactions WHERE transaction_id = ?)`, intent).Scan(&exists); err != nil || !exists {
			return err
		}
		var fee any = int64(0)
		if balance := field(object, "balance_transaction"); balance != nil && balance != false && balance != "" && balance != "0" {
			out, err := s.request(ctx, cfg, "/balance_transactions/"+text(balance))
			if err != nil {
				return err
			}
			fee = cents(out["fee"])
		}
		return s.payments.AddFee(ctx, r, intent, fee)
	}
	return nil
}

func (s *Stripe) WithSaved(saved *Saved) *Stripe {
	s.saved = saved
	return s
}
