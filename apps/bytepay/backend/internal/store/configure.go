package store

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) Configure(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	found, err := h.categories(ctx, `slug = ? ORDER BY id LIMIT 1`, r.PathValue("category"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(found) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Category].`, "")
		return
	}
	var productID int64
	var server sql.NullInt64
	err = h.db.QueryRowContext(ctx, `SELECT id, server_id FROM products WHERE category_id = ? AND slug = ? AND hidden = 0 ORDER BY id LIMIT 1`, found[0].id, r.PathValue("product")).Scan(&productID, &server)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Product].`, "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}

	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	planValue, _ := laravel.Field(input, "plan_id")
	planID, planOK := intField(planValue)
	if planValue != nil && !planOK {
		errs.Add("plan_id", "integer", nil)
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
	fields, supported, err := h.checkoutFields(ctx, productID, server, checkoutValues)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !supported {
		reqctx.ToLaravel(w, r)
		return
	}

	planSets, err := h.plans(ctx, productMorph, []int64{productID})
	if err != nil {
		h.fail(w, err)
		return
	}
	optionsByProduct, childPlans, err := h.options(ctx, []int64{productID})
	if err != nil {
		h.fail(w, err)
		return
	}
	pr, err := h.pricing(ctx, planSets, childPlans)
	if err != nil {
		h.fail(w, err)
		return
	}
	available := pr.available(planSets[productID])
	var chosen *plan
	if planValue != nil {
		for _, pl := range available {
			if pl.ID == planID {
				chosen = pl
				break
			}
		}
	}
	if chosen == nil && len(available) > 0 {
		chosen = available[0]
	}
	if chosen == nil {
		laravel.WriteError(w, http.StatusNotFound, "This product has no available plans.", "")
		return
	}

	defaults := laravel.Object{}
	total, setup, currency := pr.planRaw(chosen)
	for _, o := range optionsByProduct[productID] {
		value, _ := laravel.Field(submitted, strconv.FormatInt(o.id, 10))
		kind := ""
		if o.kind != nil {
			kind = *o.kind
		}
		switch {
		case kind == "text" || kind == "number":
			defaults = append(defaults, laravel.Pair{Key: strconv.FormatInt(o.id, 10), Value: phpJSONValue(value)})
		case kind == "checkbox":
			checked := checkedBox(value)
			defaults = append(defaults, laravel.Pair{Key: strconv.FormatInt(o.id, 10), Value: checked})
			if checked && len(o.children) > 0 {
				amount, fee := pr.childRaw(childPlans[o.children[0].id], chosen)
				total, setup = total+amount, setup+fee
			}
		default:
			if value == nil && len(o.children) > 0 {
				value = o.children[0].id
			}
			defaults = append(defaults, laravel.Pair{Key: strconv.FormatInt(o.id, 10), Value: phpJSONValue(value)})
			s, _ := scalarString(value)
			if id, ok := value.(int64); ok {
				s = strconv.FormatInt(id, 10)
			}
			for _, child := range o.children {
				if s == strconv.FormatInt(child.id, 10) {
					amount, fee := pr.childRaw(childPlans[child.id], chosen)
					total, setup = total+amount, setup+fee
					break
				}
			}
		}
	}

	user, _ := reqctx.UserID(ctx)
	rules, err := h.rules(ctx, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	price := rules.New(total, setup, currency, true)
	quote := map[string]any{"free": false, "available": currency != nil, "price": nil, "setup_fee": nil, "total": nil, "tax": nil}
	if currency != nil {
		quote["price"] = money.Make(price.Price, currency)
		if price.SetupFee > 0 {
			quote["setup_fee"] = money.Make(price.SetupFee, currency)
		}
		quote["total"] = money.Make(price.Total(), currency)
		if price.Tax > 0 {
			quote["tax"] = money.Make(price.TotalTax(), currency)
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"plan_id": chosen.ID, "config_options": defaults, "checkout_config": defaultCheckout(fields, checkoutValues), "checkout_fields": presentFields(fields), "quote": quote,
	}})
}
