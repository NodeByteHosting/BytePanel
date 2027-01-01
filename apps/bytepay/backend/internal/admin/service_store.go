package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var serviceConfigChoices = []string{"select", "radio", "checkbox", "slider"}

type storePlan struct {
	id     int64
	kind   string
	period int64
	unit   sql.NullString
}

func intRule(errs *validate.Errors, input phpstr.OrderedObject, key string, required bool, min, max *float64) (any, bool) {
	f := lookup(input, key)
	if !f.present || isBlank(f.value) {
		if required {
			errs.Add(key, "required", nil)
		}
		return nil, false
	}
	if _, ok := lgInteger(f.value); !ok {
		errs.Add(key, "integer", nil)
	}
	if n, ok := numericValue(f.value); ok {
		if min != nil && n < *min {
			errs.Add(key, "min.numeric", map[string]string{"min": phpLooseString(*min)})
		}
		if max != nil && n > *max {
			errs.Add(key, "max.numeric", map[string]string{"max": phpLooseString(*max)})
		}
	}
	return f.value, true
}

func floatPtr(f float64) *float64 { return &f }

func (h *Handlers) existsRule(errs *validate.Errors, r *http.Request, key, table, column string, value any) error {
	var found bool
	if err := h.db.QueryRowContext(r.Context(), "SELECT EXISTS (SELECT 1 FROM `"+table+"` WHERE `"+column+"` = ?)", phpLooseString(value)).Scan(&found); err != nil {
		return err
	}
	if !found {
		errs.Add(key, "exists", nil)
	}
	return nil
}

