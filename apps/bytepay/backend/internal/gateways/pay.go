package gateways

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/links"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var ErrUnavailable = errors.New("payment method unavailable")

type Invoice struct {
	ID       int64
	Number   sql.NullString
	Currency string
	UserID   int64
}

type formField struct {
	key   string
	value string
}

func encodeForm(fields []formField) string {
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = links.URLEncode(f.key) + "=" + links.URLEncode(f.value)
	}
	return strings.Join(parts, "&")
}

func (s *Stripe) send(ctx context.Context, cfg map[string]any, method, path string, fields []formField) (map[string]any, error) {
	var body io.Reader
	if method != http.MethodGet {
		body = strings.NewReader(encodeForm(fields))
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base+"/v1"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+text(cfg["stripe_secret_key"]))
	req.Header.Set("Stripe-Version", stripeAPIVersion)
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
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

func (s *Stripe) Ready(ctx context.Context) (map[string]any, bool, error) {
	return s.config(ctx)
}

func (s *Stripe) PayHeadless(ctx context.Context, r *http.Request, cfg map[string]any, inv Invoice, total float64, returnURL string) (map[string]any, error) {
	number := strconv.FormatInt(inv.ID, 10)
	if inv.Number.Valid {
		number = inv.Number.String
	}
	fields := []formField{
		{"description", lang.T(ctx, "invoices.payment_for_invoice", map[string]string{"number": number})},
		{"amount", strconv.FormatInt(int64(math.Round(total*100)), 10)},
		{"currency", inv.Currency},
		{"automatic_payment_methods[enabled]", "true"},
		{"metadata[invoice_id]", strconv.FormatInt(inv.ID, 10)},
	}
	if customer, err := s.customer(ctx, r, cfg, inv.UserID, truthy(cfg["stripe_create_customers"])); err == nil && customer != "" {
		fields = append(fields, formField{"customer", customer})
	} else if err != nil {
		s.log.Info("stripe customer unavailable", "user", inv.UserID, "error", err)
	}
	intent, err := s.send(ctx, cfg, http.MethodPost, "/payment_intents", fields)
	if err != nil {
		return nil, err
	}
	return map[string]any{"type": "stripe", "client_secret": intent["client_secret"], "publishable_key": cfg["stripe_publishable_key"], "return_url": returnURL}, nil
}

func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != "" && t != "0"
	case int64:
		return t != 0
	case float64:
		return t != 0
	}
	return true
}

const userMorph = `App\Models\User`
const propertyMorph = `App\Models\Property`

