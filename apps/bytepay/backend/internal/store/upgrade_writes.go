package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/invoicing"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const upgradeMorph = `App\Models\ServiceUpgrade`

func looseValue(value any) string {
	switch v := value.(type) {
	case int64:
		return strconv.FormatInt(v, 10)
	case json.Number:
		return v.String()
	case string:
		return v
	case bool:
		if v {
			return "1"
		}
		return ""
	case nil:
		return ""
	}
	return "\x00"
}

func upgradeUnavailable(w http.ResponseWriter, message string) {
	laravel.WriteError(w, http.StatusUnprocessableEntity, message, "upgrade_unavailable")
}

func (h *Handlers) RequestUpgrade(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	raw := r.PathValue("service")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Service] `+raw, "")
		return
	}
	svc, err := h.upgradeService(ctx, user, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if svc == nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Service] `+strconv.FormatInt(id, 10), "")
		return
	}

	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	productValue, _ := laravel.Field(input, "product_id")
	requested, requestedOK := intField(productValue)
	switch {
	case productValue == nil:
		errs.Add("product_id", "required", nil)
	case !requestedOK:
		errs.Add("product_id", "integer", nil)
	}
	submitted := phpstr.OrderedObject{}
	if v, has := laravel.Field(input, "config_options"); has {
		switch t := v.(type) {
		case phpstr.OrderedObject:
			submitted = t
		case []any:
			for i, item := range t {
				submitted = append(submitted, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
			}
		default:
			errs.Add("config_options", "array", nil)
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	current, err := h.loadProducts(ctx, []int64{svc.productID})
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(current) == 0 {
		h.fail(w, errors.New("service product missing"))
		return
	}
	upgrades, err := h.productUpgrades(ctx, svc)
	if err != nil {
		h.fail(w, err)
		return
	}
	targets := []*product{current[0]}
	seen := map[int64]bool{current[0].id: true}
	for _, p := range upgrades {
		if !seen[p.id] {
			seen[p.id] = true
			targets = append(targets, p)
		}
	}
	var chosen *product
	for _, t := range targets {
		if t.id == requested {
			chosen = t
			break
		}
	}
	if chosen == nil {
		laravel.WriteValidation(w, "product_id", lang.T(ctx, "Invalid upgrade.", nil))
		return
	}

	currentOptions, err := h.upgradableOptions(ctx, svc.productID)
	if err != nil {
		h.fail(w, err)
		return
	}
	var pending bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM service_upgrades WHERE service_id = ? AND status = 'pending')`, svc.id).Scan(&pending); err != nil {
		h.fail(w, err)
		return
	}
	if !((len(upgrades) > 0 || len(currentOptions) > 0) && svc.status == "active" && !pending) {
		upgradeUnavailable(w, lang.T(ctx, "This service is not upgradable.", nil))
		return
	}

	options := currentOptions
	if chosen.id != svc.productID {
		if options, err = h.upgradableOptions(ctx, chosen.id); err != nil {
			h.fail(w, err)
			return
		}
	}
	childIDs := []int64{}
	for _, o := range options {
		for _, c := range o.children {
			childIDs = append(childIDs, c.ID)
		}
	}
	for _, c := range svc.configs {
		if c.valueID.Valid {
			childIDs = append(childIDs, c.valueID.Int64)
		}
	}
	childPlans, err := h.plans(ctx, optionMorph, unique(childIDs))
	if err != nil {
		h.fail(w, err)
		return
	}
	productPlans := map[int64][]*plan{current[0].id: current[0].plans, chosen.id: chosen.plans}
	pr, err := h.pricing(ctx, productPlans, childPlans)
	if err != nil {
		h.fail(w, err)
		return
	}
	pl := pr.planFor(chosen.plans, svc)
	if pl == nil {
		upgradeUnavailable(w, lang.T(ctx, "Invalid upgrade.", nil))
		return
	}

	currentValues := map[int64]sql.NullInt64{}
	for _, c := range svc.configs {
		currentValues[c.optionID] = c.valueID
	}
	selected := laravel.Object{}
	for _, o := range options {
		key := strconv.FormatInt(o.id, 10)
		value, _ := laravel.Field(submitted, key)
		if value == nil {
			if v, ok := currentValues[o.id]; ok && v.Valid {
				value = v.Int64
			} else if len(o.children) > 0 {
				value = o.children[0].ID
			}
		}
		switch value.(type) {
		case nil, string, json.Number, int64:
		default:
			reqctx.ToLaravel(w, r)
			return
		}
		selected = append(selected, laravel.Pair{Key: key, Value: phpJSONValue(value)})
	}
	if chosen.id == svc.productID {
		unchanged := true
		filtered := map[string]string{}
		for _, o := range options {
			if v, ok := currentValues[o.id]; ok {
				filtered[strconv.FormatInt(o.id, 10)] = looseValue(nullableInt(v))
			}
		}
		if len(filtered) != len(selected) {
			unchanged = false
		}
		for _, p := range selected {
			if prev, ok := filtered[p.Key]; !ok || prev != looseValue(p.Value) {
				unchanged = false
			}
		}
		if unchanged {
			upgradeUnavailable(w, lang.T(ctx, "You have not changed anything. Please select a different product or change the configuration options.", nil))
			return
		}
	}

	total, err := h.upgradeQuote(ctx, pr, svc, current[0], chosen, options, selected, childPlans)
	if err != nil {
		h.fail(w, err)
		return
	}
	if total <= 0 && h.complete == nil {
		reqctx.ToLaravel(w, r)
		return
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT id FROM services WHERE id = ? FOR UPDATE`, svc.id); err != nil {
		h.fail(w, err)
		return
	}
	c := &checkoutTx{h: h, r: r, tx: tx, actor: user}
	upgradeID, err := c.create("service_upgrades", upgradeMorph, phpstr.OrderedObject{
		{Key: "service_id", Value: svc.id}, {Key: "product_id", Value: chosen.id}, {Key: "plan_id", Value: pl.ID},
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, o := range options {
		var value any
		for _, p := range selected {
			if p.Key == strconv.FormatInt(o.id, 10) {
				value = p.Value
			}
		}
		valid := false
		for _, child := range o.children {
			valid = valid || looseValue(value) == strconv.FormatInt(child.ID, 10)
		}
		if !valid {
			continue
		}
		values := phpstr.OrderedObject{
			{Key: "config_option_id", Value: o.id}, {Key: "config_value_id", Value: value},
			{Key: "configurable_id", Value: upgradeID}, {Key: "configurable_type", Value: upgradeMorph},
		}
		configID, err := c.insert("service_configs", values, true)
		if err != nil {
			h.fail(w, err)
			return
		}
		if err := c.audit(auditCreated(configMorph, configID, values)); err != nil {
			h.fail(w, err)
			return
		}
	}

	if total <= 0 {
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
		h.events.Fire(ctx, h.origin(r), c.events...)
		if err := h.complete(ctx, r, upgradeID); err != nil {
			h.fail(w, err)
			return
		}
		var credited any
		if total < 0 && h.creditsOnDowngrade(ctx) {
			if err := h.creditDowngrade(r, user, svc.currency, -total); err != nil {
				h.fail(w, err)
				return
			}
			currencies, err := money.LoadCurrencies(ctx, h.db, []string{svc.currency})
			if err != nil {
				h.fail(w, err)
				return
			}
			credited = money.Make(-total, currencies[svc.currency])
		}
		laravel.WriteJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"status": "completed", "invoice_id": nil, "credited": credited}})
		return
	}

	now := time.Now().In(h.location)
	invoiceValues := phpstr.OrderedObject{
		{Key: "currency_code", Value: svc.currency}, {Key: "status", Value: "pending"},
		{Key: "due_at", Value: now.AddDate(0, 0, 7).Format("2006-01-02 15:04:05")}, {Key: "user_id", Value: svc.userID},
	}
	if !settings.Truthy(h.setting(ctx, "invoice_proforma")) {
		number, err := invoicing.NextNumber(ctx, tx, func(key string) any { return h.setting(ctx, key) }, h.location, c.audit)
		if err != nil {
			h.fail(w, err)
			return
		}
		invoiceValues = append(invoiceValues, phpstr.KeyValue{Key: "number", Value: number})
	}
	invoiceID, err := c.create("invoices", invoiceMorph, invoiceValues)
	if err != nil {
		h.fail(w, err)
		return
	}
	if _, err := tx.ExecContext(ctx, `UPDATE service_upgrades SET invoice_id = ?, updated_at = ? WHERE id = ?`, invoiceID, h.now(), upgradeID); err != nil {
		h.fail(w, err)
		return
	}
	if err := c.audit(auditUpdated(upgradeMorph, upgradeID, "invoice_id", nil, invoiceID)); err != nil {
		h.fail(w, err)
		return
	}
	c.events = append(c.events, bridgeUpdated(upgradeMorph, upgradeID, map[string]any{"invoice_id": nil}, &c.actor))
	if _, err := c.create("invoice_items", invoiceItemMorph, phpstr.OrderedObject{
		{Key: "description", Value: "Upgrade " + current[0].name + " to " + chosen.name}, {Key: "price", Value: total}, {Key: "quantity", Value: int64(1)},
		{Key: "reference_id", Value: upgradeID}, {Key: "reference_type", Value: upgradeMorph}, {Key: "invoice_id", Value: invoiceID},
	}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.events.Fire(ctx, h.origin(r), c.events...)
	laravel.WriteJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"status": "invoiced", "invoice_id": invoiceID, "credited": nil}})
}

