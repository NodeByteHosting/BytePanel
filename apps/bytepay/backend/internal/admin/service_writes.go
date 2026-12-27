package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const serviceConfigMorph = `App\Models\ServiceConfig`

var (
	serviceColumns = []string{"status", "order_id", "product_id", "user_id", "currency_code", "quantity", "price", "plan_id", "coupon_id", "expires_at", "subscription_id", "billing_agreement_id"}
)

type serviceRow struct {
	status, currency               string
	order, product, user, quantity sql.NullInt64
	plan, coupon, agreement        sql.NullInt64
	price, expires, subscription   sql.NullString
	updated                        sql.NullString
}

func (s serviceRow) attrs() map[string]any {
	return map[string]any{
		"status": s.status, "order_id": nullInt(s.order), "product_id": nullInt(s.product), "user_id": nullInt(s.user), "currency_code": s.currency,
		"quantity": nullInt(s.quantity), "price": nullStringAny(s.price), "plan_id": nullInt(s.plan), "coupon_id": nullInt(s.coupon),
		"expires_at": nullStringAny(s.expires), "subscription_id": nullStringAny(s.subscription), "billing_agreement_id": nullInt(s.agreement),
	}
}

func (h *Handlers) loadService(r *http.Request, id int64) (serviceRow, error) {
	var s serviceRow
	err := h.db.QueryRowContext(r.Context(), `SELECT status, order_id, product_id, user_id, currency_code, quantity, price, plan_id, coupon_id,
		DATE_FORMAT(expires_at, '%Y-%m-%d %H:%i:%s'), subscription_id, billing_agreement_id, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM services WHERE id = ?`, id).
		Scan(&s.status, &s.order, &s.product, &s.user, &s.currency, &s.quantity, &s.price, &s.plan, &s.coupon, &s.expires, &s.subscription, &s.agreement, &s.updated)
	return s, err
}

type configChoice struct{ option, value int64 }

