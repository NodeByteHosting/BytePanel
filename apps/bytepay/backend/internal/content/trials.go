package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const trialModel = `Paymenter\Extensions\Others\FreeTrial\Models\FreeTrial`

type location struct {
	ID          int64           `json:"id"`
	Name        string          `json:"name"`
	CountryCode *string         `json:"country_code"`
	City        *string         `json:"city"`
	Services    json.RawMessage `json:"services"`
	TestHost    *string         `json:"test_host"`
	IPv4        *string         `json:"ipv4"`
	IPv6        *string         `json:"ipv6"`
	PingURL     *string         `json:"ping_url"`
	TestFiles   json.RawMessage `json:"test_files"`
}

func (h *Handlers) LookingGlass(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(),
		`SELECT id, name, country_code, city, services, test_host, ipv4, ipv6, ping_url, test_files
		FROM looking_glass_locations WHERE enabled = 1 AND ping_url IS NOT NULL ORDER BY sort, name`)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer rows.Close()
	out := []location{}
	for rows.Next() {
		var l location
		var country, city, services, host, v4, v6, ping, files sql.NullString
		if err := rows.Scan(&l.ID, &l.Name, &country, &city, &services, &host, &v4, &v6, &ping, &files); err != nil {
			h.fail(w, err)
			return
		}
		l.CountryCode, l.City, l.TestHost, l.IPv4, l.IPv6, l.PingURL = ptr(country), ptr(city), ptr(host), ptr(v4), ptr(v6), ptr(ping)
		l.Services, l.TestFiles = arrayValues(services), arrayValues(files)
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		h.fail(w, err)
		return
	}
	if len(out) == 0 {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

func arrayValues(raw sql.NullString) json.RawMessage {
	if !raw.Valid {
		return json.RawMessage("[]")
	}
	var decoded any
	if err := json.Unmarshal([]byte(raw.String), &decoded); err != nil || decoded == nil {
		return json.RawMessage("[]")
	}
	var values []json.RawMessage
	trimmed := strings.TrimSpace(raw.String)
	switch trimmed[0] {
	case '[':
		json.Unmarshal([]byte(trimmed), &values)
	case '{':
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.Token()
		for dec.More() {
			dec.Token()
			var value json.RawMessage
			if dec.Decode(&value) != nil {
				break
			}
			values = append(values, value)
		}
	default:
		values = []json.RawMessage{json.RawMessage(trimmed)}
	}
	if values == nil {
		values = []json.RawMessage{}
	}
	encoded, _ := json.Marshal(values)
	return encoded
}

type trialOut struct {
	Slug         *string      `json:"slug"`
	Name         string       `json:"name"`
	Description  *string      `json:"description"`
	Duration     int64        `json:"duration"`
	DurationUnit string       `json:"duration_unit"`
	Manual       bool         `json:"manual"`
	InStock      bool         `json:"in_stock"`
	Product      trialProduct `json:"product"`
	Plan         trialPlan    `json:"plan"`
	Eligibility  *string      `json:"eligibility"`
}

type trialProduct struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Slug         *string `json:"slug"`
	CategorySlug *string `json:"category_slug"`
}

type trialPlan struct {
	ID   int64   `json:"id"`
	Name *string `json:"name"`
}

type trialRow struct {
	out          trialOut
	id           int64
	limitPerUser sql.NullInt64
	stock        sql.NullInt64
}

const trialSelect = `SELECT t.id, t.slug, t.name, t.description, t.duration, t.duration_unit, t.activation_method, t.limit_per_user, t.stock,
	p.id, p.name, p.slug, c.slug, pl.id, pl.name
	FROM ext_free_trials t
	JOIN products p ON p.id = t.product_id
	LEFT JOIN categories c ON c.id = p.category_id
	JOIN plans pl ON pl.id = t.plan_id
	WHERE t.enabled = 1`

func (h *Handlers) FreeTrials(w http.ResponseWriter, r *http.Request) {
	if !h.requireExtension(w, r, "FreeTrial") {
		return
	}
	_, signedIn := reqctx.UserID(r.Context())
	where := trialSelect
	if !signedIn {
		where += ` AND t.show_to_guests = 1`
	}
	trials, err := h.trials(r, where+` ORDER BY t.sort, t.name`)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": trials})
}