func nullableInt(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}

func (h *Handlers) WithUpgradeCompletion(complete func(ctx context.Context, r *http.Request, upgrade int64) error) *Handlers {
	h.complete = complete
	return h
}

func (h *Handlers) creditsOnDowngrade(ctx context.Context) bool {
	if value, ok := h.settings.Get(ctx, "credits_on_downgrade"); ok && value != nil {
		return settings.Truthy(value)
	}
	return true
}

func (h *Handlers) creditDowngrade(r *http.Request, user int64, currency string, amount float64) error {
	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c := &checkoutTx{h: h, r: r, tx: tx, actor: user}
	var id int64
	var current sql.NullString
	var updated sql.NullString
	var old any
	err = tx.QueryRowContext(ctx, `SELECT id, amount, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM credits WHERE user_id = ? AND currency_code = ? ORDER BY id LIMIT 1 FOR UPDATE`, user, currency).Scan(&id, &current, &updated)
	base := 0.0
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if id, err = c.create("credits", creditMorph, phpstr.OrderedObject{{Key: "currency_code", Value: currency}, {Key: "amount", Value: int64(0)}, {Key: "user_id", Value: user}}); err != nil {
			return err
		}
		old = int64(0)
		updated = sql.NullString{String: h.now().Format("2006-01-02 15:04:05"), Valid: true}
	case err != nil:
		return err
	default:
		if current.Valid {
			old = current.String
			base, _ = strconv.ParseFloat(current.String, 64)
		}
	}
	next := phpstr.Float(base + amount)
	if _, err := tx.ExecContext(ctx, `UPDATE credits SET amount = amount + ?, updated_at = ? WHERE id = ?`, amount, h.now(), id); err != nil {
		return err
	}
	if err := c.audit(audit.Entry{Event: "updated", AuditableType: creditMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "amount", Value: old}}, New: phpstr.OrderedObject{{Key: "amount", Value: next}}}); err != nil {
		return err
	}
	c.events = append(c.events, bridge.Event{Model: creditMorph, ID: id, Event: "updated", Old: map[string]any{"amount": old, "updated_at": updated.String}, UserID: &c.actor})
	if err := tx.Commit(); err != nil {
		return err
	}
	h.events.Fire(ctx, h.origin(r), c.events...)
	return nil
}