func (h *Handlers) validatedConfigs(w http.ResponseWriter, r *http.Request, product int64, items []phpstr.KeyValue) ([]configChoice, bool) {
	var out []configChoice
	index := map[int64]int{}
	for i, item := range items {
		obj := asObject(item.Value)
		option, _ := integerValue(field2(obj, "option_id"))
		value, _ := integerValue(field2(obj, "value_id"))
		var allowed bool
		if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM config_options o JOIN config_option_products cp ON cp.config_option_id = o.id
			JOIN config_options c ON c.parent_id = o.id WHERE o.id = ? AND o.parent_id IS NULL AND o.type IN ('select', 'radio', 'checkbox', 'slider') AND cp.product_id = ? AND c.id = ?)`,
			option, product, value).Scan(&allowed); err != nil {
			h.fail(w, err)
			return nil, false
		}
		if !allowed {
			laravel.WriteValidation(w, "configs."+strconv.Itoa(i)+".value_id", "That choice is not available for this product.")
			return nil, false
		}
		if at, seen := index[option]; seen {
			out[at].value = value
			continue
		}
		index[option] = len(out)
		out = append(out, configChoice{option: option, value: value})
	}
	return out, true
}

func (h *Handlers) UpdateService(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.services.update") {
		return
	}
	id, ok := h.findID(w, r, "service", "services", serviceMorph)
	if !ok {
		return
	}
	defer func() {
		if rec := recover(); rec != nil {
			if _, isUnsupported := rec.(unsupported); !isUnsupported {
				panic(rec)
			}
			reqctx.ToLaravel(w, r)
		}
	}()
	ctx := r.Context()
	current, err := h.loadService(r, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	next := map[string]any{}
	given := func(key string) (field, bool) {
		f := lookup(input, key)
		return f, f.present
	}
	if f, ok := given("status"); ok {
		if f.value == nil {
			errs.Add("status", "in", nil)
		} else {
			checkIn(errs, "status", f.value, false, serviceStatuses)
		}
		next["status"] = f.value
	}
	if f, ok := given("price"); ok {
		if f.value == nil {
			errs.Add("price", "numeric", nil)
		} else {
			checkNumeric(errs, "price", f.value, false)
		}
		next["price"] = phpValue(f.value)
	}
	if f, ok := given("expires_at"); ok {
		switch v := f.value.(type) {
		case nil:
			next["expires_at"] = nil
		case string:
			_, stored, valid := parseInputDate(v, h.location)
			if !valid {
				panic(unsupported{})
			}
			next["expires_at"] = stored
		default:
			panic(unsupported{})
		}
	}
	if f, ok := given("product_id"); ok {
		if f.value == nil {
			errs.Add("product_id", "integer", nil)
		}
		checkInteger(errs, "product_id", f.value, noLimit, noLimit)
		if f.value != nil && !h.existingID(w, r, errs, f, "product_id", "products") {
			return
		}
		next["product_id"] = phpValue(f.value)
	}
	if f, ok := given("plan_id"); ok {
		if f.value == nil {
			errs.Add("plan_id", "integer", nil)
		}
		checkInteger(errs, "plan_id", f.value, noLimit, noLimit)
		next["plan_id"] = phpValue(f.value)
	}
	if f, ok := given("currency_code"); ok {
		switch code := f.value.(type) {
		case string:
			if len([]rune(code)) != 3 {
				errs.Add("currency_code", "size.string", map[string]string{"size": "3"})
			}
			var exists bool
			if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM currencies WHERE code = ?)`, code).Scan(&exists); err != nil {
				h.fail(w, err)
				return
			}
			if !exists {
				errs.Add("currency_code", "exists", nil)
			}
		default:
			errs.Add("currency_code", "string", nil)
		}
		next["currency_code"] = f.value
	}
	if f, ok := given("quantity"); ok {
		if f.value == nil {
			errs.Add("quantity", "integer", nil)
		}
		checkInteger(errs, "quantity", f.value, 1, 1000)
		next["quantity"] = phpValue(f.value)
	}
	if f, ok := given("coupon_id"); ok {
		checkInteger(errs, "coupon_id", f.value, noLimit, noLimit)
		if f.value != nil && !h.existingID(w, r, errs, f, "coupon_id", "coupons") {
			return
		}
		next["coupon_id"] = phpValue(f.value)
	}
	if f, ok := given("billing_agreement_id"); ok {
		checkInteger(errs, "billing_agreement_id", f.value, noLimit, noLimit)
		if f.value != nil {
			agreement, valid := integerValue(f.value)
			exists := false
			if valid {
				if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM billing_agreements WHERE id = ? AND user_id = ?)`, agreement, current.user.Int64).Scan(&exists); err != nil {
					h.fail(w, err)
					return
				}
			}
			if !exists {
				errs.Add("billing_agreement_id", "exists", nil)
			}
		}
		next["billing_agreement_id"] = phpValue(f.value)
	}
	if f, ok := given("subscription_id"); ok {
		nullableString(errs, input, "subscription_id", 255)
		next["subscription_id"] = f.value
	}
	configsField, hasConfigs := given("configs")
	var configItems []phpstr.KeyValue
	if hasConfigs {
		list, isList := objectItems(configsField.value)
		if !isList {
			errs.Add("configs", "array", nil)
		}
		configItems = list
		for _, key := range []string{"option_id", "value_id"} {
			for _, item := range list {
				path := "configs." + item.Key + "." + key
				value := field2(asObject(item.Value), key)
				if value == nil {
					errs.AddWildcard(path, "required", nil)
					continue
				}
				checkInteger(errs, path, value, noLimit, noLimit)
			}
		}
	}
	recalculate := booleanField(errs, input, "recalculate_price", false)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	recalc, _ := laravelBool(recalculate)
	if recalc && h.pricing == nil {
		panic(unsupported{})
	}

	product := current.product.Int64
	if p, ok := integerValue(next["product_id"]); ok {
		product = p
	}
	_, productGiven := next["product_id"]
	_, planGiven := next["plan_id"]
	if productGiven || planGiven {
		plan := current.plan.Int64
		if p, ok := integerValue(next["plan_id"]); ok {
			plan = p
		}
		var found bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM plans WHERE id = ? AND priceable_type = ? AND priceable_id = ?)`, plan, productMorph, product).Scan(&found); err != nil {
			h.fail(w, err)
			return
		}
		if !found {
			laravel.WriteValidation(w, "plan_id", "Pick a plan that belongs to this product.")
			return
		}
		next["plan_id"] = plan
	}
	var configs []configChoice
	if hasConfigs {
		if configs, ok = h.validatedConfigs(w, r, product, configItems); !ok {
			return
		}
	}

	t, err := h.beginInvoiceTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	attrs := current.attrs()
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	old := map[string]any{}
	var sets []string
	var args []any
	for _, column := range serviceColumns {
		value, given := next[column]
		if !given {
			continue
		}
		original := attrs[column]
		same := sameRaw(value, original)
		if column == "expires_at" {
			same = value == original
		}
		if same {
			continue
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: original})
		newValues = append(newValues, phpstr.KeyValue{Key: column, Value: value})
		old[column] = original
		sets = append(sets, "`"+column+"` = ?")
		args = append(args, value)
	}
	now := nowIn(h.location)
	if len(sets) > 0 {
		sets = append(sets, "updated_at = ?")
		args = append(args, now, id)
		if _, err := t.tx.ExecContext(ctx, "UPDATE services SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := t.audit(audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
			h.fail(w, err)
			return
		}
		old["updated_at"] = nullStringAny(current.updated)
		t.event(serviceMorph, id, "updated", old, nil)
	}
	if hasConfigs {
		if _, err := t.tx.ExecContext(ctx, `DELETE FROM service_configs WHERE configurable_type = ? AND configurable_id = ?`, serviceMorph, id); err != nil {
			h.fail(w, err)
			return
		}
		for _, c := range configs {
			res, err := t.tx.ExecContext(ctx, `INSERT INTO service_configs (config_option_id, config_value_id, configurable_id, configurable_type, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
				c.option, c.value, id, serviceMorph, now, now)
			if err != nil {
				h.fail(w, err)
				return
			}
			configID, err := res.LastInsertId()
			if err != nil {
				h.fail(w, err)
				return
			}
			if err := t.audit(audit.Entry{Event: "created", AuditableType: serviceConfigMorph, AuditableID: configID, New: phpstr.OrderedObject{
				{Key: "config_option_id", Value: c.option}, {Key: "config_value_id", Value: c.value}, {Key: "configurable_id", Value: id},
				{Key: "configurable_type", Value: serviceMorph}, {Key: "id", Value: configID},
			}}); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	if recalc {
		if err := h.recalculateServicePrice(r, id); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.writeService(w, r, id, http.StatusOK)
}

func (h *Handlers) recalculateServicePrice(r *http.Request, id int64) error {
	ctx := r.Context()
	price, err := h.pricing.ServicePrice(ctx, id)
	if err != nil {
		return err
	}
	current, err := h.loadService(r, id)
	if err != nil {
		return err
	}
	if sameRaw(price, nullStringAny(current.price)) {
		return nil
	}
	t, err := h.beginInvoiceTx(r)
	if err != nil {
		return err
	}
	defer t.tx.Rollback()
	if _, err := t.tx.ExecContext(ctx, `UPDATE services SET price = ?, updated_at = ? WHERE id = ?`, price, nowIn(h.location), id); err != nil {
		return err
	}
	if err := t.audit(audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "price", Value: nullStringAny(current.price)}}, New: phpstr.OrderedObject{{Key: "price", Value: price}}}); err != nil {
		return err
	}
	t.event(serviceMorph, id, "updated", map[string]any{"price": nullStringAny(current.price), "updated_at": nullStringAny(current.updated)}, nil)
	return t.commit()
}

func (h *Handlers) DestroyService(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.services.delete") {
		return
	}
	id, ok := h.findID(w, r, "service", "services", serviceMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	terminate := booleanField(errs, input, "terminate", false)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	current, err := h.loadService(r, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	var note any
	if b, _ := laravelBool(terminate); b && current.status != "pending" && current.status != "cancelled" {
		var server sql.NullInt64
		if err := h.db.QueryRowContext(ctx, `SELECT server_id FROM products WHERE id = ?`, current.product.Int64).Scan(&server); err != nil && err != sql.ErrNoRows {
			h.fail(w, err)
			return
		}
		if server.Valid && server.Int64 != 0 {
			if h.lifecycle == nil {
				reqctx.ToLaravel(w, r)
				return
			}
			s, err := h.lifecycle.Load(ctx, id)
			if err != nil {
				h.fail(w, err)
				return
			}
			_, err = h.lifecycle.Run(ctx, r, adminRecorder{h}, s, "terminateServer")
			switch {
			case errors.Is(err, servers.ErrNotPorted):
				reqctx.ToLaravel(w, r)
				return
			case errors.Is(err, servers.ErrNoServer):
				note = "The service was deleted but the server could not be removed: No server assigned to this product"
			case err != nil:
				h.log.Error("terminating server before delete failed", "service", id, "error", err)
				note = "The service was deleted but the server could not be removed: " + err.Error()
			}
		}
	}
	var created sql.NullString
	var label sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), label FROM services WHERE id = ?`, id).Scan(&created, &label); err != nil {
		h.fail(w, err)
		return
	}
	t, err := h.beginInvoiceTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	now := nowIn(h.location)
	if _, err := t.tx.ExecContext(ctx, `UPDATE invoices i JOIN invoice_items ii ON ii.invoice_id = i.id SET i.status = 'cancelled', i.updated_at = ?
		WHERE ii.reference_id = ? AND ii.reference_type = ? AND i.status = 'pending'`, now, id, serviceMorph); err != nil {
		h.fail(w, err)
		return
	}
	for _, q := range []string{
		`DELETE FROM service_configs WHERE configurable_type = ? AND configurable_id = ?`,
		`DELETE FROM properties WHERE model_type = ? AND model_id = ?`,
	} {
		if _, err := t.tx.ExecContext(ctx, q, serviceMorph, id); err != nil {
			h.fail(w, err)
			return
		}
	}
	if _, err := t.tx.ExecContext(ctx, `DELETE FROM service_cancellations WHERE service_id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := t.tx.ExecContext(ctx, `DELETE FROM services WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	attrs := current.attrs()
	old := phpstr.OrderedObject{{Key: "id", Value: id}}
	for _, column := range []string{"status", "order_id", "product_id", "user_id", "currency_code", "quantity", "price", "plan_id", "coupon_id", "expires_at", "subscription_id", "billing_agreement_id"} {
		old = append(old, phpstr.KeyValue{Key: column, Value: attrs[column]})
	}
	old = append(old, phpstr.KeyValue{Key: "label", Value: nullStringAny(label)})
	if err := t.audit(audit.Entry{Event: "deleted", AuditableType: serviceMorph, AuditableID: id, Old: old}); err != nil {
		h.fail(w, err)
		return
	}
	bridgeOld := map[string]any{"created_at": nullStringAny(created), "updated_at": nullStringAny(current.updated), "label": nullStringAny(label)}
	for k, v := range attrs {
		bridgeOld[k] = v
	}
	t.event(serviceMorph, id, "deleted", bridgeOld, nil)
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"note": note}})
}
