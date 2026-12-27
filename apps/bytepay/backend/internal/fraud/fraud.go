package fraud

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/pricing"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const (
	Extension       = "FraudLabsPro"
	Approve         = "APPROVE"
	Review          = "REVIEW"
	Reject          = "REJECT"
	DeclinedMessage = "We could not process this order. Please contact support if you think this is a mistake."
)

var (
	ScreenURL   = "https://api.fraudlabspro.com/v2/order/screen"
	FeedbackURL = "https://api.fraudlabspro.com/v2/order/feedback"
	countryCode = regexp.MustCompile(`^[A-Za-z]{2}$`)
)

type Check struct {
	ID     int64
	Status string
}

type Screener struct {
	db       *sql.DB
	settings *settings.Store
	location *time.Location
	log      *slog.Logger
	http     *http.Client
}

func New(db *sql.DB, store *settings.Store, location *time.Location, log *slog.Logger) *Screener {
	return &Screener{db: db, settings: store, location: location, log: log, http: &http.Client{Timeout: 8 * time.Second}}
}

func (s *Screener) config(ctx context.Context) (map[string]any, bool, error) {
	enabled, err := s.settings.ExtensionEnabled(ctx, Extension)
	if err != nil || !enabled {
		return nil, false, err
	}
	cfg, err := s.settings.ExtensionSettings(ctx, Extension)
	if err != nil {
		return nil, false, err
	}
	return cfg, value(cfg, "api_key") != "", nil
}

func value(cfg map[string]any, key string) string {
	s, _ := settings.PHPString(cfg[key])
	return s
}

func flag(cfg map[string]any, key string, fallback bool) bool {
	v := value(cfg, key)
	if v == "" {
		return fallback
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

func (s *Screener) Enabled(ctx context.Context) (bool, error) {
	_, enabled, err := s.config(ctx)
	return enabled, err
}

func (s *Screener) ScreenCheckout(ctx context.Context, user int64, ip string, amount float64, currency string, quantity int64, coupon, checksum string) (*Check, error) {
	cfg, enabled, err := s.config(ctx)
	if err != nil || !enabled {
		return nil, err
	}
	if !flag(cfg, "screen_existing_customers", false) {
		var paying bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoices WHERE user_id = ? AND status = 'paid')`, user).Scan(&paying); err != nil {
			return nil, err
		}
		if paying {
			return nil, nil
		}
	}
	return s.screen(ctx, cfg, user, "checkout", ip, map[string]string{
		"amount": money.NumberFormat(amount, 2, ".", ""), "currency": currency, "quantity": strconv.FormatInt(quantity, 10),
		"coupon_code": coupon, "flp_checksum": checksum,
	})
}

func (s *Screener) ScreenTrial(ctx context.Context, user int64, ip, checksum string) (*Check, error) {
	cfg, enabled, err := s.config(ctx)
	if err != nil || !enabled || !flag(cfg, "screen_trials", true) {
		return nil, err
	}
	return s.screen(ctx, cfg, user, "trial", ip, map[string]string{"amount": "0.00", "quantity": "1", "flp_checksum": checksum})
}

func (s *Screener) ScreenCredit(ctx context.Context, user int64, ip string, amount float64, currency, checksum string) (*Check, error) {
	cfg, enabled, err := s.config(ctx)
	if err != nil || !enabled {
		return nil, err
	}
	return s.screen(ctx, cfg, user, "credit", ip, map[string]string{
		"amount": money.NumberFormat(amount, 2, ".", ""), "currency": currency, "quantity": "1", "flp_checksum": checksum,
	})
}

func (s *Screener) country(ctx context.Context, user int64) (string, error) {
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT value FROM properties WHERE model_type = 'App\\\\Models\\\\User' AND model_id = ? AND `key` = 'country' ORDER BY id LIMIT 1", user).Scan(&raw)
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}
	v := strings.TrimSpace(raw.String)
	if v == "" {
		return "", nil
	}
	if countryCode.MatchString(v) {
		return strings.ToUpper(v), nil
	}
	for _, pair := range pricing.Countries() {
		if pair[1] == v && pair[0] != "" {
			return pair[0], nil
		}
	}
	return "", nil
}

func (s *Screener) screen(ctx context.Context, cfg map[string]any, user int64, kind, ip string, order map[string]string) (*Check, error) {
	var first, last, email sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT first_name, last_name, email FROM users WHERE id = ?`, user).Scan(&first, &last, &email); err != nil {
		return nil, err
	}
	country, err := s.country(ctx, user)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	add := func(key, v string) {
		if v != "" {
			form.Set(key, v)
		}
	}
	add("key", value(cfg, "api_key"))
	add("format", "json")
	add("ip", ip)
	add("first_name", first.String)
	add("last_name", last.String)
	add("email", email.String)
	add("bill_country", country)
	add("department", kind)
	for k, v := range order {
		add(k, v)
	}
	if !flag(cfg, "device_validation", false) {
		form.Del("flp_checksum")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ScreenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		s.log.Warn("FraudLabs Pro screening unavailable, order allowed", "error", err)
		return nil, nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var parsed map[string]any
	_ = json.Unmarshal(body, &parsed)
	status := strings.ToUpper(stringOf(parsed["fraudlabspro_status"]))
	if resp.StatusCode < 200 || resp.StatusCode > 299 || (status != Approve && status != Review && status != Reject) {
		s.log.Warn("FraudLabs Pro screening failed, order allowed", "status", resp.StatusCode)
		return nil, nil
	}
	var score any
	if n, err := strconv.ParseFloat(stringOf(parsed["fraudlabspro_score"]), 64); err == nil {
		score = int64(n)
	}
	var reference any
	if ref := stringOf(parsed["fraudlabspro_id"]); ref != "" {
		reference = ref
	}
	stored := string(body)
	if decoded, ok := phpstr.DecodeJSON(string(body)); ok {
		stored = phpstr.JSONEncode(decoded)
	}
	var ipValue any
	if ip != "" {
		ipValue = ip
	}
	now := time.Now().In(s.location).Truncate(time.Second)
	res, err := s.db.ExecContext(ctx, `INSERT INTO fraud_checks (user_id, context, status, score, reference, ip_address, response, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user, kind, status, score, reference, ipValue, stored, now, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &Check{ID: id, Status: status}, nil
}

func (s *Screener) Attach(ctx context.Context, check *Check, order int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE fraud_checks SET order_id = ?, updated_at = ? WHERE id = ?`, order, time.Now().In(s.location).Truncate(time.Second), check.ID)
	return err
}

func stringOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "1"
		}
	}
	return ""
}

func (s *Screener) Feedback(ctx context.Context, checkID int64, reference, action string) {
	if reference == "" {
		return
	}
	cfg, enabled, err := s.config(ctx)
	if err != nil || !enabled {
		return
	}
	form := url.Values{"key": {value(cfg, "api_key")}, "format": {"json"}, "id": {reference}, "action": {action}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, FeedbackURL, strings.NewReader(form.Encode()))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		s.log.Warn("FraudLabs Pro feedback failed", "error", err.Error(), "check", checkID)
		return
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		s.log.Warn("FraudLabs Pro feedback failed", "status", resp.StatusCode, "check", checkID)
	}
}
