package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const trialModel = `Paymenter\Extensions\Others\FreeTrial\Models\FreeTrial`

var trialColumns = []string{"name", "slug", "description", "product_id", "plan_id", "duration", "duration_unit", "limit_per_user", "stock", "enabled", "show_to_guests", "activation_method", "sort"}

func (h *Handlers) trialPermission(w http.ResponseWriter, r *http.Request, permission string) bool {
	return h.extensionGate(w, r, "FreeTrial") && authorize(w, r, "extensions.Others.FreeTrial."+permission)
}

func (h *Handlers) readTrial(w http.ResponseWriter, r *http.Request, ignore int64) (map[string]any, bool) {
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	name := requiredString(errs, input, "name", 255)
	slug := nullableString(errs, input, "slug", 255)
	if s, ok := slug.value.(string); ok {
		if !alphaDash.MatchString(s) {
			errs.Add("slug", "alpha_dash", nil)
		}
		var taken bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ext_free_trials WHERE slug = ? AND id != ?)`, s, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return nil, false
		}
		if taken {
			errs.Add("slug", "unique", nil)
		}
	}
	description := nullableString(errs, input, "description", 65535)
	required := func(key string, min, max int64) (field, bool) {
		f := lookup(input, key)
		if f.value == nil {
			errs.Add(key, "required", nil)
			return f, true
		}
		return nullableInteger(errs, input, key, min, max)
	}
	product, ok := required("product_id", noLimit, noLimit)
	if !ok {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	if product.value != nil && !h.existingID(w, r, errs, product, "product_id", "products") {
		return nil, false
	}
	plan, ok1 := required("plan_id", noLimit, noLimit)
	duration, ok2 := required("duration", 1, 100000)
	unit := requiredIn(errs, input, "duration_unit", []string{"minute", "hour", "day"})
	limit, ok3 := required("limit_per_user", 1, 1000)
	stock, ok4 := nullableInteger(errs, input, "stock", 0, 1000000)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	enabled := booleanField(errs, input, "enabled", true)
	guests := booleanField(errs, input, "show_to_guests", false)
	method := requiredIn(errs, input, "activation_method", []string{"immediate", "manual"})
	sort, ok := nullableInteger(errs, input, "sort", 0, 255)
	if !ok {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}

	productID, _ := integerValue(product.value)
	planID, _ := integerValue(plan.value)
	var owner sql.NullInt64
	var morph sql.NullString
	err := h.db.QueryRowContext(ctx, `SELECT priceable_id, priceable_type FROM plans WHERE id = ?`, planID).Scan(&owner, &morph)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return nil, false
	}
	if err != nil || owner.Int64 != productID || morph.String != `App\Models\Product` {
		laravel.WriteValidation(w, "plan_id", "Pick a plan that belongs to the chosen product.")
		return nil, false
	}

	var slugValue any
	if s := slug.text(); s != "" {
		slugValue = strings.ToLower(s)
	}
	enabledValue, _ := laravelBool(enabled)
	guestsValue, _ := laravelBool(guests)
	return map[string]any{
		"name": name.text(), "slug": slugValue, "description": description.value, "product_id": phpValue(product.value), "plan_id": phpValue(plan.value),
		"duration": phpValue(duration.value), "duration_unit": unit.text(), "limit_per_user": phpValue(limit.value), "stock": phpValue(stock.value),
		"enabled": enabledValue, "show_to_guests": guestsValue, "activation_method": method.text(), "sort": phpValue(sort.value),
	}, true
}

func (h *Handlers) respondTrial(w http.ResponseWriter, r *http.Request, id int64, values map[string]any, status int) {
	var name string
	var slug, description, productName, planName, unit, method sql.NullString
	var productID, planID, stock sql.NullInt64
	var duration, limit int64
	var enabled, guests bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT t.name, t.slug, t.description, p.id, p.name, pl.id, pl.name, t.duration, t.duration_unit, t.limit_per_user, t.stock,
		t.enabled, t.show_to_guests, t.activation_method
		FROM ext_free_trials t LEFT JOIN products p ON p.id = t.product_id LEFT JOIN plans pl ON pl.id = t.plan_id WHERE t.id = ?`, id).
		Scan(&name, &slug, &description, &productID, &productName, &planID, &planName, &duration, &unit, &limit, &stock, &enabled, &guests, &method); err != nil {
		h.fail(w, err)
		return
	}
	var product, plan any
	if productID.Valid {
		product = map[string]any{"id": productID.Int64, "name": productName.String}
	}
	if planID.Valid {
		plan = map[string]any{"id": planID.Int64, "name": nullString(planName)}
	}
	activation := "immediate"
	if method.Valid {
		activation = method.String
	}
	laravel.WriteJSON(w, status, map[string]any{"data": map[string]any{
		"id": id, "name": name, "slug": nullString(slug), "description": nullString(description), "product": product, "plan": plan,
		"duration": duration, "duration_unit": nullString(unit), "limit_per_user": limit, "stock": nullInt(stock),
		"enabled": enabled, "show_to_guests": guests, "activation_method": activation, "sort": values["sort"],
		"usages_count": 0, "active_count": 0,
	}})
}

func (h *Handlers) StoreTrial(w http.ResponseWriter, r *http.Request) {
	if !h.trialPermission(w, r, "create") {
		return
	}
	values, ok := h.readTrial(w, r, 0)
	if !ok {
		return
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	columns := append(slicesClone(trialColumns), "updated_at", "created_at")
	args := make([]any, 0, len(columns))
	for _, c := range trialColumns {
		args = append(args, values[c])
	}
	args = append(args, now, now)
	res, err := h.db.ExecContext(r.Context(), "INSERT INTO ext_free_trials ("+joinColumns(columns)+") VALUES ("+placeholders(len(columns))+")", args...)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	h.respondTrial(w, r, id, values, http.StatusCreated)
}

func (h *Handlers) UpdateTrial(w http.ResponseWriter, r *http.Request) {
	if !h.trialPermission(w, r, "update") {
		return
	}
	id, ok := h.findID(w, r, "trial", "ext_free_trials", trialModel)
	if !ok {
		return
	}
	values, ok := h.readTrial(w, r, id)
	if !ok {
		return
	}
	sets := make([]string, 0, len(trialColumns)+1)
	args := make([]any, 0, len(trialColumns)+2)
	for _, c := range trialColumns {
		sets = append(sets, "`"+c+"` = ?")
		args = append(args, values[c])
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, time.Now().In(h.location).Truncate(time.Second), id)
	if _, err := h.db.ExecContext(r.Context(), "UPDATE ext_free_trials SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
		h.fail(w, err)
		return
	}
	h.respondTrial(w, r, id, values, http.StatusOK)
}

func (h *Handlers) DestroyTrial(w http.ResponseWriter, r *http.Request) {
	if !h.trialPermission(w, r, "delete") {
		return
	}
	id, ok := h.findID(w, r, "trial", "ext_free_trials", trialModel)
	if !ok {
		return
	}
	if _, err := h.db.ExecContext(r.Context(), `DELETE FROM ext_free_trials WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}

func slicesClone(s []string) []string {
	return append([]string(nil), s...)
}
