package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/fraud"
	"nodebytehosting/bytepay-backend/internal/invoicing"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	orderMorph       = `App\Models\Order`
	invoiceMorph     = `App\Models\Invoice`
	invoiceItemMorph = `App\Models\InvoiceItem`
	propertyMorph    = `App\Models\Property`
	configMorph      = `App\Models\ServiceConfig`
	creditMorph      = `App\Models\Credit`
)

func (h *Handlers) WithFraud(screener *fraud.Screener) *Handlers {
	h.fraud = screener
	return h
}

func (h *Handlers) WithProvision(dispatch func(ctx context.Context, service int64) error) *Handlers {
	h.provision = dispatch
	return h
}

func (h *Handlers) WithEvents(events *bridge.Client) *Handlers {
	h.events = events
	return h
}

func addPeriod(t time.Time, unit string, n int) time.Time {
	switch unit {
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

func accepted(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "yes" || v == "on" || v == "1" || v == "true"
	case json.Number:
		return v.String() == "1"
	}
	return false
}

type checkoutTx struct {
	h      *Handlers
	r      *http.Request
	tx     *sql.Tx
	actor  int64
	events []bridge.Event
}

func (c *checkoutTx) audit(e audit.Entry) error {
	query, args := audit.Row(c.r, c.h.settings.Strings(c.r.Context(), "trusted_proxies"), c.h.location, e)
	_, err := c.tx.ExecContext(c.r.Context(), query, args...)
	return err
}

func (c *checkoutTx) insert(table string, values phpstr.OrderedObject, timestamps bool) (int64, error) {
	columns := make([]string, 0, len(values)+2)
	args := make([]any, 0, len(values)+2)
	marks := make([]string, 0, len(values)+2)
	for _, kv := range values {
		columns = append(columns, "`"+kv.Key+"`")
		args = append(args, kv.Value)
		marks = append(marks, "?")
	}
	if timestamps {
		now := c.h.now()
		columns = append(columns, "updated_at", "created_at")
		args = append(args, now, now)
		marks = append(marks, "?", "?")
	}
	res, err := c.tx.ExecContext(c.r.Context(), "INSERT INTO `"+table+"` ("+strings.Join(columns, ", ")+") VALUES ("+strings.Join(marks, ", ")+")", args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (c *checkoutTx) create(table, morph string, values phpstr.OrderedObject) (int64, error) {
	id, err := c.insert(table, values, true)
	if err != nil {
		return 0, err
	}
	if err := c.audit(audit.Entry{Event: "created", AuditableType: morph, AuditableID: id, New: append(append(phpstr.OrderedObject{}, values...), phpstr.KeyValue{Key: "id", Value: id})}); err != nil {
		return 0, err
	}
	c.events = append(c.events, bridge.Event{Model: morph, ID: id, Event: "created", UserID: &c.actor})
	return id, nil
}

func rawJSONValue(raw json.RawMessage) (any, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	v, ok := phpstr.DecodeJSON(string(raw))
	if !ok {
		return nil, false
	}
	switch t := v.(type) {
	case nil, string, bool:
		return t, true
	case json.Number:
		if i, err := strconv.ParseInt(t.String(), 10, 64); err == nil {
			return i, true
		}
		f, _ := t.Float64()
		return f, true
	}
	return nil, false
}

func (h *Handlers) Checkout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, signedIn := reqctx.UserID(ctx)
	if !signedIn {
		laravel.WriteError(w, http.StatusUnauthorized, "Please log in to check out.", "unauthenticated")
		return
	}
	var verified sql.NullTime
	if err := h.db.QueryRowContext(ctx, `SELECT email_verified_at FROM users WHERE id = ?`, user).Scan(&verified); err != nil {
		h.fail(w, err)
		return
	}
	if settings.Truthy(h.setting(ctx, "mail_must_verify")) && !verified.Valid {
		laravel.WriteError(w, http.StatusForbidden, "Please verify your email address before ordering.", "email_unverified")
		return
	}
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	if settings.Truthy(h.setting(ctx, "tos")) {
		if v, _ := laravel.Field(input, "tos"); !accepted(v) {
			errs.Add("tos", "accepted", nil)
		}
	}
	checksum, _ := laravel.Field(input, "flp_checksum")
	switch v := checksum.(type) {
	case nil:
	case string:
		if len([]rune(v)) > 255 {
			errs.Add("flp_checksum", "max.string", map[string]string{"max": "255"})
		}
	default:
		errs.Add("flp_checksum", "string", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	fraudEnabled := false
	if h.fraud != nil {
		var err error
		if fraudEnabled, err = h.fraud.Enabled(ctx); err != nil {
			h.fail(w, err)
			return
		}
	}

	cart, err := h.currentCart(ctx, r.Header.Get("X-Panel-Cart"))
	if err != nil {
		h.fail(w, err)
		return
	}
	empty := func() {
		laravel.WriteValidation(w, "cart", "Your cart is empty")
	}
	if cart == nil {
		empty()
		return
	}
	var itemCount int64
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cart_items WHERE cart_id = ?`, cart.id).Scan(&itemCount); err != nil {
		h.fail(w, err)
		return
	}
	if itemCount == 0 {
		empty()
		return
	}

	if cart.couponID.Valid {
		var code string
		err := h.db.QueryRowContext(ctx, `SELECT code FROM coupons WHERE id = ?`, cart.couponID.Int64).Scan(&code)
		if err != nil && err != sql.ErrNoRows {
			h.fail(w, err)
			return
		}
		if err == nil {
			_, message, err := h.checkCoupon(ctx, cart, code)
			if err != nil {
				h.fail(w, err)
				return
			}
			if message != "" {
				if _, err := h.db.ExecContext(ctx, `UPDATE carts SET coupon_id = NULL, updated_at = ? WHERE id = ?`, h.now(), cart.id); err != nil {
					h.fail(w, err)
					return
				}
				laravel.WriteValidation(w, "code", "This coupon can no longer be used")
				return
			}
		}
	}

	rules, err := h.rules(ctx, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	var cpn *coupon
	var couponRecurring sql.NullInt64
	if cart.couponID.Valid {
		if cpn, err = h.coupon(ctx, cart.couponID.Int64); err != nil {
			h.fail(w, err)
			return
		}
		if cpn != nil {
			if err := h.db.QueryRowContext(ctx, `SELECT recurring FROM coupons WHERE id = ?`, cart.couponID.Int64).Scan(&couponRecurring); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	items, _, err := h.cartItems(ctx, cart.id, cart.currency, rules, cpn)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(items) == 0 {
		empty()
		return
	}
	totals := make([]string, len(items))
	var total float64
	for i, it := range items {
		totals[i] = money.NumberFormat(it.calc.Price+it.calc.SetupFee, 2, ".", "")
		t, _ := strconv.ParseFloat(totals[i], 64)
		total += t * float64(it.Quantity)
	}

	type productRow struct {
		name   string
		stock  sql.NullInt64
		limit  sql.NullInt64
		server sql.NullInt64
	}
	products := map[int64]*productRow{}
	for i, it := range items {
		if _, seen := products[it.Product.ID]; !seen {
			p := &productRow{}
			if err := h.db.QueryRowContext(ctx, `SELECT name, stock, per_user_limit, server_id FROM products WHERE id = ?`, it.Product.ID).Scan(&p.name, &p.stock, &p.limit, &p.server); err != nil {
				h.fail(w, err)
				return
			}
			products[it.Product.ID] = p
		}
		if totals[i] == "0.00" && products[it.Product.ID].server.Valid && products[it.Product.ID].server.Int64 != 0 && h.provision == nil {
			reqctx.ToLaravel(w, r)
			return
		}
		for _, sel := range it.selections {
			if v, ok := rawJSONValue(sel.value); !ok {
				reqctx.ToLaravel(w, r)
				return
			} else if _, isBool := v.(bool); isBool {
				reqctx.ToLaravel(w, r)
				return
			}
		}
		if it.checkout.Valid && it.checkout.String != "" {
			obj, ok := phpstr.DecodeJSON(it.checkout.String)
			list, isObject := obj.(phpstr.OrderedObject)
			if !ok || (!isObject && obj != nil) {
				if arr, isArray := obj.([]any); !isArray || len(arr) > 0 {
					reqctx.ToLaravel(w, r)
					return
				}
			}
			for _, kv := range list {
				switch kv.Value.(type) {
				case nil, string, json.Number, bool:
				default:
					reqctx.ToLaravel(w, r)
					return
				}
			}
		}
	}

	var check *fraud.Check
	if fraudEnabled {
		var quantity int64
		for _, it := range items {
			quantity += it.Quantity
		}
		code := ""
		if cpn != nil {
			code = cpn.Code
		}
		checksumText, _ := checksum.(string)
		if check, err = h.fraud.ScreenCheckout(ctx, user, reqctx.ClientIP(ctx), total, cart.currency, quantity, code, checksumText); err != nil {
			h.fail(w, err)
			return
		}
		if check != nil && check.Status == fraud.Reject {
			laravel.WriteValidation(w, "cart", fraud.DeclinedMessage)
			return
		}
	}
	hold := check != nil && check.Status == fraud.Review

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	c := &checkoutTx{h: h, r: r, tx: tx, actor: user}

	inCart := map[int64]int64{}
	for _, it := range items {
		inCart[it.Product.ID] += it.Quantity
	}
	for _, it := range items {
		p := products[it.Product.ID]
		if p.limit.Valid && p.limit.Int64 > 0 {
			var owned int64
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM services WHERE user_id = ? AND product_id = ?`, user, it.Product.ID).Scan(&owned); err != nil {
				h.fail(w, err)
				return
			}
			if owned+inCart[it.Product.ID] > p.limit.Int64 {
				laravel.WriteValidation(w, "cart", lang.T(ctx, "product.user_limit", map[string]string{"product": p.name}))
				return
			}
		}
	}
	var stockOrder []int64
	for _, it := range items {
		seen := false
		for _, id := range stockOrder {
			seen = seen || id == it.Product.ID
		}
		if !seen {
			stockOrder = append(stockOrder, it.Product.ID)
		}
	}
	for _, id := range stockOrder {
		p := products[id]
		var stock sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT stock FROM products WHERE id = ? FOR UPDATE`, id).Scan(&stock); err != nil {
			h.fail(w, err)
			return
		}
		if !stock.Valid {
			continue
		}
		if stock.Int64 < inCart[id] {
			laravel.WriteValidation(w, "cart", lang.T(ctx, "product.out_of_stock", map[string]string{"product": p.name}))
			return
		}
		if _, err := tx.ExecContext(ctx, `UPDATE products SET stock = ?, updated_at = ? WHERE id = ?`, stock.Int64-inCart[id], h.now(), id); err != nil {
			h.fail(w, err)
			return
		}
	}

	orderID, err := c.create("orders", orderMorph, phpstr.OrderedObject{{Key: "user_id", Value: user}, {Key: "currency_code", Value: cart.currency}, {Key: "fraud_hold", Value: hold}})
	if err != nil {
		h.fail(w, err)
		return
	}
	now := time.Now().In(h.location)
	var invoiceID int64
	if total > 0 {
		values := phpstr.OrderedObject{{Key: "user_id", Value: user}, {Key: "due_at", Value: now.AddDate(0, 0, 7).Format("2006-01-02 15:04:05")}, {Key: "currency_code", Value: cart.currency}}
		if !settings.Truthy(h.setting(ctx, "invoice_proforma")) {
			number, err := invoicing.NextNumber(ctx, tx, func(key string) any { return h.setting(ctx, key) }, h.location, c.audit)
			if err != nil {
				h.fail(w, err)
				return
			}
			values = append(values, phpstr.KeyValue{Key: "number", Value: number})
		}
		if invoiceID, err = c.create("invoices", invoiceMorph, values); err != nil {
			h.fail(w, err)
			return
		}
	}

	exclusive := rules.TaxEnabled && rules.Tax != nil && rules.Exclusive
	serviceIDs := []int64{}
	type activatedService struct{ service, server int64 }
	var activated []activatedService
	for i, it := range items {
		var servicePrice any
		switch {
		case cpn != nil && (!couponRecurring.Valid || couponRecurring.Int64 == 1):
			servicePrice = it.calc.Original
		case exclusive && !it.discounted:
			servicePrice = money.NumberFormat(it.calc.Price, 2, ".", "")
		default:
			servicePrice = it.calc.Price
		}
		var couponID any
		if cart.couponID.Valid {
			couponID = cart.couponID.Int64
		}
		serviceID, err := c.create("services", serviceMorph, phpstr.OrderedObject{
			{Key: "user_id", Value: user}, {Key: "currency_code", Value: cart.currency}, {Key: "product_id", Value: it.Product.ID},
			{Key: "plan_id", Value: it.plan.ID}, {Key: "price", Value: servicePrice}, {Key: "quantity", Value: it.Quantity},
			{Key: "coupon_id", Value: couponID}, {Key: "order_id", Value: orderID},
		})
		if err != nil {
			h.fail(w, err)
			return
		}
		properties := map[string]int64{}
		setProperty := func(key string, values phpstr.OrderedObject) error {
			if id, exists := properties[key]; exists {
				sets := make([]string, 0, len(values))
				args := make([]any, 0, len(values)+1)
				for _, kv := range values {
					sets = append(sets, "`"+kv.Key+"` = ?")
					args = append(args, kv.Value)
				}
				_, err := tx.ExecContext(ctx, "UPDATE properties SET "+strings.Join(sets, ", ")+", updated_at = ? WHERE id = ?", append(args, h.now(), id)...)
				return err
			}
			attrs := append(phpstr.OrderedObject{{Key: "key", Value: key}}, values...)
			attrs = append(attrs, phpstr.KeyValue{Key: "model_id", Value: serviceID}, phpstr.KeyValue{Key: "model_type", Value: serviceMorph})
			id, err := c.create("properties", propertyMorph, attrs)
			properties[key] = id
			return err
		}
		if it.checkout.Valid {
			if obj, ok := phpstr.DecodeJSON(it.checkout.String); ok {
				list, _ := obj.(phpstr.OrderedObject)
				for _, kv := range list {
					value := kv.Value
					if n, isNumber := value.(json.Number); isNumber {
						if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
							value = i
						} else {
							value, _ = n.Float64()
						}
					}
					if err := setProperty(kv.Key, phpstr.OrderedObject{{Key: "value", Value: value}}); err != nil {
						h.fail(w, err)
						return
					}
				}
			}
		}
		for _, sel := range it.selections {
			value, _ := rawJSONValue(sel.value)
			if value == nil {
				continue
			}
			kind, _ := rawJSONValue(sel.fields["option_type"])
			if kind == "text" || kind == "number" {
				name, _ := rawJSONValue(sel.fields["option_name"])
				key, _ := rawJSONValue(sel.fields["option_env_variable"])
				if !settings.Truthy(key) {
					key = name
				}
				keyString, _ := settings.PHPString(key)
				if err := setProperty(keyString, phpstr.OrderedObject{{Key: "name", Value: name}, {Key: "value", Value: value}}); err != nil {
					h.fail(w, err)
					return
				}
				continue
			}
			option, _ := rawJSONValue(sel.optionID)
			id, err := c.insert("service_configs", phpstr.OrderedObject{
				{Key: "config_option_id", Value: option}, {Key: "config_value_id", Value: value},
				{Key: "configurable_id", Value: serviceID}, {Key: "configurable_type", Value: serviceMorph},
			}, true)
			if err != nil {
				h.fail(w, err)
				return
			}
			if err := c.audit(audit.Entry{Event: "created", AuditableType: configMorph, AuditableID: id, New: phpstr.OrderedObject{
				{Key: "config_option_id", Value: option}, {Key: "config_value_id", Value: value},
				{Key: "configurable_id", Value: serviceID}, {Key: "configurable_type", Value: serviceMorph}, {Key: "id", Value: id},
			}}); err != nil {
				h.fail(w, err)
				return
			}
		}

		period := 0
		if it.plan.BillingPeriod != nil {
			period = int(*it.plan.BillingPeriod)
		}
		unit := ""
		if it.plan.BillingUnit != nil {
			unit = *it.plan.BillingUnit
		}
		recurring := it.plan.Type != "free" && it.plan.Type != "one-time"
		if totals[i] != "0.00" {
			description := products[it.Product.ID].name
			if recurring {
				description += " (" + now.Format("Jan 02, 2006") + " - " + addPeriod(now, unit, period).Format("Jan 02, 2006") + ")"
			}
			if _, err := c.create("invoice_items", invoiceItemMorph, phpstr.OrderedObject{
				{Key: "reference_id", Value: serviceID}, {Key: "reference_type", Value: serviceMorph}, {Key: "price", Value: totals[i]},
				{Key: "quantity", Value: it.Quantity}, {Key: "description", Value: description}, {Key: "invoice_id", Value: invoiceID},
			}); err != nil {
				h.fail(w, err)
				return
			}
		} else if !hold {
			var expires any
			if recurring {
				expires = addPeriod(now, unit, period).Format("2006-01-02 15:04:05")
			}
			if _, err := tx.ExecContext(ctx, `UPDATE services SET status = 'active', expires_at = ?, updated_at = ? WHERE id = ?`, expires, h.now(), serviceID); err != nil {
				h.fail(w, err)
				return
			}
			if err := c.audit(audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: serviceID,
				Old: phpstr.OrderedObject{{Key: "status", Value: nil}, {Key: "expires_at", Value: nil}},
				New: phpstr.OrderedObject{{Key: "status", Value: "active"}, {Key: "expires_at", Value: expires}}}); err != nil {
				h.fail(w, err)
				return
			}
			c.events = append(c.events, bridge.Event{Model: serviceMorph, ID: serviceID, Event: "updated", Old: map[string]any{"status": nil, "expires_at": nil}, UserID: &c.actor})
			if server := products[it.Product.ID].server; server.Valid && server.Int64 != 0 {
				activated = append(activated, activatedService{service: serviceID, server: server.Int64})
			}
		}
		serviceIDs = append(serviceIDs, serviceID)
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.events.Fire(ctx, h.origin(r), c.events...)
	for _, a := range activated {
		var exists bool
		if err := h.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM extensions WHERE id = ? AND type = 'server' AND deleted_at IS NULL)", a.server).Scan(&exists); err != nil {
			h.fail(w, err)
			return
		}
		if exists {
			if err := h.provision(ctx, a.service); err != nil {
				h.log.Error("queueing server creation failed", "service", a.service, "error", err)
			}
		}
	}
	if check != nil {
		if err := h.fraud.Attach(ctx, check, orderID); err != nil {
			h.fail(w, err)
			return
		}
	}
	if _, err := h.db.ExecContext(ctx, `DELETE FROM carts WHERE ulid = ?`, cart.ulid); err != nil {
		h.fail(w, err)
		return
	}
	var invoice any
	if invoiceID != 0 {
		invoice = invoiceID
	}
	laravel.WriteJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{
		"cart_id": nil, "invoice_id": invoice, "service_ids": serviceIDs, "under_review": hold,
	}})
}

func (h *Handlers) origin(r *http.Request) bridge.Context {
	url, ip, agent, method := audit.Origin(r, h.settings.Strings(r.Context(), "trusted_proxies"))
	return bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}
}

func auditCreated(morph string, id int64, values phpstr.OrderedObject) audit.Entry {
	return audit.Entry{Event: "created", AuditableType: morph, AuditableID: id, New: append(append(phpstr.OrderedObject{}, values...), phpstr.KeyValue{Key: "id", Value: id})}
}

func auditUpdated(morph string, id int64, column string, old, next any) audit.Entry {
	return audit.Entry{Event: "updated", AuditableType: morph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: column, Value: old}}, New: phpstr.OrderedObject{{Key: column, Value: next}}}
}

func bridgeUpdated(morph string, id int64, old map[string]any, actor *int64) bridge.Event {
	return bridge.Event{Model: morph, ID: id, Event: "updated", Old: old, UserID: actor}
}
