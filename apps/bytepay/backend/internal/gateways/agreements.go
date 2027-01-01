package gateways

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/cache"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const agreementMorph = `App\Models\BillingAgreement`

var setupIntentID = regexp.MustCompile(`^seti_[a-zA-Z0-9]{24,}$`)

type Saved struct {
	db       *sql.DB
	settings *settings.Store
	location *time.Location
	events   *bridge.Client
}

func NewSaved(db *sql.DB, store *settings.Store, location *time.Location, events *bridge.Client) *Saved {
	return &Saved{db: db, settings: store, location: location, events: events}
}

func ucfirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] < 128 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

func (s *Stripe) SetupHeadless(ctx context.Context, r *http.Request, cfg map[string]any, user int64, returnURL string) (map[string]any, error) {
	customer, err := s.customer(ctx, r, cfg, user, truthy(cfg["stripe_create_customers"]))
	if err != nil {
		return nil, err
	}
	intent, err := s.send(ctx, cfg, http.MethodPost, "/setup_intents", []formField{
		{"metadata[user_id]", strconv.FormatInt(user, 10)}, {"metadata[is_billing_agreement]", "1"}, {"usage", "off_session"}, {"customer", customer},
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"type": "stripe_setup", "client_secret": intent["client_secret"], "publishable_key": cfg["stripe_publishable_key"], "return_url": returnURL}, nil
}

func (s *Stripe) ConfirmAgreement(ctx context.Context, r *http.Request, cfg map[string]any, saved *Saved, user int64, reference string) (bool, error) {
	if !setupIntentID.MatchString(reference) {
		return false, nil
	}
	intent, err := s.send(ctx, cfg, http.MethodGet, "/setup_intents/"+reference, nil)
	if err != nil {
		return false, err
	}
	if intent["status"] != "succeeded" || field(intent, "metadata", "is_billing_agreement") != "1" || !looseEqualsID(field(intent, "metadata", "user_id"), user) {
		return false, nil
	}
	return true, s.SetupAgreement(ctx, r, cfg, saved, intent)
}

func (s *Stripe) SetupAgreement(ctx context.Context, r *http.Request, cfg map[string]any, saved *Saved, intent map[string]any) error {
	owner := field(intent, "metadata", "user_id")
	var user int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM users WHERE id = ?`, text(owner)).Scan(&user); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New(`No query results for model [App\Models\User] ` + text(owner))
		}
		return err
	}
	expanded, err := s.send(ctx, cfg, http.MethodGet, "/setup_intents/"+url.PathEscape(text(intent["id"]))+"?expand%5B0%5D=latest_attempt", nil)
	if err != nil {
		return err
	}
	method, err := s.actualPaymentMethod(ctx, cfg, expanded)
	if err != nil {
		return err
	}
	name, kind, expiry, err := paymentDetails(method)
	if err != nil {
		return err
	}
	return saved.Make(ctx, r, user, "Stripe", name, text(method["id"]), kind, expiry)
}

func (s *Stripe) actualPaymentMethod(ctx context.Context, cfg map[string]any, intent map[string]any) (map[string]any, error) {
	attempt := field(intent, "latest_attempt")
	if details, ok := field(attempt, "payment_method_details").(map[string]any); ok && details != nil {
		kind := text(details["type"])
		if kind == "ideal" || kind == "bancontact" || kind == "sofort" {
			return s.send(ctx, cfg, http.MethodGet, "/payment_methods/"+text(field(details, kind, "generated_sepa_debit")), nil)
		}
	}
	return s.send(ctx, cfg, http.MethodGet, "/payment_methods/"+text(intent["payment_method"]), nil)
}

var cardBrands = map[string]string{"amex": "American Express", "diners": "Diners Club", "discover": "Discover", "jcb": "JCB", "mastercard": "Mastercard", "unionpay": "UnionPay", "visa": "Visa"}

func required(v any, path ...string) (string, error) {
	value := field(v, path...)
	if value == nil {
		return "", errors.New(`Undefined property: stdClass::$` + path[len(path)-1])
	}
	return text(value), nil
}

func paymentDetails(method map[string]any) (string, any, any, error) {
	kind := text(method["type"])
	var name string
	last4 := func(key string) (string, error) { return required(method, key, "last4") }
	var err error
	switch kind {
	case "card":
		brand, e := required(method, "card", "brand")
		if e != nil {
			return "", nil, nil, e
		}
		label, ok := cardBrands[brand]
		if !ok {
			label = ucfirst(brand)
		}
		digits, e := last4("card")
		name, err = label+" **** "+digits, e
	case "sepa_debit":
		digits, e := last4("sepa_debit")
		name, err = "SEPA Direct Debit **** "+digits, e
	case "ideal":
		code, e := required(method, "ideal", "bank_code")
		name, err = "iDEAL **** "+code, e
	case "bancontact":
		code, e := required(method, "bancontact", "bank_code")
		name, err = "Bancontact **** "+code, e
	case "sofort":
		country, e := required(method, "sofort", "country")
		name, err = "SOFORT **** "+strings.ToUpper(country), e
	case "us_bank_account":
		digits, e := last4("us_bank_account")
		name, err = "US Bank Account **** "+digits, e
	case "bacs_debit":
		digits, e := last4("bacs_debit")
		name, err = "Bacs Direct Debit **** "+digits, e
	case "au_becs_debit":
		digits, e := last4("au_becs_debit")
		name, err = "BECS Direct Debit **** "+digits, e
	default:
		name = ucfirst(strings.ReplaceAll(kind, "_", " "))
	}
	if err != nil {
		return "", nil, nil, err
	}
	var typ any = kind
	var expiry any
	if kind == "card" {
		typ = text(field(method, "card", "brand"))
		year, _ := field(method, "card", "exp_year").(interface{ String() string })
		month, _ := field(method, "card", "exp_month").(interface{ String() string })
		if year == nil || month == nil {
			return "", nil, nil, errors.New(`Undefined property: stdClass::$exp_year`)
		}
		y, _ := strconv.Atoi(year.String())
		m, _ := strconv.Atoi(month.String())
		expiry = time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	return name, typ, expiry, nil
}

func (s *Stripe) CancelAgreement(ctx context.Context, cfg map[string]any, reference string) error {
	_, _ = s.send(ctx, cfg, http.MethodPost, "/payment_methods/"+reference+"/detach", nil)
	return nil
}

func (p *PayPal) CancelAgreement(ctx context.Context, cfg map[string]any, reference string) error {
	token, err := p.token(ctx, cfg)
	if err != nil {
		return err
	}
	_, err = p.call(ctx, token, http.MethodDelete, p.apiURL(cfg)+"/v3/vault/payment-tokens/"+reference, nil)
	return err
}

func nullString(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func (s *Saved) record(ctx context.Context, r *http.Request, tx *sql.Tx, e audit.Entry) error {
	query, args := audit.Row(r, s.settings.Strings(ctx, "trusted_proxies"), s.location, e)
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func (s *Saved) fire(ctx context.Context, r *http.Request, events ...bridge.Event) {
	link, ip, agent, method := audit.Origin(r, s.settings.Strings(ctx, "trusted_proxies"))
	s.events.Fire(ctx, bridge.Context{URL: link, IP: ip, UserAgent: agent, Method: method}, events...)
}

func (s *Saved) Make(ctx context.Context, r *http.Request, user int64, extension, name, reference string, kind, expiry any) error {
	var gateway int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM extensions WHERE extension = ? AND type = 'gateway' AND deleted_at IS NULL ORDER BY id LIMIT 1`, extension).Scan(&gateway); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New(`No query results for model [App\Models\Gateway].`)
		}
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().In(s.location).Truncate(time.Second)
	var id int64
	var oldName string
	var oldType, oldExpiry, updated sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id, name, type, DATE_FORMAT(expiry, '%Y-%m-%d'), DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM billing_agreements
		WHERE external_reference = ? AND user_id = ? AND gateway_id = ? AND deleted_at IS NULL ORDER BY id LIMIT 1 FOR UPDATE`, reference, user, gateway).
		Scan(&id, &oldName, &oldType, &oldExpiry, &updated)
	var event bridge.Event
	switch {
	case errors.Is(err, sql.ErrNoRows):
		ulid := laravel.NewULID()
		res, err := tx.ExecContext(ctx, `INSERT INTO billing_agreements (external_reference, user_id, gateway_id, name, type, expiry, ulid, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			reference, user, gateway, name, kind, expiry, ulid, now, now)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if err := s.record(ctx, r, tx, audit.Entry{Event: "created", AuditableType: agreementMorph, AuditableID: id, New: phpstr.OrderedObject{
			{Key: "external_reference", Value: reference}, {Key: "user_id", Value: user}, {Key: "gateway_id", Value: gateway}, {Key: "name", Value: name},
			{Key: "type", Value: kind}, {Key: "expiry", Value: expiry}, {Key: "ulid", Value: ulid}, {Key: "id", Value: id},
		}}); err != nil {
			return err
		}
		event = bridge.Event{Model: agreementMorph, ID: id, Event: "created"}
	case err != nil:
		return err
	default:
		oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
		previous := map[string]any{}
		compare := func(key string, old, next any) {
			if old != next {
				oldValues = append(oldValues, phpstr.KeyValue{Key: key, Value: old})
				newValues = append(newValues, phpstr.KeyValue{Key: key, Value: next})
				previous[key] = old
			}
		}
		compare("name", oldName, name)
		compare("type", nullString(oldType), kind)
		compare("expiry", nullString(oldExpiry), expiry)
		if len(oldValues) == 0 {
			return tx.Commit()
		}
		if _, err := tx.ExecContext(ctx, `UPDATE billing_agreements SET name = ?, type = ?, expiry = ?, updated_at = ? WHERE id = ?`, name, kind, expiry, now, id); err != nil {
			return err
		}
		if err := s.record(ctx, r, tx, audit.Entry{Event: "updated", AuditableType: agreementMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
			return err
		}
		if updated.Valid {
			previous["updated_at"] = updated.String
		}
		event = bridge.Event{Model: agreementMorph, ID: id, Event: "updated", Old: previous}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.fire(ctx, r, event)
	return nil
}