func (h *Handlers) FreeTrial(w http.ResponseWriter, r *http.Request) {
	if !h.requireExtension(w, r, "FreeTrial") {
		return
	}
	var exists bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM ext_free_trials WHERE enabled = 1 AND slug = ?)`, r.PathValue("trial")).Scan(&exists); err != nil {
		h.fail(w, err)
		return
	}
	if !exists {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+trialModel+"].", "")
		return
	}
	trials, err := h.trials(r, trialSelect+` AND t.id = (SELECT id FROM ext_free_trials WHERE enabled = 1 AND slug = ? ORDER BY id LIMIT 1)`, r.PathValue("trial"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(trials) == 0 {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": trials[0]})
}

func (h *Handlers) trials(r *http.Request, query string, args ...any) ([]trialOut, error) {
	ctx := r.Context()
	rows, err := h.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var list []trialRow
	for rows.Next() {
		var t trialRow
		var slug, description, unit, method, productSlug, categorySlug, planName sql.NullString
		if err := rows.Scan(&t.id, &slug, &t.out.Name, &description, &t.out.Duration, &unit, &method, &t.limitPerUser, &t.stock,
			&t.out.Product.ID, &t.out.Product.Name, &productSlug, &categorySlug, &t.out.Plan.ID, &planName); err != nil {
			rows.Close()
			return nil, err
		}
		t.out.Slug, t.out.Description = ptr(slug), ptr(description)
		t.out.DurationUnit = "day"
		if unit.Valid && unit.String != "" && unit.String != "0" {
			t.out.DurationUnit = unit.String
		}
		t.out.Manual = method.String == "manual"
		t.out.Product.Slug, t.out.Product.CategorySlug = ptr(productSlug), ptr(categorySlug)
		t.out.Plan.Name = ptr(planName)
		list = append(list, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	user, signedIn := reqctx.UserID(ctx)
	var cfg map[string]any
	if signedIn && len(list) > 0 {
		if cfg, err = h.settings.ExtensionSettings(ctx, "FreeTrial"); err != nil {
			return nil, err
		}
	}

	out := []trialOut{}
	for _, t := range list {
		inStock, err := h.trialInStock(ctx, t)
		if err != nil {
			return nil, err
		}
		t.out.InStock = inStock
		if !signedIn {
			login := "login"
			t.out.Eligibility = &login
		} else if t.out.Eligibility, err = h.ineligibility(r, t, user, inStock, cfg); err != nil {
			return nil, err
		}
		out = append(out, t.out)
	}
	return out, nil
}

func (h *Handlers) trialInStock(ctx context.Context, t trialRow) (bool, error) {
	if !t.stock.Valid {
		return true, nil
	}
	var active int64
	err := h.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ext_free_trial_usages u WHERE u.free_trial_id = ?
		AND EXISTS (SELECT 1 FROM services s WHERE s.id = u.service_id AND s.status IN ('active', 'suspended'))`, t.id).Scan(&active)
	return active < t.stock.Int64, err
}

func (h *Handlers) ineligibility(r *http.Request, t trialRow, user int64, inStock bool, cfg map[string]any) (*string, error) {
	ctx := r.Context()
	code := func(c string) (*string, error) { return &c, nil }

	var used int64
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ext_free_trial_usages WHERE free_trial_id = ? AND user_id = ?`, t.id, user).Scan(&used); err != nil {
		return nil, err
	}
	if used >= t.limitPerUser.Int64 {
		return code("used")
	}
	if !inStock {
		return code("out_of_stock")
	}
	if filterBool(cfg["require_email_verification"]) {
		var verified sql.NullTime
		if err := h.db.QueryRowContext(ctx, `SELECT email_verified_at FROM users WHERE id = ?`, user).Scan(&verified); err != nil {
			return nil, err
		}
		if !verified.Valid {
			return code("verify_email")
		}
	}
	ip := reqctx.ClientIP(ctx)
	if filterBool(cfg["enable_ip_limit"]) && ip != "" {
		limit := int64(3)
		if value, ok := cfg["max_trials_per_ip"]; ok && value != nil {
			s, _ := settings.PHPString(value)
			limit = phpInt(s)
		}
		if limit > 0 {
			var count int64
			if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ext_free_trial_usages WHERE ip_address = ?`, ip).Scan(&count); err != nil {
				return nil, err
			}
			if count >= limit {
				return code("ip_limit")
			}
		}
	}
	return nil, nil
}

func filterBool(value any) bool {
	s, ok := settings.PHPString(value)
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

func ptr(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
