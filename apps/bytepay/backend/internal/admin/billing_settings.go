package admin

import (
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/pricing"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var currencyFormats = []string{"1.000,00", "1,000.00", "1 000,00", "1 000.00"}

func (h *Handlers) Currencies(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.currencies.viewAny") {
		return
	}
	ctx := r.Context()
	defaultCurrency := h.setting(ctx, "default_currency")
	defaultCode, isString := defaultCurrency.(string)
	list := []map[string]any{}
	if err := h.each(ctx,
		`SELECT c.code, c.name, c.prefix, c.suffix, c.format, (SELECT COUNT(*) FROM services s WHERE s.currency_code = c.code) FROM currencies c ORDER BY c.code`, nil,
		func(rows *sql.Rows) error {
			var code string
			var name, prefix, suffix, format sql.NullString
			var services int64
			if err := rows.Scan(&code, &name, &prefix, &suffix, &format, &services); err != nil {
				return err
			}
			currency := &money.Currency{Code: code, Prefix: prefix.String, Suffix: suffix.String, Format: format.String}
			list = append(list, map[string]any{
				"code": code, "name": nullString(name), "prefix": nullString(prefix), "suffix": nullString(suffix), "format": nullString(format),
				"example": money.Make(1234.5, currency).Formatted, "services_count": services, "default": isString && code == defaultCode,
			})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"currencies": list, "formats": currencyFormats, "default_currency": defaultCurrency}})
}

func (h *Handlers) TaxRates(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tax_rates.viewAny") {
		return
	}
	ctx := r.Context()
	names := map[string]string{"all": "All countries"}
	countries := []map[string]string{{"code": "all", "name": "All countries"}}
	for _, pair := range pricing.Countries() {
		if pair[0] == "" {
			continue
		}
		if _, ok := names[pair[0]]; ok {
			continue
		}
		names[pair[0]] = pair[1]
		countries = append(countries, map[string]string{"code": pair[0], "name": pair[1]})
	}
	rates := []map[string]any{}
	if err := h.each(ctx, `SELECT id, name, rate, country FROM tax_rates ORDER BY country`, nil, func(rows *sql.Rows) error {
		var id int64
		var name, rate, country string
		if err := rows.Scan(&id, &name, &rate, &country); err != nil {
			return err
		}
		countryName := country
		if n, ok := names[country]; ok {
			countryName = n
		}
		rates = append(rates, map[string]any{"id": id, "name": name, "rate": parse(rate), "country": country, "country_name": countryName})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"tax_rates": rates, "countries": countries,
		"enabled": settings.Truthy(h.setting(ctx, "tax_enabled")), "type": h.setting(ctx, "tax_type"),
	}})
}

type couponRow struct {
	id                  int64
	code, kind          string
	value               sql.NullFloat64
	appliesTo           sql.NullString
	recurring, maxUses  sql.NullInt64
	maxUsesPerUser      sql.NullInt64
	startsAt, expiresAt sql.NullTime
	uses, productsCount int64
}

const couponSelect = `SELECT c.id, c.code, c.type, c.value, c.applies_to, c.recurring, c.max_uses, c.max_uses_per_user, c.starts_at, c.expires_at,
	(SELECT COUNT(*) FROM services s WHERE s.coupon_id = c.id), (SELECT COUNT(*) FROM coupon_products cp WHERE cp.coupon_id = c.id)
	FROM coupons c`

func (h *Handlers) scanCoupons(r *http.Request, query string, args []any) ([]couponRow, error) {
	var out []couponRow
	err := h.each(r.Context(), query, args, func(rows *sql.Rows) error {
		var c couponRow
		if err := rows.Scan(&c.id, &c.code, &c.kind, &c.value, &c.appliesTo, &c.recurring, &c.maxUses, &c.maxUsesPerUser, &c.startsAt, &c.expiresAt, &c.uses, &c.productsCount); err != nil {
			return err
		}
		out = append(out, c)
		return nil
	})
	return out, err
}

func (h *Handlers) presentCoupon(c couponRow) map[string]any {
	now := time.Now().In(h.location)
	date := func(t sql.NullTime) *string {
		if !t.Valid {
			return nil
		}
		s := t.Time.In(h.location).Format("2006-01-02")
		return &s
	}
	appliesTo := "all"
	if c.appliesTo.Valid {
		appliesTo = c.appliesTo.String
	}
	var value any
	if c.value.Valid {
		value = c.value.Float64
	}
	active := !c.startsAt.Valid || c.startsAt.Time.Before(now)
	if c.expiresAt.Valid {
		e := c.expiresAt.Time.In(h.location)
		end := time.Date(e.Year(), e.Month(), e.Day(), 23, 59, 59, 999999000, h.location)
		active = active && end.After(now)
	}
	active = active && (!c.maxUses.Valid || c.maxUses.Int64 == 0 || c.uses < c.maxUses.Int64)
	return map[string]any{
		"id": c.id, "code": c.code, "type": c.kind, "value": value, "applies_to": appliesTo,
		"recurring": nullInt(c.recurring), "max_uses": nullInt(c.maxUses), "max_uses_per_user": nullInt(c.maxUsesPerUser),
		"starts_at": date(c.startsAt), "expires_at": date(c.expiresAt), "uses": c.uses, "products_count": c.productsCount, "active": active,
	}
}

func (h *Handlers) Coupons(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.coupons.viewAny") {
		return
	}
	ctx := r.Context()
	errs := validate.New(ctx)
	search, _ := errs.String("search", r.URL.Query(), 255)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	where := ` WHERE 1 = 1`
	var args []any
	if settings.Truthy(search) {
		where += ` AND c.code LIKE ?`
		args = append(args, like(search))
	}
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM coupons c`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	rows, err := h.scanCoupons(r, couponSelect+where+` ORDER BY c.id DESC LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset()))
	if err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	for _, c := range rows {
		out = append(out, h.presentCoupon(c))
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

func (h *Handlers) Coupon(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.coupons.viewAny") {
		return
	}
	ctx := r.Context()
	raw := r.PathValue("coupon")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Coupon] `+raw, "")
		return
	}
	rows, err := h.scanCoupons(r, couponSelect+` WHERE c.id = ?`, []any{id})
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(rows) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Coupon] `+strconv.FormatInt(id, 10), "")
		return
	}
	data := h.presentCoupon(rows[0])
	ids := []int64{}
	if err := h.each(ctx, `SELECT cp.product_id FROM coupon_products cp JOIN products p ON p.id = cp.product_id WHERE cp.coupon_id = ? ORDER BY cp.id`, []any{id}, func(rows *sql.Rows) error {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			return err
		}
		ids = append(ids, pid)
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	data["product_ids"] = ids
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (h *Handlers) CouponOptions(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.coupons.viewAny") {
		return
	}
	ctx := r.Context()
	products := []map[string]any{}
	if err := h.each(ctx, `SELECT p.id, p.name, c.name FROM products p LEFT JOIN categories c ON c.id = p.category_id ORDER BY p.category_id, p.name`, nil, func(rows *sql.Rows) error {
		var id int64
		var name string
		var category sql.NullString
		if err := rows.Scan(&id, &name, &category); err != nil {
			return err
		}
		products = append(products, map[string]any{"id": id, "name": name, "category": nullString(category)})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"products": products, "default_currency": h.setting(ctx, "default_currency")}})
}
