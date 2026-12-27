package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const maxCartItems = 15

var phpNumeric = regexp.MustCompile(`^\s*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?\s*$`)

func phpNumericString(s string) bool {
	return phpNumeric.MatchString(s)
}

func checkedBox(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "true" || v == "1"
	case json.Number:
		return v.String() == "1"
	}
	return false
}

func scalarString(value any) (string, bool) {
	switch v := value.(type) {
	case int64:
		return strconv.FormatInt(v, 10), true
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		if v {
			return "1", true
		}
		return "", true
	}
	return "", false
}

func phpJSONValue(value any) any {
	if n, ok := value.(json.Number); ok {
		if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
			return i
		}
		f, _ := n.Float64()
		return f
	}
	return value
}

func (h *Handlers) AddCartItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	productValue, _ := laravel.Field(input, "product_id")
	productID, productOK := intField(productValue)
	switch {
	case productValue == nil:
		errs.Add("product_id", "required", nil)
	case !productOK:
		errs.Add("product_id", "integer", nil)
	}
	itemValue, _ := laravel.Field(input, "item_id")
	itemID, itemOK := intField(itemValue)
	if itemValue != nil && !itemOK {
		errs.Add("item_id", "integer", nil)
	}
	optionsValue, hasOptions := laravel.Field(input, "config_options")
	submitted := phpstr.OrderedObject{}
	if hasOptions {
		switch v := optionsValue.(type) {
		case phpstr.OrderedObject:
			submitted = v
		case []any:
			for i, item := range v {
				submitted = append(submitted, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
			}
		default:
			errs.Add("config_options", "array", nil)
		}
	}
	checkoutValues := phpstr.OrderedObject{}
	if checkout, has := laravel.Field(input, "checkout_config"); has {
		switch t := checkout.(type) {
		case phpstr.OrderedObject:
			checkoutValues = t
		case []any:
			for i, item := range t {
				checkoutValues = append(checkoutValues, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
			}
		default:
			errs.Add("checkout_config", "array", nil)
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	var name, allowQuantity string
	var stock, server sql.NullInt64
	err := h.db.QueryRowContext(ctx, `SELECT name, stock, allow_quantity, server_id FROM products WHERE hidden = 0 AND id = ?`, productID).Scan(&name, &stock, &allowQuantity, &server)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Product] `+strconv.FormatInt(productID, 10), "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if stock.Valid && stock.Int64 == 0 {
		laravel.WriteValidation(w, "product_id", lang.T(ctx, "product.out_of_stock", map[string]string{"product": name}))
		return
	}
	fields, supported, err := h.checkoutFields(ctx, productID, server, checkoutValues)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !supported {
		reqctx.ToLaravel(w, r)
		return
	}

	header := r.Header.Get("X-Panel-Cart")
	cart, err := h.currentCart(ctx, header)
	if err != nil {
		h.fail(w, err)
		return
	}
	var existingQuantity int64
	if itemValue != nil && itemID != 0 {
		found := false
		if cart != nil {
			err := h.db.QueryRowContext(ctx, `SELECT quantity FROM cart_items WHERE id = ? AND cart_id = ? AND product_id = ?`, itemID, cart.id, productID).Scan(&existingQuantity)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				h.fail(w, err)
				return
			}
			found = err == nil
		}
		if !found {
			laravel.WriteError(w, http.StatusNotFound, "Cart item not found.", "")
			return
		}
	}

	optionsByProduct, _, err := h.options(ctx, []int64{productID})
	if err != nil {
		h.fail(w, err)
		return
	}
	options := optionsByProduct[productID]
	env := map[int64]any{}
	for _, o := range options {
		var e sql.NullString
		if err := h.db.QueryRowContext(ctx, `SELECT env_variable FROM config_options WHERE id = ?`, o.id).Scan(&e); err != nil {
			h.fail(w, err)
			return
		}
		if e.Valid {
			env[o.id] = e.String
		} else {
			env[o.id] = nil
		}
	}
	chosen := map[int64]any{}
	for _, o := range options {
		value, _ := laravel.Field(submitted, strconv.FormatInt(o.id, 10))
		kind := ""
		if o.kind != nil {
			kind = *o.kind
		}
		switch {
		case kind == "text" || kind == "number":
			chosen[o.id] = value
		case kind == "checkbox":
			chosen[o.id] = checkedBox(value)
		default:
			if value == nil && len(o.children) > 0 {
				value = o.children[0].id
			}
			chosen[o.id] = value
		}
	}

	planValue, _ := laravel.Field(input, "plan_id")
	if planValue == nil {
		errs.Add("plan_id", "required", nil)
	} else {
		planID, valid := intField(planValue)
		exists := false
		if valid {
			if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM plans WHERE id = ? AND priceable_id = ? AND priceable_type = 'App\\Models\\Product')`, planID, productID).Scan(&exists); err != nil {
				h.fail(w, err)
				return
			}
		}
		if !exists {
			errs.Add("plan_id", "exists", nil)
		}
	}
	for _, o := range options {
		key := "config_options." + strconv.FormatInt(o.id, 10)
		value := chosen[o.id]
		kind := ""
		if o.kind != nil {
			kind = *o.kind
		}
		switch kind {
		case "text":
			switch v := value.(type) {
			case nil:
				errs.AddNamed(key, o.name, "required", nil)
			case string:
				if utf8.RuneCountInString(v) > 255 {
					errs.AddNamed(key, o.name, "max.string", map[string]string{"max": "255"})
				}
			default:
				errs.AddNamed(key, o.name, "string", nil)
			}
		case "number":
			switch v := value.(type) {
			case nil:
				errs.AddNamed(key, o.name, "required", nil)
			case json.Number:
			case string:
				if !phpNumericString(v) {
					errs.AddNamed(key, o.name, "numeric", nil)
				}
			default:
				errs.AddNamed(key, o.name, "numeric", nil)
			}
		case "checkbox":
		default:
			if value == nil {
				errs.AddNamed(key, o.name, "required", nil)
				continue
			}
			s, ok := scalarString(value)
			allowed := false
			for _, child := range o.children {
				allowed = allowed || (ok && s == strconv.FormatInt(child.id, 10))
			}
			if !allowed {
				errs.AddNamed(key, o.name, "in", nil)
			}
		}
	}
	validateCheckoutFields(errs, fields, checkoutValues)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	planID, _ := intField(planValue)

	if allowQuantity == "disabled" && cart != nil {
		var duplicate bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cart_items WHERE cart_id = ? AND product_id = ? AND id != ?)`, cart.id, productID, itemID).Scan(&duplicate); err != nil {
			h.fail(w, err)
			return
		}
		if duplicate {
			laravel.WriteValidation(w, "product_id", "This product is already in your cart and cannot be added again.")
			return
		}
	}
	quantity := int64(1)
	if itemValue != nil && itemID != 0 {
		quantity = existingQuantity
	}

	user, signedIn := reqctx.UserID(ctx)
	key := "cart-add:ip:" + reqctx.ClientIP(ctx)
	if signedIn {
		key = "cart-add:user:" + strconv.FormatInt(user, 10)
	}
	if h.couponAttempts.tooMany(key, 10) {
		laravel.WriteValidation(w, "product_id", "You are adding items too quickly. Please wait a moment and try again.")
		return
	}
	h.couponAttempts.hit(key, time.Minute)

	if cart == nil {
		cart = &activeCart{ulid: laravel.NewULID()}
		currency, _ := settings.PHPString(h.setting(ctx, "default_currency"))
		cart.currency = currency
		var owner any
		if signedIn {
			owner = user
		}
		res, err := h.db.ExecContext(ctx, `INSERT INTO carts (ulid, user_id, currency_code, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, cart.ulid, owner, nullIfEmpty(currency), h.now(), h.now())
		if err != nil {
			h.fail(w, err)
			return
		}
		if cart.id, err = res.LastInsertId(); err != nil {
			h.fail(w, err)
			return
		}
		header = cart.ulid
	}
	if itemValue == nil || itemID == 0 {
		var count int64
		if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cart_items WHERE cart_id = ?`, cart.id).Scan(&count); err != nil {
			h.fail(w, err)
			return
		}
		if count >= maxCartItems {
			laravel.WriteValidation(w, "product_id", "Your cart cannot contain more than 15 items.")
			return
		}
	}

	snapshot := make([]any, 0, len(options))
	for _, o := range options {
		kind := ""
		if o.kind != nil {
			kind = *o.kind
		}
		entry := phpstr.OrderedObject{
			{Key: "option_id", Value: o.id}, {Key: "option_name", Value: o.name}, {Key: "option_type", Value: o.kind}, {Key: "option_env_variable", Value: env[o.id]},
		}
		value := phpJSONValue(chosen[o.id])
		switch kind {
		case "checkbox":
			var first any
			label := "No"
			if chosen[o.id] == true {
				label = "Yes"
				if len(o.children) > 0 {
					first = o.children[0].id
				}
			}
			entry = append(entry, phpstr.KeyValue{Key: "value", Value: first}, phpstr.KeyValue{Key: "value_name", Value: label})
		case "text", "number":
			entry = append(entry, phpstr.KeyValue{Key: "value", Value: value}, phpstr.KeyValue{Key: "value_name", Value: value})
		default:
			var valueName any
			s, _ := scalarString(chosen[o.id])
			for _, child := range o.children {
				if s == strconv.FormatInt(child.id, 10) {
					valueName = child.name
					break
				}
			}
			entry = append(entry, phpstr.KeyValue{Key: "value", Value: value}, phpstr.KeyValue{Key: "value_name", Value: valueName})
		}
		snapshot = append(snapshot, entry)
	}
	configJSON := phpstr.JSONEncode(snapshot)
	now := h.now()
	if itemValue != nil && itemID != 0 {
		if _, err := h.db.ExecContext(ctx, `UPDATE cart_items SET product_id = ?, plan_id = ?, config_options = ?, checkout_config = ?, quantity = ?, updated_at = ? WHERE id = ?`,
			productID, planID, configJSON, snapshotCheckout(fields, checkoutValues), quantity, now, itemID); err != nil {
			h.fail(w, err)
			return
		}
	} else if _, err := h.db.ExecContext(ctx, `INSERT INTO cart_items (product_id, plan_id, config_options, checkout_config, quantity, cart_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		productID, planID, configJSON, snapshotCheckout(fields, checkoutValues), quantity, cart.id, now, now); err != nil {
		h.fail(w, err)
		return
	}

	if cart.couponID.Valid {
		var code string
		err := h.db.QueryRowContext(ctx, `SELECT code FROM coupons WHERE id = ?`, cart.couponID.Int64).Scan(&code)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			h.fail(w, err)
			return
		}
		keep := false
		if err == nil {
			_, message, err := h.checkCoupon(ctx, cart, code)
			if err != nil {
				h.fail(w, err)
				return
			}
			if message == "" {
				rules, err := h.rules(ctx, user)
				if err != nil {
					h.fail(w, err)
					return
				}
				cpn, err := h.coupon(ctx, cart.couponID.Int64)
				if err != nil {
					h.fail(w, err)
					return
				}
				items, _, err := h.cartItems(ctx, cart.id, cart.currency, rules, cpn)
				if err != nil {
					h.fail(w, err)
					return
				}
				for _, it := range items {
					keep = keep || it.Discount != nil
				}
			}
		} else {
			keep = true
		}
		if !keep {
			if _, err := h.db.ExecContext(ctx, `UPDATE carts SET coupon_id = NULL, updated_at = ? WHERE id = ?`, h.now(), cart.id); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	h.renderCart(w, r, header, http.StatusCreated)
}
