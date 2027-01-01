package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/pricing"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/richtext"
	"nodebytehosting/bytepay-backend/internal/settings"
)

var cartULID = regexp.MustCompile(`(?i)^[0-9A-HJKMNP-TV-Z]{26}$`)

type cartProduct struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Slug          *string `json:"slug"`
	CategorySlug  *string `json:"category_slug"`
	CategoryName  *string `json:"category_name"`
	Description   *string `json:"description"`
	ImageURL      *string `json:"image_url"`
	AllowQuantity string  `json:"allow_quantity"`
}

type cartOption struct {
	Name  json.RawMessage `json:"name"`
	Value string          `json:"value"`
}

type cartItem struct {
	ID             int64           `json:"id"`
	Quantity       int64           `json:"quantity"`
	Product        cartProduct     `json:"product"`
	Plan           PlanSummary     `json:"plan"`
	ConfigOptions  []cartOption    `json:"config_options"`
	ConfigValues   laravel.Object  `json:"config_values"`
	CheckoutConfig json.RawMessage `json:"checkout_config"`
	Price          money.Money     `json:"price"`
	SetupFee       *money.Money    `json:"setup_fee"`
	Discount       *money.Money    `json:"discount"`
	Total          money.Money     `json:"total"`

	calc       pricing.Price
	discounted bool
	plan       *plan
	selections []selection
	checkout   sql.NullString
}

type cartCoupon struct {
	Code  string  `json:"code"`
	Type  string  `json:"type"`
	Value float64 `json:"value"`
}

type coupon struct {
	cartCoupon
	appliesTo string
	products  map[int64]bool
}

type selection struct {
	optionID  json.RawMessage
	value     json.RawMessage
	fields    map[string]json.RawMessage
	keyString string
}

func (h *Handlers) Cart(w http.ResponseWriter, r *http.Request) {
	h.renderCart(w, r, r.Header.Get("X-Panel-Cart"), http.StatusOK)
}

