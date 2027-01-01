package admin

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const optionSummarySelect = `SELECT o.id, o.name, o.env_variable, o.type, o.hidden, o.upgradable, o.sort, o.description,
	(SELECT COUNT(*) FROM config_option_products cp JOIN products p ON p.id = cp.product_id WHERE cp.config_option_id = o.id),
	(SELECT COUNT(*) FROM config_options ch WHERE ch.parent_id = o.id)
	FROM config_options o`

type optionSummary struct {
	data        map[string]any
	description sql.NullString
}

func (h *Handlers) scanOptions(ctx context.Context, query string, args []any) ([]optionSummary, error) {
	var out []optionSummary
	err := h.each(ctx, query, args, func(rows *sql.Rows) error {
		var id, products, children int64
		var name string
		var env, kind, description sql.NullString
		var hidden, upgradable bool
		var sort sql.NullInt64
		if err := rows.Scan(&id, &name, &env, &kind, &hidden, &upgradable, &sort, &description, &products, &children); err != nil {
			return err
		}
		out = append(out, optionSummary{description: description, data: map[string]any{
			"id": id, "name": name, "env_variable": nullString(env), "type": nullString(kind), "hidden": hidden,
			"upgradable": upgradable, "sort": nullInt(sort), "products_count": products, "children_count": children,
		}})
		return nil
	})
	return out, err
}

func (h *Handlers) ConfigOptions(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.config_options.viewAny") {
		return
	}
	ctx := r.Context()
	errs := validate.New(ctx)
	search, _ := errs.String("search", r.URL.Query(), 255)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	where := ` WHERE o.parent_id IS NULL`
	var args []any
	if settings.Truthy(search) {
		pattern := like(search)
		where += ` AND (o.name LIKE ? OR o.env_variable LIKE ?)`
		args = append(args, pattern, pattern)
	}
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM config_options o`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	options, err := h.scanOptions(ctx, optionSummarySelect+where+` ORDER BY o.sort, o.name LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset()))
	if err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	for _, o := range options {
		out = append(out, o.data)
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

func (h *Handlers) ConfigOptionOptions(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.config_options.viewAny") {
		return
	}
	ctx := r.Context()
	products := []map[string]any{}
	if err := h.each(ctx, `SELECT p.id, p.name, c.name FROM products p LEFT JOIN categories c ON c.id = p.category_id ORDER BY p.name`, nil, func(rows *sql.Rows) error {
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
	currencies := []map[string]any{}
	if err := h.each(ctx, `SELECT code, prefix, suffix FROM currencies ORDER BY code`, nil, func(rows *sql.Rows) error {
		var code string
		var prefix, suffix sql.NullString
		if err := rows.Scan(&code, &prefix, &suffix); err != nil {
			return err
		}
		currencies = append(currencies, map[string]any{"code": code, "prefix": nullString(prefix), "suffix": nullString(suffix)})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"products": products, "currencies": currencies, "default_currency": h.setting(ctx, "default_currency")}})
}

func (h *Handlers) ConfigOption(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.config_options.viewAny") {
		return
	}
	raw := r.PathValue("option")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\ConfigOption] `+raw, "")
		return
	}
	h.writeConfigOption(w, r, id, http.StatusOK)
}

func (h *Handlers) writeConfigOption(w http.ResponseWriter, r *http.Request, id int64, status int) {
	if !authorize(w, r, "admin.config_options.viewAny") {
		return
	}
	ctx := r.Context()
	found, err := h.scanOptions(ctx, optionSummarySelect+` WHERE o.parent_id IS NULL AND o.id = ?`, []any{id})
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(found) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\ConfigOption] `+strconv.FormatInt(id, 10), "")
		return
	}
	data := found[0].data
	data["description"] = nullString(found[0].description)

	productIDs := []int64{}
	if err := h.each(ctx, `SELECT p.id FROM config_option_products cp JOIN products p ON p.id = cp.product_id WHERE cp.config_option_id = ? ORDER BY cp.id`, []any{id}, func(rows *sql.Rows) error {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			return err
		}
		productIDs = append(productIDs, pid)
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	data["product_ids"] = productIDs

	var services int64
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM service_configs WHERE config_option_id = ?`, id).Scan(&services); err != nil {
		h.fail(w, err)
		return
	}
	data["services_count"] = services

	children := []map[string]any{}
	if err := h.each(ctx,
		`SELECT c.id, c.name, c.env_variable, (SELECT COUNT(*) FROM service_configs sc WHERE sc.config_value_id = c.id) FROM config_options c WHERE c.parent_id = ? ORDER BY c.sort, c.id`,
		[]any{id}, func(rows *sql.Rows) error {
			var cid, used int64
			var name string
			var env sql.NullString
			if err := rows.Scan(&cid, &name, &env, &used); err != nil {
				return err
			}
			children = append(children, map[string]any{"id": cid, "name": name, "env_variable": nullString(env), "services_count": used})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	for _, child := range children {
		plans, err := h.presentPlans(ctx, `App\Models\ConfigOption`, child["id"].(int64))
		if err != nil {
			h.fail(w, err)
			return
		}
		child["plans"] = plans
	}
	data["children"] = children
	laravel.WriteJSON(w, status, map[string]any{"data": data})
}

func (h *Handlers) presentPlans(ctx context.Context, morph string, owner int64) ([]map[string]any, error) {
	plans := []map[string]any{}
	index := map[int64]map[string]any{}
	var ids []any
	if err := h.each(ctx, `SELECT id, name, type, billing_period, billing_unit FROM plans WHERE priceable_type = ? AND priceable_id = ? ORDER BY sort, id`, []any{morph, owner}, func(rows *sql.Rows) error {
		var id int64
		var name, unit sql.NullString
		var kind string
		var period sql.NullInt64
		if err := rows.Scan(&id, &name, &kind, &period, &unit); err != nil {
			return err
		}
		plan := map[string]any{"id": id, "name": nullString(name), "type": kind, "billing_period": nullInt(period), "billing_unit": nullString(unit), "services_count": 0, "prices": []map[string]any{}}
		plans = append(plans, plan)
		index[id] = plan
		ids = append(ids, id)
		return nil
	}); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return plans, nil
	}
	err := h.each(ctx, `SELECT plan_id, currency_code, price, setup_fee FROM prices WHERE plan_id IN (`+placeholders(len(ids))+`) ORDER BY id`, ids, func(rows *sql.Rows) error {
		var planID int64
		var code, price string
		var setup sql.NullString
		if err := rows.Scan(&planID, &code, &price, &setup); err != nil {
			return err
		}
		plan := index[planID]
		plan["prices"] = append(plan["prices"].([]map[string]any), map[string]any{"currency_code": code, "price": price, "setup_fee": nullString(setup)})
		return nil
	})
	return plans, err
}