func (s *Saved) Remove(ctx context.Context, r *http.Request, id int64, actor int64) error {
	return s.remove(ctx, r, id, &actor, true)
}

func (s *Saved) RemoveByReference(ctx context.Context, r *http.Request, reference string) error {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM billing_agreements WHERE external_reference = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, reference).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.remove(ctx, r, id, nil, false)
}

func (s *Saved) remove(ctx context.Context, r *http.Request, id int64, actor *int64, detach bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().In(s.location).Truncate(time.Second)
	if detach {
		if _, err := tx.ExecContext(ctx, `UPDATE services SET billing_agreement_id = NULL, updated_at = ? WHERE billing_agreement_id = ?`, now, id); err != nil {
			return err
		}
	}
	var ulid, name, reference string
	var user, gateway int64
	var kind, expiry, created, updated sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT ulid, user_id, gateway_id, name, type, DATE_FORMAT(expiry, '%Y-%m-%d'), external_reference, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM billing_agreements WHERE id = ? FOR UPDATE`, id).
		Scan(&ulid, &user, &gateway, &name, &kind, &expiry, &reference, &created, &updated); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE billing_agreements SET deleted_at = ?, updated_at = ? WHERE id = ?`, now, now, id); err != nil {
		return err
	}
	if err := s.record(ctx, r, tx, audit.Entry{Event: "deleted", AuditableType: agreementMorph, AuditableID: id, Old: phpstr.OrderedObject{
		{Key: "id", Value: id}, {Key: "ulid", Value: ulid}, {Key: "user_id", Value: user}, {Key: "gateway_id", Value: gateway}, {Key: "name", Value: name},
		{Key: "type", Value: nullString(kind)}, {Key: "expiry", Value: nullString(expiry)}, {Key: "external_reference", Value: reference},
	}}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.fire(ctx, r, bridge.Event{Model: agreementMorph, ID: id, Event: "deleted", UserID: actor, Old: map[string]any{
		"ulid": ulid, "user_id": user, "gateway_id": gateway, "name": name, "type": nullString(kind), "expiry": nullString(expiry),
		"external_reference": reference, "deleted_at": nil, "created_at": nullString(created), "updated_at": nullString(updated),
	}})
	return nil
}