func (h *Handlers) renderCart(w http.ResponseWriter, r *http.Request, header string, status int) {
	ctx := r.Context()
	tos := h.setting(ctx, "tos")
	if !settings.Truthy(tos) {
		tos = nil
	}
	empty := map[string]any{
		"cart_id": nil, "currency": h.setting(ctx, "default_currency"), "items": []any{},
		"coupon": nil, "total": nil, "tax": nil, "tos_url": tos,
	}

	if header == "" || !cartULID.MatchString(header) {
		laravel.WriteJSON(w, status, map[string]any{"data": empty})
		return
	}

	var cartID int64
	var ulid, currencyCode string
	var owner, couponID sql.NullInt64
	err := h.db.QueryRowContext(ctx, `SELECT id, ulid, user_id, coupon_id, currency_code FROM carts WHERE ulid = ? ORDER BY id LIMIT 1`, strings.ToLower(header)).
		Scan(&cartID, &ulid, &owner, &couponID, &currencyCode)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteJSON(w, status, map[string]any{"data": empty})
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	user, signedIn := reqctx.UserID(ctx)
	if owner.Valid && signedIn && owner.Int64 != user {
		laravel.WriteJSON(w, status, map[string]any{"data": empty})
		return
	}

	rules, err := h.rules(ctx, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	var cpn *coupon
	if couponID.Valid {
		if cpn, err = h.coupon(ctx, couponID.Int64); err != nil {
			h.fail(w, err)
			return
		}
	}

	items, totals, err := h.cartItems(ctx, cartID, currencyCode, rules, cpn)
	if err != nil {
		h.fail(w, err)
		return
	}
	currencies, err := money.LoadCurrencies(ctx, h.db, []string{currencyCode})
	if err != nil {
		h.fail(w, err)
		return
	}
	cartCurrency := currencies[currencyCode]

	data := map[string]any{
		"cart_id": ulid, "currency": currencyCode, "items": items,
		"coupon": nil, "total": nil, "tax": nil, "tos_url": tos,
	}
	if cpn != nil {
		data["coupon"] = cpn.cartCoupon
	}
	if len(items) > 0 {
		total := rules.New(totals, 0, cartCurrency, false)
		data["total"] = money.Make(total.Price, cartCurrency)
		if total.Tax > 0 {
			data["tax"] = money.Make(total.Tax, cartCurrency)
		}
	}
	laravel.WriteJSON(w, status, map[string]any{"data": data})
}

func (h *Handlers) rules(ctx context.Context, user int64) (pricing.Rules, error) {
	rules := pricing.Rules{
		TaxEnabled: settings.Truthy(h.setting(ctx, "tax_enabled")),
		Exclusive:  h.setting(ctx, "tax_type") != nil && h.setting(ctx, "tax_type") != "inclusive",
	}
	if !rules.TaxEnabled {
		return rules, nil
	}
	tax, err := pricing.UserTax(ctx, h.db, user)
	rules.Tax = tax
	return rules, err
}

func (h *Handlers) coupon(ctx context.Context, id int64) (*coupon, error) {
	c := &coupon{products: map[int64]bool{}}
	var value sql.NullFloat64
	err := h.db.QueryRowContext(ctx, `SELECT code, type, value, applies_to FROM coupons WHERE id = ?`, id).Scan(&c.Code, &c.Type, &value, &c.appliesTo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.Value = value.Float64
	rows, err := h.db.QueryContext(ctx, `SELECT product_id FROM coupon_products WHERE coupon_id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var product int64
		if err := rows.Scan(&product); err != nil {
			return nil, err
		}
		c.products[product] = true
	}
	return c, rows.Err()
}

func (c *coupon) discount(price float64, kind string) float64 {
	if c.appliesTo != "all" && c.appliesTo != kind {
		return 0
	}
	discount := 0.0
	switch c.Type {
	case "percentage":
		discount = price * c.Value / 100
	case "fixed":
		discount = c.Value
	}
	if price < discount {
		discount = price
	}
	return discount
}

func (h *Handlers) cartItems(ctx context.Context, cartID int64, currencyCode string, rules pricing.Rules, cpn *coupon) ([]cartItem, float64, error) {
	rows, err := h.db.QueryContext(ctx,
		`SELECT ci.id, ci.quantity, ci.config_options, ci.checkout_config, ci.plan_id,
			p.id, p.name, p.slug, p.description, p.image, p.allow_quantity, c.slug, c.name
		FROM cart_items ci
		JOIN products p ON p.id = ci.product_id
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE ci.cart_id = ? ORDER BY ci.id`, cartID)
	if err != nil {
		return nil, 0, err
	}
	type row struct {
		item    cartItem
		options sql.NullString
		planID  int64
	}
	var list []row
	var productIDs, planIDs []int64
	for rows.Next() {
		var it row
		var slug, description, image, categorySlug, categoryName, checkout sql.NullString
		if err := rows.Scan(&it.item.ID, &it.item.Quantity, &it.options, &checkout, &it.planID,
			&it.item.Product.ID, &it.item.Product.Name, &slug, &description, &image, &it.item.Product.AllowQuantity, &categorySlug, &categoryName); err != nil {
			rows.Close()
			return nil, 0, err
		}
		it.item.Product.Slug, it.item.Product.CategorySlug, it.item.Product.CategoryName = nullable(slug), nullable(categorySlug), nullable(categoryName)
		it.item.Product.Description = richtext.ToHTML(nullable(description))
		it.item.Product.ImageURL = storageURL(image)
		it.item.CheckoutConfig = jsonObject(checkout)
		it.item.checkout = checkout
		list = append(list, it)
		productIDs = append(productIDs, it.item.Product.ID)
		planIDs = append(planIDs, it.planID)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(list) == 0 {
		return []cartItem{}, 0, err
	}

	plans, err := h.plansByID(ctx, planIDs)
	if err != nil {
		return nil, 0, err
	}
	options, childPlans, err := h.options(ctx, unique(productIDs))
	if err != nil {
		return nil, 0, err
	}
	pr, err := h.pricing(ctx, map[int64][]*plan{0: valuesOf(plans)}, childPlans)
	if err != nil {
		return nil, 0, err
	}
	currencies, err := money.LoadCurrencies(ctx, h.db, []string{currencyCode})
	if err != nil {
		return nil, 0, err
	}
	cartCurrency := currencies[currencyCode]

	items := []cartItem{}
	sum := 0.0
	for _, it := range list {
		pl := plans[it.planID]
		if pl == nil {
			continue
		}
		it.item.Plan = pl.PlanSummary
		it.item.plan = pl
		selections := parseSelections(it.options)
		it.item.selections = selections
		it.item.ConfigOptions, it.item.ConfigValues = presentSelections(selections)

		total, setup, currency := pr.planRaw(pl)
		for _, o := range options[it.item.Product.ID] {
			selected := findSelection(selections, o.id)
			kind := ""
			if o.kind != nil {
				kind = *o.kind
			}
			if kind == "checkbox" && selected != nil && truthyJSON(selected.value) {
				if len(o.children) > 0 {
					amount, fee := pr.childRaw(childPlans[o.children[0].id], pl)
					total, setup = total+amount, setup+fee
				}
				continue
			}
			if kind == "text" || kind == "number" || kind == "checkbox" {
				continue
			}
			if selected == nil || isNull(selected.value) {
				continue
			}
			for _, child := range o.children {
				if looseEqualsID(selected.value, child.id) {
					amount, fee := pr.childRaw(childPlans[child.id], pl)
					total, setup = total+amount, setup+fee
					break
				}
			}
		}

		price := rules.New(total, setup, currency, true)
		if cpn != nil && (len(cpn.products) == 0 || cpn.products[it.item.Product.ID]) {
			pd := cpn.discount(price.Price, "price")
			sd := cpn.discount(price.SetupFee, "setup_fee")
			price.Price -= pd
			price.SetupFee -= sd
			price.Discount = pd + sd
			it.item.discounted = true
		}
		it.item.calc = price

		qty := float64(it.item.Quantity)
		it.item.Price = money.Make(price.Price, cartCurrency)
		if price.SetupFee > 0 {
			fee := money.Make(price.SetupFee, cartCurrency)
			it.item.SetupFee = &fee
		}
		if price.Discount > 0 {
			discount := money.Make(price.Discount*qty, cartCurrency)
			it.item.Discount = &discount
		}
		it.item.Total = money.Make(price.Total()*qty, cartCurrency)
		sum += price.Total() * qty
		items = append(items, it.item)
	}
	return items, sum, nil
}

func (h *Handlers) plansByID(ctx context.Context, ids []int64) (map[int64]*plan, error) {
	out := map[int64]*plan{}
	rows, err := h.db.QueryContext(ctx,
		`SELECT id, name, type, billing_period, billing_unit FROM plans WHERE id IN (`+placeholders(len(ids))+`)`, anys(ids)...)
	if err != nil {
		return nil, err
	}
	var planIDs []int64
	for rows.Next() {
		pl := &plan{}
		if err := rows.Scan(&pl.ID, &pl.Name, &pl.Type, &pl.BillingPeriod, &pl.BillingUnit); err != nil {
			rows.Close()
			return nil, err
		}
		out[pl.ID] = pl
		planIDs = append(planIDs, pl.ID)
	}
	rows.Close()
	if len(planIDs) == 0 {
		return out, rows.Err()
	}
	rows, err = h.db.QueryContext(ctx,
		`SELECT plan_id, currency_code, price, setup_fee FROM prices WHERE plan_id IN (`+placeholders(len(planIDs))+`) ORDER BY id`, anys(planIDs)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var planID int64
		var p price
		var amount, setup sql.NullFloat64
		if err := rows.Scan(&planID, &p.code, &amount, &setup); err != nil {
			return nil, err
		}
		p.amount, p.setupFee = amount.Float64, setup.Float64
		out[planID].prices = append(out[planID].prices, p)
	}
	return out, rows.Err()
}

func (pr *storePricing) planRaw(pl *plan) (float64, float64, *money.Currency) {
	if pl.Type == "free" {
		if pr.currency != nil {
			return 0, 0, pr.currencies[*pr.currency]
		}
		return 0, 0, nil
	}
	p, ok := pr.find(pl)
	if !ok {
		return 0, 0, nil
	}
	return p.amount, p.setupFee, pr.currencies[p.code]
}

func (pr *storePricing) childRaw(plans []*plan, productPlan *plan) (float64, float64) {
	chosen, free := pr.childPick(plans, productPlan.BillingPeriod, productPlan.BillingUnit)
	if free || chosen == nil {
		return 0, 0
	}
	return chosen.amount, chosen.setupFee
}

func parseSelections(raw sql.NullString) []selection {
	if !raw.Valid {
		return nil
	}
	var values []json.RawMessage
	trimmed := bytes.TrimSpace([]byte(raw.String))
	if len(trimmed) == 0 {
		return nil
	}
	switch trimmed[0] {
	case '[':
		json.Unmarshal(trimmed, &values)
	case '{':
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.Token()
		for dec.More() {
			dec.Token()
			var value json.RawMessage
			if dec.Decode(&value) != nil {
				break
			}
			values = append(values, value)
		}
	}
	var out []selection
	for _, value := range values {
		fields := map[string]json.RawMessage{}
		json.Unmarshal(value, &fields)
		s := selection{fields: fields, optionID: fields["option_id"], value: fields["value"]}
		s.keyString = phpKey(s.optionID)
		out = append(out, s)
	}
	return out
}

func presentSelections(list []selection) ([]cartOption, laravel.Object) {
	options := []cartOption{}
	values := laravel.Object{}
	index := map[string]int{}
	for _, s := range list {
		if !isNull(s.value) && string(s.value) != `""` {
			name := s.fields["option_name"]
			if name == nil {
				name = json.RawMessage("null")
			}
			options = append(options, cartOption{Name: name, Value: phpStringJSON(s.fields["value_name"])})
		}
		var value any = s.value
		if s.value == nil {
			value = json.RawMessage("null")
		}
		if phpStringJSON(s.fields["option_type"]) == "checkbox" {
			value = !isNull(s.value)
		}
		if i, ok := index[s.keyString]; ok {
			values[i].Value = value
			continue
		}
		index[s.keyString] = len(values)
		values = append(values, laravel.Pair{Key: s.keyString, Value: value})
	}
	return options, values
}

func findSelection(list []selection, id int64) *selection {
	for i := range list {
		if looseEqualsID(list[i].optionID, id) {
			return &list[i]
		}
	}
	return nil
}

func looseEqualsID(raw json.RawMessage, id int64) bool {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	switch x := v.(type) {
	case float64:
		return x == float64(id)
	case string:
		return strings.TrimSpace(x) == itoa(id)
	case bool:
		return x == (id != 0)
	}
	return false
}

func isNull(raw json.RawMessage) bool {
	return raw == nil || string(bytes.TrimSpace(raw)) == "null"
}

func truthyJSON(raw json.RawMessage) bool {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	return settings.Truthy(v)
}

func phpStringJSON(raw json.RawMessage) string {
	var v any
	if raw == nil || json.Unmarshal(raw, &v) != nil {
		return ""
	}
	s, _ := settings.PHPString(v)
	return s
}

func phpKey(raw json.RawMessage) string {
	var v any
	if raw == nil || json.Unmarshal(raw, &v) != nil {
		return ""
	}
	switch x := v.(type) {
	case float64:
		return itoa(int64(x))
	case bool:
		if x {
			return "1"
		}
		return "0"
	}
	s, _ := settings.PHPString(v)
	return s
}

func jsonObject(raw sql.NullString) json.RawMessage {
	if !raw.Valid {
		return json.RawMessage("{}")
	}
	trimmed := bytes.TrimSpace([]byte(raw.String))
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return json.RawMessage("{}")
	}
	switch trimmed[0] {
	case '{':
		if string(trimmed) == "{}" {
			return json.RawMessage("{}")
		}
		return json.RawMessage(trimmed)
	case '[':
		var list []json.RawMessage
		json.Unmarshal(trimmed, &list)
		obj := laravel.Object{}
		for i, v := range list {
			obj = append(obj, laravel.Pair{Key: itoa(int64(i)), Value: v})
		}
		encoded, _ := json.Marshal(obj)
		return encoded
	}
	return json.RawMessage(`{"scalar":` + string(trimmed) + `}`)
}

func valuesOf(m map[int64]*plan) []*plan {
	out := make([]*plan, 0, len(m))
	for _, p := range m {
		out = append(out, p)
	}
	return out
}

func unique(ids []int64) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (h *Handlers) setting(ctx context.Context, key string) any {
	value, _ := h.settings.Get(ctx, key)
	return value
}
