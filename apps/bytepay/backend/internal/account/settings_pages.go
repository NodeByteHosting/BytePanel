package account

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const creditMorph = `App\Models\Credit`

var alwaysSent = []any{"email_verification", "password_reset", "new_login_detected"}

type propertyField struct {
	Key           string          `json:"key"`
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	Description   *string         `json:"description"`
	Required      bool            `json:"required"`
	AllowedValues json.RawMessage `json:"allowed_values"`
	Value         *string         `json:"value"`
	Editable      bool            `json:"editable"`
}

func (h *Handlers) Account(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := reqctx.UserID(ctx)
	user, err := h.LoadUser(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}

	values := map[string]string{}
	rows, err := h.db.QueryContext(ctx, `SELECT `+"`key`"+`, value FROM properties WHERE model_type = ? AND model_id = ? ORDER BY id DESC`, userType, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	for rows.Next() {
		var key string
		var value sql.NullString
		if err := rows.Scan(&key, &value); err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		values[key] = value.String
	}
	rows.Close()

	rows, err = h.db.QueryContext(ctx,
		`SELECT `+"`key`"+`, name, type, description, required, allowed_values, non_editable FROM custom_properties WHERE model = ? ORDER BY id`, userType)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer rows.Close()
	fields := []propertyField{}
	for rows.Next() {
		var f propertyField
		var description, allowed sql.NullString
		var nonEditable bool
		if err := rows.Scan(&f.Key, &f.Name, &f.Type, &description, &f.Required, &allowed, &nonEditable); err != nil {
			h.fail(w, err)
			return
		}
		if description.Valid {
			f.Description = &description.String
		}
		f.AllowedValues = rawJSON(allowed)
		if value, ok := values[f.Key]; ok {
			f.Value = &value
		}
		f.Editable = !(nonEditable && f.Value != nil)
		fields = append(fields, f)
	}
	if err := rows.Err(); err != nil {
		h.fail(w, err)
		return
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{
		"data": user,
		"meta": map[string]any{"custom_properties": fields},
	})
}

type sessionRow struct {
	ID           *string           `json:"id"`
	IPAddress    *string           `json:"ip_address"`
	Device       string            `json:"device"`
	IsMobile     bool              `json:"is_mobile"`
	LastActivity laravel.Timestamp `json:"last_activity"`
	Current      bool              `json:"current"`
	Panel        bool              `json:"panel"`
}

var mobileAgent = regexp.MustCompile(`(?i)(android|webos|avantgo|blackberry|bolt|boost|cricket|docomo|fone|hiptop|mini|mobi|palm|phone|pie|tablet|up\.browser|up\.link|webos|wos)`)

func (h *Handlers) Security(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := reqctx.UserID(ctx)
	current, _ := reqctx.SessionID(ctx)

	var secret sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT tfa_secret FROM users WHERE id = ?`, id).Scan(&secret); err != nil {
		h.fail(w, err)
		return
	}

	now := time.Now().In(h.loc())
	rows, err := h.db.QueryContext(ctx,
		`SELECT id, ulid, ip_address, user_agent, last_activity, token_hash FROM user_sessions
		WHERE user_id = ? AND ((expires_at IS NOT NULL AND expires_at > ?) OR (expires_at IS NULL AND last_activity > ?))
		ORDER BY last_activity DESC`, id, now, now.Add(-h.sessionLifetime()))
	if err != nil {
		h.fail(w, err)
		return
	}
	defer rows.Close()
	sessions := []sessionRow{}
	for rows.Next() {
		var s sessionRow
		var sessionID int64
		var ulid, ip, agent, token sql.NullString
		if err := rows.Scan(&sessionID, &ulid, &ip, &agent, &s.LastActivity, &token); err != nil {
			h.fail(w, err)
			return
		}
		if ulid.Valid {
			s.ID = &ulid.String
		}
		if ip.Valid {
			s.IPAddress = &ip.String
		}
		s.Device = formattedDevice(agent.String)
		s.IsMobile = mobileAgent.MatchString(agent.String)
		s.Current = sessionID == current
		s.Panel = token.Valid
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		h.fail(w, err)
		return
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"two_factor_enabled": secret.Valid && secret.String != "" && secret.String != "0",
		"sessions":           sessions,
	}})
}

func formattedDevice(agent string) string {
	lower := strings.ToLower(agent)
	os := "Unknown"
	for _, candidate := range []struct{ needle, name string }{
		{"linux", "Linux"}, {"mac", "Mac"}, {"iphone", "iPhone"}, {"ipad", "iPad"},
		{"droid", "Droid"}, {"unix", "Unix"}, {"windows", "Windows"},
	} {
		if strings.Contains(lower, candidate.needle) {
			os = candidate.name
			break
		}
	}
	browser := "Unknown"
	for _, candidate := range []struct{ needle, name string }{
		{"firefox", "Firefox"}, {"chrome", "Chrome"}, {"safari", "Safari"}, {"opera", "Opera"}, {"msie", "IE"},
	} {
		if strings.Contains(lower, candidate.needle) {
			browser = candidate.name
			break
		}
	}
	return os + " - " + browser
}

type currencyRow struct {
	Code   string  `json:"code"`
	Prefix *string `json:"prefix"`
	Suffix *string `json:"suffix"`
}

func (h *Handlers) Credits(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := reqctx.UserID(ctx)
	get := func(key string) any {
		value, _ := h.settings.Get(ctx, key)
		return value
	}

	balances, err := h.creditBalances(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}

	rows, err := h.db.QueryContext(ctx, `SELECT code, prefix, suffix FROM currencies ORDER BY code`)
	if err != nil {
		h.fail(w, err)
		return
	}
	currencies := []currencyRow{}
	for rows.Next() {
		var c currencyRow
		var prefix, suffix sql.NullString
		if err := rows.Scan(&c.Code, &prefix, &suffix); err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		if prefix.Valid {
			c.Prefix = &prefix.String
		}
		if suffix.Valid {
			c.Suffix = &suffix.String
		}
		currencies = append(currencies, c)
	}
	rows.Close()

	var pending *int64
	var invoiceID int64
	err = h.db.QueryRowContext(ctx,
		`SELECT i.id FROM invoices i WHERE i.user_id = ? AND i.status = 'pending'
		AND EXISTS (SELECT 1 FROM invoice_items ii WHERE ii.invoice_id = i.id AND ii.reference_type = ?)
		ORDER BY i.id DESC LIMIT 1`, id, creditMorph).Scan(&invoiceID)
	switch {
	case err == nil:
		pending = &invoiceID
	case err != sql.ErrNoRows:
		h.fail(w, err)
		return
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"enabled":            settings.Truthy(get("credits_enabled")),
		"balances":           balances,
		"currencies":         currencies,
		"default_currency":   get("default_currency"),
		"minimum":            phpFloat(get("credits_minimum_deposit")),
		"maximum":            phpFloat(get("credits_maximum_deposit")),
		"maximum_balance":    phpFloat(get("credits_maximum_credit")),
		"pending_invoice_id": pending,
	}})
}

func (h *Handlers) creditBalances(ctx context.Context, userID int64) ([]money.Money, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT currency_code, amount FROM credits WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	type credit struct {
		code   string
		amount float64
	}
	var credits []credit
	var codes []string
	for rows.Next() {
		var c credit
		var amount sql.NullString
		if err := rows.Scan(&c.code, &amount); err != nil {
			rows.Close()
			return nil, err
		}
		c.amount, _ = strconv.ParseFloat(amount.String, 64)
		if c.amount > 0 {
			credits = append(credits, c)
			codes = append(codes, c.code)
		}
	}
	rows.Close()
	currencies, err := money.LoadCurrencies(ctx, h.db, codes)
	if err != nil {
		return nil, err
	}
	out := []money.Money{}
	for _, c := range credits {
		out = append(out, money.Make(c.amount, currencies[c.code]))
	}
	return out, nil
}

type preference struct {
	Key               string  `json:"key"`
	Name              *string `json:"name"`
	MailControllable  bool    `json:"mail_controllable"`
	InAppControllable bool    `json:"in_app_controllable"`
	MailEnabled       bool    `json:"mail_enabled"`
	InAppEnabled      bool    `json:"in_app_enabled"`
}

type preferenceRow struct {
	preference
	templateID int64
}

func (h *Handlers) NotificationPreferences(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := reqctx.UserID(ctx)
	rows, err := h.preferenceRows(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]preference, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.preference)
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) preferenceRows(ctx context.Context, id int64) ([]preferenceRow, error) {
	type choice struct{ mail, app bool }
	chosen := map[int64]choice{}
	rows, err := h.db.QueryContext(ctx, `SELECT notification_template_id, mail_enabled, in_app_enabled FROM notification_preferences WHERE user_id = ? ORDER BY id DESC`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var template int64
		var c choice
		if err := rows.Scan(&template, &c.mail, &c.app); err != nil {
			rows.Close()
			return nil, err
		}
		chosen[template] = c
	}
	rows.Close()

	rows, err = h.db.QueryContext(ctx,
		`SELECT id, `+"`key`"+`, edit_preference_message, mail_enabled, in_app_enabled FROM notification_templates
		WHERE enabled = 1 AND (mail_enabled != 'force' OR in_app_enabled != 'force') AND `+"`key`"+` NOT IN (?, ?, ?)
		ORDER BY id`, alwaysSent...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []preferenceRow{}
	for rows.Next() {
		var p preferenceRow
		var message sql.NullString
		var mail, app string
		if err := rows.Scan(&p.templateID, &p.Key, &message, &mail, &app); err != nil {
			return nil, err
		}
		if message.Valid {
			p.Name = &message.String
		}
		c, has := chosen[p.templateID]
		p.MailControllable = mail == "choice_on" || mail == "choice_off"
		p.InAppControllable = app == "choice_on" || app == "choice_off"
		p.MailEnabled = enabledFor(mail, has, c.mail)
		p.InAppEnabled = enabledFor(app, has, c.app)
		out = append(out, p)
	}
	return out, rows.Err()
}

func enabledFor(status string, hasPreference, preferred bool) bool {
	switch {
	case status == "force":
		return true
	case status == "never":
		return false
	case hasPreference:
		return preferred
	}
	return status == "choice_on"
}

func rawJSON(value sql.NullString) json.RawMessage {
	if value.Valid && json.Valid([]byte(value.String)) {
		return json.RawMessage(value.String)
	}
	return json.RawMessage("null")
}

var leadingNumber = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

func phpFloat(value any) float64 {
	switch v := value.(type) {
	case nil:
		return 0
	case bool:
		if v {
			return 1
		}
		return 0
	case int64:
		return float64(v)
	case float64:
		return v
	case string:
		match := strings.TrimLeft(leadingNumber.FindString(v), " \t\n\r\v\f")
		f, _ := strconv.ParseFloat(match, 64)
		return f
	}
	return 1
}

func FormattedDevice(agent string) string {
	return formattedDevice(agent)
}
