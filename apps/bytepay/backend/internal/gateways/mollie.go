package gateways

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/settings"
)

type Mollie struct {
	db       *sql.DB
	settings *settings.Store
	payments *payments.Recorder
	http     *http.Client
	base     string
	appURL   string
	log      *slog.Logger
}

func NewMollie(db *sql.DB, store *settings.Store, recorder *payments.Recorder, base, appURL string, log *slog.Logger) *Mollie {
	if base == "" {
		base = "https://api.mollie.com"
	}
	return &Mollie{db: db, settings: store, payments: recorder, http: &http.Client{Timeout: 30 * time.Second}, base: strings.TrimRight(base, "/"), appURL: strings.TrimRight(appURL, "/"), log: log}
}

func (m *Mollie) request(ctx context.Context, cfg map[string]any, method, path string, data any) (map[string]any, error) {
	var body io.Reader
	if data != nil {
		raw, _ := json.Marshal(data)
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+text(cfg["api_key"]))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	out := map[string]any{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&out)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, errors.New("Mollie API error: " + text(out["detail"]))
	}
	return out, nil
}

func (m *Mollie) PayHeadless(ctx context.Context, cfg map[string]any, inv Invoice, total float64, returnURL string) (map[string]any, error) {
	payload := map[string]any{
		"amount":      map[string]any{"currency": inv.Currency, "value": money.NumberFormat(total, 2, ".", "")},
		"description": "Invoice #" + strconv.FormatInt(inv.ID, 10),
		"redirectUrl": returnURL,
		"cancelUrl":   returnURL,
		"webhookUrl":  m.appURL + "/extensions/gateways/mollie/webhook?" + strconv.FormatInt(inv.ID, 10),
		"metadata":    map[string]any{"invoice_id": inv.ID},
	}
	out, err := m.request(ctx, cfg, http.MethodPost, "/v2/payments", payload)
	if err != nil {
		return nil, err
	}
	links, _ := out["_links"].(map[string]any)
	checkout, _ := links["checkout"].(map[string]any)
	return map[string]any{"type": "redirect", "url": text(checkout["href"])}, nil
}

func (m *Mollie) Refund(ctx context.Context, cfg map[string]any, t payments.Transaction, currency string) (string, error) {
	if t.Reference == "" {
		return "", errors.New("This payment has no Mollie reference.")
	}
	amount, _ := strconv.ParseFloat(t.Amount, 64)
	out, err := m.request(ctx, cfg, http.MethodPost, "/v2/payments/"+url.PathEscape(t.Reference)+"/refunds", map[string]any{
		"amount": map[string]any{"currency": currency, "value": money.NumberFormat(amount, 2, ".", "")},
	})
	if err != nil {
		return "", err
	}
	return text(out["id"]), nil
}

func (m *Mollie) config(ctx context.Context) (map[string]any, bool, error) {
	var id int64
	err := m.db.QueryRowContext(ctx, "SELECT id FROM extensions WHERE extension = 'Mollie' AND type = 'gateway' AND deleted_at IS NULL ORDER BY id LIMIT 1").Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	cfg, err := m.settings.For(ctx, gatewayMorph, id)
	return cfg, true, err
}

func (m *Mollie) Webhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cfg, ok, err := m.config(ctx)
	if err != nil || !ok {
		if err != nil {
			m.log.Error("mollie webhook failed", "error", err)
		}
		laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
		return
	}
	id := r.URL.Query().Get("id")
	if form, _ := laravel.ReadForm(r); form != nil && form.Values.Get("id") != "" {
		id = form.Values.Get("id")
	}
	payment, err := m.request(ctx, cfg, http.MethodGet, "/v2/payments/"+id, nil)
	if err != nil {
		m.log.Error("mollie webhook failed", "error", err)
		laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
		return
	}
	if text(payment["status"]) == "paid" {
		meta, _ := payment["metadata"].(map[string]any)
		amount, _ := payment["amount"].(map[string]any)
		if err := m.payments.Add(ctx, r, payments.Payment{Invoice: text(meta["invoice_id"]), Gateway: "Mollie", Amount: text(amount["value"]), TransactionID: text(payment["id"])}); err != nil {
			m.log.Error("mollie payment not recorded", "error", err)
			laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
}