func (h *Handlers) StoreService(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.services.create") {
		return
	}
	ctx := r.Context()
	if h.lifecycle == nil || h.pricing == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	var wildcard []func()

	user, hasUser := intRule(errs, input, "user_id", true, nil, nil)
	if hasUser {
		if err := h.existsRule(errs, r, "user_id", "users", "id", user); err != nil {
			h.fail(w, err)
			return
		}
	}
	product, hasProduct := intRule(errs, input, "product_id", true, nil, nil)
	if hasProduct {
		if err := h.existsRule(errs, r, "product_id", "products", "id", product); err != nil {
			h.fail(w, err)
			return
		}
	}
	plan, _ := intRule(errs, input, "plan_id", true, nil, nil)
	currency := lookup(input, "currency_code")
	switch v := currency.value.(type) {
	case nil:
		errs.Add("currency_code", "required", nil)
	case string:
		if strings.TrimSpace(v) == "" {
			errs.Add("currency_code", "required", nil)
			break
		}
		if len([]rune(v)) != 3 {
			errs.Add("currency_code", "size.string", map[string]string{"size": "3"})
		}
		if err := h.existsRule(errs, r, "currency_code", "currencies", "code", v); err != nil {
			h.fail(w, err)
			return
		}
	default:
		if isBlank(v) {
			errs.Add("currency_code", "required", nil)
		} else {
			errs.Add("currency_code", "string", nil)
		}
	}
	quantity, hasQuantity := intRule(errs, input, "quantity", false, floatPtr(1), floatPtr(1000))
	price := lookup(input, "price")
	if price.present && !isBlank(price.value) {
		if n, ok := numericValue(price.value); !ok {
			errs.Add("price", "numeric", nil)
		} else if n < 0 {
			errs.Add("price", "min.numeric", map[string]string{"min": "0"})
		}
	}
	status := requiredIn(errs, input, "status", []string{"pending", "active", "suspended"})
	expires := lookup(input, "expires_at")
	var expiresStored any
	if expires.present && !isBlank(expires.value) {
		s, ok := expires.value.(string)
		if !ok {
			reqctx.ToLaravel(w, r)
			return
		}
		_, stored, valid := parseInputDate(s, h.location)
		if !valid {
			reqctx.ToLaravel(w, r)
			return
		}
		expiresStored = stored
	}
	coupon, hasCoupon := intRule(errs, input, "coupon_id", false, nil, nil)
	if hasCoupon {
		if err := h.existsRule(errs, r, "coupon_id", "coupons", "id", coupon); err != nil {
			h.fail(w, err)
			return
		}
	}
	configs := lookup(input, "configs")
	configItems, configList := entries(configs.value)
	if configs.present && !(isBlank(configs.value) && configList) && !configList {
		errs.Add("configs", "array", nil)
	}
	flags := map[string]bool{}
	for _, key := range []string{"create_invoice", "send_email", "provision", "notify"} {
		value := booleanField(errs, input, key, false)
		flags[key], _ = laravelBool(value)
	}
	for _, part := range []string{"option_id", "value_id"} {
		for _, item := range configItems {
			obj, _ := item.Value.(phpstr.OrderedObject)
			value, _ := laravel.Field(obj, part)
			field := "configs." + item.Key + "." + part
			wildcard = append(wildcard, func() {
				if isBlank(value) {
					errs.AddWildcard(field, "required", nil)
					return
				}
				if _, ok := lgInteger(value); !ok {
					errs.AddWildcard(field, "integer", nil)
				}
			})
		}
	}
	for _, add := range wildcard {
		add()
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	productID := settingIntCast(product)
	var p storePlan
	err := h.db.QueryRowContext(ctx, "SELECT id, type, billing_period, billing_unit FROM plans WHERE priceable_type = ? AND priceable_id = ? AND id = ?", productMorph, productID, phpLooseString(plan)).
		Scan(&p.id, &p.kind, &p.period, &p.unit)
	if errors.Is(err, sql.ErrNoRows) {
		single := validate.New(ctx)
		single.AddMessage("plan_id", "plan id", "Pick a plan that belongs to this product.")
		single.Write(w)
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	allowed := map[int64][]int64{}
	err = h.each(ctx, `SELECT o.id, c.id FROM config_options o JOIN config_option_products cp ON cp.config_option_id = o.id
		LEFT JOIN config_options c ON c.parent_id = o.id WHERE o.parent_id IS NULL AND o.type IN ('select', 'radio', 'checkbox', 'slider') AND cp.product_id = ?`, []any{productID}, func(rows *sql.Rows) error {
		var option int64
		var child sql.NullInt64
		if err := rows.Scan(&option, &child); err != nil {
			return err
		}
		if _, ok := allowed[option]; !ok {
			allowed[option] = nil
		}
		if child.Valid {
			allowed[option] = append(allowed[option], child.Int64)
		}
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	type chosen struct{ option, value int64 }
	var picks []chosen
	seenOption := map[int64]int{}
	for _, item := range configItems {
		obj, _ := item.Value.(phpstr.OrderedObject)
		optionRaw, _ := laravel.Field(obj, "option_id")
		valueRaw, _ := laravel.Field(obj, "value_id")
		option, value := settingIntCast(optionRaw), settingIntCast(valueRaw)
		children, ok := allowed[option]
		if !ok || !containsInt(children, value) {
			single := validate.New(ctx)
			single.AddMessage("configs."+item.Key+".value_id", "configs."+item.Key+".value_id", "That choice is not available for this product.")
			single.Write(w)
			return
		}
		if i, dup := seenOption[option]; dup {
			picks[i].value = value
			continue
		}
		seenOption[option] = len(picks)
		picks = append(picks, chosen{option, value})
	}
	wantsProvision := flags["provision"] && status.text() == "active"
	var serverID sql.NullInt64
	var stock sql.NullInt64
	var productUpdated sql.NullString
	if err := h.db.QueryRowContext(ctx, "SELECT p.server_id, p.stock, DATE_FORMAT(p.updated_at, '%Y-%m-%d %H:%i:%s') FROM products p WHERE p.id = ?", productID).Scan(&serverID, &stock, &productUpdated); err != nil {
		h.fail(w, err)
		return
	}
	if wantsProvision && serverID.Valid {
		inGo, err := h.lifecycle.ServerInGo(ctx, serverID.Int64)
		if err != nil {
			h.fail(w, err)
			return
		}
		if !inGo {
			reqctx.ToLaravel(w, r)
			return
		}
	}

	userID := settingIntCast(user)
	qty := int64(1)
	var qtyAudit any = int64(1)
	if hasQuantity {
		qty = settingIntCast(quantity)
		qtyAudit = phpValue(quantity)
	}
	var priceAudit any = int64(0)
	priceStored := "0"
	if price.present && !isBlank(price.value) {
		priceAudit = phpValue(price.value)
		priceStored = phpLooseString(price.value)
	}
	var couponValue any
	if hasCoupon {
		couponValue = phpValue(coupon)
	}
	initialStatus := status.text()
	if wantsProvision {
		initialStatus = "pending"
	}

	t, err := h.beginInvoiceTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	now := nowIn(h.location)
	res, err := t.tx.ExecContext(ctx, "INSERT INTO orders (user_id, currency_code, updated_at, created_at) VALUES (?, ?, ?, ?)", userID, currency.text(), now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	orderID, _ := res.LastInsertId()
	if err := t.audit(audit.Entry{Event: "created", AuditableType: `App\Models\Order`, AuditableID: orderID, New: phpstr.OrderedObject{
		{Key: "user_id", Value: phpValue(user)}, {Key: "currency_code", Value: currency.text()}, {Key: "id", Value: orderID},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	t.event(`App\Models\Order`, orderID, "created", nil, map[string]bool{"send_create_email": false})
	res, err = t.tx.ExecContext(ctx, "INSERT INTO services (user_id, product_id, plan_id, currency_code, quantity, price, coupon_id, status, expires_at, order_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		userID, productID, p.id, currency.text(), qty, priceStored, couponValue, initialStatus, expiresStored, orderID, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	serviceID, _ := res.LastInsertId()
	if err := t.audit(audit.Entry{Event: "created", AuditableType: serviceMorph, AuditableID: serviceID, New: phpstr.OrderedObject{
		{Key: "user_id", Value: phpValue(user)}, {Key: "product_id", Value: phpValue(product)}, {Key: "plan_id", Value: p.id},
		{Key: "currency_code", Value: currency.text()}, {Key: "quantity", Value: qtyAudit}, {Key: "price", Value: priceAudit},
		{Key: "coupon_id", Value: couponValue}, {Key: "status", Value: initialStatus}, {Key: "expires_at", Value: expiresStored},
		{Key: "order_id", Value: orderID}, {Key: "id", Value: serviceID},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	t.event(serviceMorph, serviceID, "created", nil, nil)
	for _, pick := range picks {
		res, err := t.tx.ExecContext(ctx, "INSERT INTO service_configs (config_option_id, config_value_id, configurable_type, configurable_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?)",
			pick.option, pick.value, serviceMorph, serviceID, now, now)
		if err != nil {
			h.fail(w, err)
			return
		}
		configID, _ := res.LastInsertId()
		if err := t.audit(audit.Entry{Event: "created", AuditableType: `App\Models\ServiceConfig`, AuditableID: configID, New: phpstr.OrderedObject{
			{Key: "config_option_id", Value: pick.option}, {Key: "config_value_id", Value: pick.value},
			{Key: "configurable_type", Value: serviceMorph}, {Key: "configurable_id", Value: serviceID}, {Key: "id", Value: configID},
		}}); err != nil {
			h.fail(w, err)
			return
		}
	}
	events := t.events
	if err := t.tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}

	t, err = h.beginInvoiceTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	t.events = events
	finalPrice := priceStored
	currentPrice := any(priceAudit)
	serviceUpdated := now.Format("2006-01-02 15:04:05")
	if !price.present || isBlank(price.value) {
		calculated, err := h.pricing.ServicePrice(ctx, serviceID)
		if err != nil {
			h.fail(w, err)
			return
		}
		if f, _ := strconv.ParseFloat(calculated, 64); f != 0 {
			later := nowIn(h.location)
			if _, err := t.tx.ExecContext(ctx, "UPDATE services SET price = ?, updated_at = ? WHERE id = ?", calculated, later, serviceID); err != nil {
				h.fail(w, err)
				return
			}
			if err := t.audit(audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: serviceID,
				Old: phpstr.OrderedObject{{Key: "price", Value: currentPrice}}, New: phpstr.OrderedObject{{Key: "price", Value: calculated}}}); err != nil {
				h.fail(w, err)
				return
			}
			t.event(serviceMorph, serviceID, "updated", map[string]any{"price": currentPrice, "updated_at": serviceUpdated}, nil)
			serviceUpdated = later.Format("2006-01-02 15:04:05")
		}
		finalPrice = calculated
	}
	if expiresStored == nil && status.text() == "active" && p.kind != "free" && p.kind != "one-time" {
		next := advanceDate(time.Now().In(h.location), p.unit.String, int(p.period)).Format("2006-01-02 15:04:05")
		later := nowIn(h.location)
		if _, err := t.tx.ExecContext(ctx, "UPDATE services SET expires_at = ?, updated_at = ? WHERE id = ?", next, later, serviceID); err != nil {
			h.fail(w, err)
			return
		}
		if err := t.audit(audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: serviceID,
			Old: phpstr.OrderedObject{{Key: "expires_at", Value: nil}}, New: phpstr.OrderedObject{{Key: "expires_at", Value: next}}}); err != nil {
			h.fail(w, err)
			return
		}
		t.event(serviceMorph, serviceID, "updated", map[string]any{"expires_at": nil, "updated_at": serviceUpdated}, nil)
		expiresStored = next
	}
	var invoiceID any
	if f, _ := strconv.ParseFloat(finalPrice, 64); flags["create_invoice"] && f > 0 {
		due := time.Now().In(h.location).AddDate(0, 0, 7).Format("2006-01-02 15:04:05")
		values := phpstr.OrderedObject{{Key: "user_id", Value: phpValue(user)}, {Key: "currency_code", Value: currency.text()}, {Key: "due_at", Value: due}}
		var number any
		if !settings.Truthy(h.setting(ctx, "invoice_proforma")) {
			n, err := t.nextInvoiceNumber()
			if err != nil {
				h.fail(w, err)
				return
			}
			number = n
			values = append(values, phpstr.KeyValue{Key: "number", Value: n})
		}
		stamp := nowIn(h.location)
		res, err := t.tx.ExecContext(ctx, "INSERT INTO invoices (user_id, currency_code, due_at, number, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?)", userID, currency.text(), due, number, stamp, stamp)
		if err != nil {
			h.fail(w, err)
			return
		}
		id, _ := res.LastInsertId()
		if err := t.audit(audit.Entry{Event: "created", AuditableType: invoiceMorph, AuditableID: id, New: append(values, phpstr.KeyValue{Key: "id", Value: id})}); err != nil {
			h.fail(w, err)
			return
		}
		t.event(invoiceMorph, id, "created", nil, map[string]bool{"send_create_email": flags["send_email"]})
		description, err := h.serviceDescription(r, productID, p, expiresStored)
		if err != nil {
			h.fail(w, err)
			return
		}
		var itemPrice any = finalPrice
		if price.present && !isBlank(price.value) {
			itemPrice = priceAudit
		}
		itemStamp := nowIn(h.location)
		itemRes, err := t.tx.ExecContext(ctx, "INSERT INTO invoice_items (reference_id, reference_type, price, quantity, description, invoice_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			serviceID, serviceMorph, phpLooseString(itemPrice), qty, description, id, itemStamp, itemStamp)
		if err != nil {
			h.fail(w, err)
			return
		}
		itemID, _ := itemRes.LastInsertId()
		if err := t.audit(audit.Entry{Event: "created", AuditableType: invoiceItemMorph, AuditableID: itemID, New: phpstr.OrderedObject{
			{Key: "reference_id", Value: serviceID}, {Key: "reference_type", Value: serviceMorph}, {Key: "price", Value: itemPrice},
			{Key: "quantity", Value: qtyAudit}, {Key: "description", Value: description}, {Key: "invoice_id", Value: id}, {Key: "id", Value: itemID},
		}}); err != nil {
			h.fail(w, err)
			return
		}
		t.event(invoiceItemMorph, itemID, "created", nil, nil)
		invoiceID = id
	}
	if stock.Valid {
		next := stock.Int64 - qty
		if next < 0 {
			next = 0
		}
		if next != stock.Int64 {
			stamp := nowIn(h.location)
			if _, err := t.tx.ExecContext(ctx, "UPDATE products SET stock = ?, updated_at = ? WHERE id = ?", next, stamp, productID); err != nil {
				h.fail(w, err)
				return
			}
			if err := t.audit(audit.Entry{Event: "updated", AuditableType: productMorph, AuditableID: productID,
				Old: phpstr.OrderedObject{{Key: "stock", Value: stock.Int64}}, New: phpstr.OrderedObject{{Key: "stock", Value: next}}}); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	var note any
	if wantsProvision {
		s, err := h.lifecycle.Load(ctx, serviceID)
		if err != nil {
			h.fail(w, err)
			return
		}
		result, failed, err := h.runServiceAction(r, s, serviceID, "create", flags["notify"])
		switch {
		case failed != nil:
			note = "The service was created but provisioning failed: " + failed.Error()
		case err != nil:
			h.fail(w, err)
			return
		default:
			note = result
		}
	}
	laravel.WriteJSON(w, http.StatusCreated, laravel.OrderedMap{{Key: "data", Value: laravel.OrderedMap{
		{Key: "id", Value: serviceID}, {Key: "invoice_id", Value: invoiceID}, {Key: "note", Value: note},
	}}})
}

func containsInt(list []int64, v int64) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func advanceDate(t time.Time, unit string, n int) time.Time {
	switch unit {
	case "hour":
		return t.Add(time.Duration(n) * time.Hour)
	case "day":
		return t.AddDate(0, 0, n)
	case "week":
		return t.AddDate(0, 0, 7*n)
	case "month":
		return t.AddDate(0, n, 0)
	case "year":
		return t.AddDate(n, 0, 0)
	}
	return t
}

func (h *Handlers) serviceDescription(r *http.Request, productID int64, p storePlan, expires any) (string, error) {
	var name string
	if err := h.db.QueryRowContext(r.Context(), "SELECT name FROM products WHERE id = ?", productID).Scan(&name); err != nil {
		return "", err
	}
	if p.kind == "free" || p.kind == "one-time" {
		return name, nil
	}
	start := time.Now().In(h.location)
	if s, ok := expires.(string); ok && s != "" {
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", s, h.location); err == nil {
			start = t
		}
	}
	end := advanceDate(start, p.unit.String, int(p.period))
	return name + " (" + start.Format("Jan 02, 2006") + " - " + end.Format("Jan 02, 2006") + ")", nil
}