func (s *Stripe) customer(ctx context.Context, r *http.Request, cfg map[string]any, user int64, details bool) (string, error) {
	var propertyID int64
	var stored sql.NullString
	var storedUpdated sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT id, value, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM properties WHERE model_type = ? AND model_id = ? AND `key` = 'stripe_id' ORDER BY id LIMIT 1", userMorph, user).
		Scan(&propertyID, &stored, &storedUpdated)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err == nil {
		if existing, err := s.send(ctx, cfg, http.MethodGet, "/customers/"+stored.String, nil); err == nil {
			if _, deleted := existing["deleted"]; !deleted || existing["deleted"] == nil {
				return text(existing["id"]), nil
			}
		}
	}
	var email, first, last sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT email, first_name, last_name FROM users WHERE id = ?`, user).Scan(&email, &first, &last); err != nil {
		return "", err
	}
	fields := []formField{{"email", email.String}, {"name", first.String + " " + last.String}, {"metadata[user_id]", strconv.FormatInt(user, 10)}}
	if details {
		props := map[string]string{}
		rows, err := s.db.QueryContext(ctx, "SELECT `key`, value FROM properties WHERE model_type = ? AND model_id = ? ORDER BY id", userMorph, user)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var key string
			var value sql.NullString
			if err := rows.Scan(&key, &value); err != nil {
				rows.Close()
				return "", err
			}
			props[key] = value.String
		}
		rows.Close()
		filled := func(key string) bool { v := props[key]; return v != "" && v != "0" }
		if filled("company_name") {
			fields = append(fields, formField{"description", props["company_name"]})
		}
		for _, pair := range [][2]string{{"line1", "address"}, {"line2", "address2"}, {"city", "city"}, {"state", "state"}, {"postal_code", "zip"}, {"country", "country"}} {
			if filled(pair[1]) {
				fields = append(fields, formField{"address[" + pair[0] + "]", props[pair[1]]})
			}
		}
		if filled("phone") {
			fields = append(fields, formField{"phone", props["phone"]})
		}
	}
	created, err := s.send(ctx, cfg, http.MethodPost, "/customers", fields)
	if err != nil {
		return "", err
	}
	id := text(created["id"])
	if err := s.storeCustomer(ctx, r, user, propertyID, stored, storedUpdated, created["id"]); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Stripe) storeCustomer(ctx context.Context, r *http.Request, user, propertyID int64, stored, storedUpdated sql.NullString, value any) error {
	trusted := s.settings.Strings(ctx, "trusted_proxies")
	loc := s.location
	now := time.Now().In(loc).Truncate(time.Second)
	var entry audit.Entry
	var event bridge.Event
	switch {
	case propertyID == 0:
		res, err := s.db.ExecContext(ctx, "INSERT INTO properties (`key`, value, model_id, model_type, created_at, updated_at) VALUES ('stripe_id', ?, ?, ?, ?, ?)", text(value), user, userMorph, now, now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		entry = audit.Entry{Event: "created", AuditableType: propertyMorph, AuditableID: id, New: phpstr.OrderedObject{
			{Key: "key", Value: "stripe_id"}, {Key: "value", Value: value}, {Key: "model_id", Value: user}, {Key: "model_type", Value: userMorph}, {Key: "id", Value: id},
		}}
		event = bridge.Event{Model: propertyMorph, ID: id, Event: "created"}
	case stored.Valid && stored.String == text(value):
		return nil
	default:
		if _, err := s.db.ExecContext(ctx, `UPDATE properties SET value = ?, updated_at = ? WHERE id = ?`, text(value), now, propertyID); err != nil {
			return err
		}
		var old any
		if stored.Valid {
			old = stored.String
		}
		entry = audit.Entry{Event: "updated", AuditableType: propertyMorph, AuditableID: propertyID,
			Old: phpstr.OrderedObject{{Key: "value", Value: old}}, New: phpstr.OrderedObject{{Key: "value", Value: value}}}
		previous := map[string]any{"value": old}
		if storedUpdated.Valid {
			previous["updated_at"] = storedUpdated.String
		}
		event = bridge.Event{Model: propertyMorph, ID: propertyID, Event: "updated", Old: previous}
	}
	query, args := audit.Row(r, trusted, loc, entry)
	if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	url, ip, agent, method := audit.Origin(r, trusted)
	s.events.Fire(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}, event)
	return nil
}

func (p *PayPal) Ready(ctx context.Context) (map[string]any, bool, error) {
	return p.config(ctx)
}

func (p *PayPal) PayHeadless(ctx context.Context, cfg map[string]any, inv Invoice, total float64, returnURL string) (map[string]any, error) {
	token, err := p.token(ctx, cfg)
	if err != nil {
		return nil, err
	}
	order, err := p.call(ctx, token, http.MethodPost, p.apiURL(cfg)+"/v2/checkout/orders", map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []any{map[string]any{
			"invoice_id": inv.ID,
			"amount":     map[string]any{"currency_code": inv.Currency, "value": strconv.FormatFloat(math.Round(total*100)/100, 'f', 2, 64)},
		}},
		"application_context": map[string]any{"return_url": returnURL, "cancel_url": returnURL, "shipping_preference": "NO_SHIPPING"},
	})
	if err != nil {
		return nil, err
	}
	links, _ := order["links"].([]any)
	for _, l := range links {
		if rel := text(field(l, "rel")); rel == "approve" || rel == "payer-action" {
			return map[string]any{"type": "redirect", "url": field(l, "href")}, nil
		}
	}
	return nil, ErrUnavailable
}