func (p *PayPal) SetupHeadless(ctx context.Context, cfg map[string]any, shared *cache.Cache, user int64, returnURL string) (map[string]any, error) {
	token, err := p.token(ctx, cfg)
	if err != nil {
		return nil, err
	}
	company, _ := p.settings.Get(ctx, "company_name")
	result, err := p.call(ctx, token, http.MethodPost, p.apiURL(cfg)+"/v3/vault/setup-tokens", map[string]any{
		"payment_source": map[string]any{"paypal": map[string]any{
			"description": "Billing Agreement for " + text(company),
			"usage_type":  "MERCHANT",
			"experience_context": map[string]any{
				"payment_method_preference": "IMMEDIATE_PAYMENT_REQUIRED",
				"return_url":                returnURL,
				"cancel_url":                returnURL,
				"brand_name":                company,
				"shipping_preference":       "NO_SHIPPING",
				"vault_instruction":         "ON_PAYER_APPROVAL",
			},
		}},
	})
	if err != nil {
		return nil, err
	}
	var approve any
	links, _ := result["links"].([]any)
	for _, l := range links {
		if rel := text(field(l, "rel")); rel == "approve" || rel == "payer-action" {
			approve = field(l, "href")
			break
		}
	}
	id := text(result["id"])
	if approve == nil || id == "" || id == "0" {
		return nil, nil
	}
	if err := shared.Put(ctx, "paypal_setup_token:"+id, user, 3*time.Hour); err != nil {
		return nil, err
	}
	return map[string]any{"type": "redirect", "url": approve}, nil
}

func (p *PayPal) ConfirmAgreement(ctx context.Context, r *http.Request, cfg map[string]any, shared *cache.Cache, saved *Saved, user int64, reference string) (bool, error) {
	key := "paypal_setup_token:" + reference
	owner, found, err := shared.Get(ctx, key)
	if err != nil {
		return false, err
	}
	if !found || text(owner) != strconv.FormatInt(user, 10) {
		return false, nil
	}
	token, err := p.token(ctx, cfg)
	if err != nil {
		return false, err
	}
	vaulted, err := p.call(ctx, token, http.MethodPost, p.apiURL(cfg)+"/v3/vault/payment-tokens", map[string]any{
		"payment_source": map[string]any{"token": map[string]any{"id": reference, "type": "SETUP_TOKEN"}},
	})
	if err != nil {
		return false, err
	}
	if err := shared.Forget(ctx, key); err != nil {
		return false, err
	}
	email := field(vaulted, "payment_source", "paypal", "email_address")
	if email == nil {
		return false, errors.New(`Undefined property: stdClass::$payment_source`)
	}
	return true, saved.Make(ctx, r, user, "PayPal", "PayPal "+text(email), text(vaulted["id"]), "paypal", nil)
}
