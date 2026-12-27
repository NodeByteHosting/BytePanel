package store

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const serviceMorph = `App\Models\Service`

type upgradeService struct {
	id, userID, productID, quantity int64
	status, currency                string
	expires                         sql.NullTime
	couponID                        sql.NullInt64
	plan                            *plan
	configs                         []serviceConfig
}

type serviceConfig struct {
	optionID int64
	valueID  sql.NullInt64
}

type upgradeOption struct {
	id       int64
	name     string
	kind     *string
	children []optionChild
}

type optionChild struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type upgradeTarget struct {
	ID      int64        `json:"id"`
	Name    string       `json:"name"`
	Current bool         `json:"current"`
	Price   *money.Money `json:"price"`
}

type product struct {
	id    int64
	name  string
	stock sql.NullInt64
	plans []*plan
}

func (h *Handlers) UpgradeOptions(w http.ResponseWriter, r *http.Request) {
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
		laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]string{"message": "This service is not upgradable.", "code": "not_upgradable"})
		return
	}

	query := r.URL.Query()
	errs := validate.New(ctx)
	requested, hasProduct := errs.Int("product_id", query, nil, nil)
	if values, ok := query["config_options"]; ok && len(values) > 0 && values[0] != "" {
		errs.Add("config_options", "array", nil)
	}
	if errs.Failed() {
		errs.Write(w)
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
	chosen := current[0]
	if hasProduct {
		for _, t := range targets {
			if t.id == requested {
				chosen = t
				break
			}
		}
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
	productPlans := map[int64][]*plan{}
	for _, t := range targets {
		productPlans[t.id] = t.plans
	}
	pr, err := h.pricing(ctx, productPlans, childPlans)
	if err != nil {
		h.fail(w, err)
		return
	}
	currencies, err := money.LoadCurrencies(ctx, h.db, []string{svc.currency})
	if err != nil {
		h.fail(w, err)
		return
	}
	serviceCurrency := currencies[svc.currency]

	selected := laravel.Object{}
	currentValues := map[int64]sql.NullInt64{}
	for _, c := range svc.configs {
		currentValues[c.optionID] = c.valueID
	}
	for _, o := range options {
		key := strconv.FormatInt(o.id, 10)
		var value any
		if v, ok := query["config_options["+key+"]"]; ok && len(v) > 0 && v[0] != "" {
			value = v[0]
		} else if v, ok := currentValues[o.id]; ok && v.Valid {
			value = v.Int64
		} else if len(o.children) > 0 {
			value = o.children[0].ID
		}
		selected = append(selected, laravel.Pair{Key: key, Value: value})
	}

	outTargets := []upgradeTarget{}
	for _, t := range targets {
		target := upgradeTarget{ID: t.id, Name: t.name, Current: t.id == svc.productID}
		if pl := pr.planFor(t.plans, svc); pl != nil {
			amount := 0.0
			if pl.Type != "free" {
				for _, p := range pl.prices {
					if p.code == svc.currency {
						amount = p.amount
						break
					}
				}
			}
			m := money.Make(amount, serviceCurrency)
			target.Price = &m
		}
		outTargets = append(outTargets, target)
	}

	outOptions := []map[string]any{}
	for _, o := range options {
		children := o.children
		if children == nil {
			children = []optionChild{}
		}
		outOptions = append(outOptions, map[string]any{"id": o.id, "name": o.name, "type": o.kind, "children": children})
	}

	total, err := h.upgradeQuote(ctx, pr, svc, current[0], chosen, options, selected, childPlans)
	if err != nil {
		h.fail(w, err)
		return
	}
	creditOnDowngrade := true
	if value, ok := h.settings.Get(ctx, "credits_on_downgrade"); ok && value != nil {
		creditOnDowngrade = settings.Truthy(value)
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"product_id":     chosen.id,
		"targets":        outTargets,
		"config_options": outOptions,
		"values":         selected,
		"quote": map[string]any{
			"amount":              money.Make(total, serviceCurrency),
			"credit_on_downgrade": creditOnDowngrade,
		},
	}})
}

func (h *Handlers) upgradeService(ctx context.Context, user, id int64) (*upgradeService, error) {
	svc := &upgradeService{}
	var planID int64
	err := h.db.QueryRowContext(ctx,
		`SELECT id, user_id, product_id, plan_id, quantity, status, currency_code, expires_at, coupon_id FROM services WHERE user_id = ? AND id = ?`, user, id,
	).Scan(&svc.id, &svc.userID, &svc.productID, &planID, &svc.quantity, &svc.status, &svc.currency, &svc.expires, &svc.couponID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	plans, err := h.plansByID(ctx, []int64{planID})
	if err != nil {
		return nil, err
	}
	svc.plan = plans[planID]
	if svc.plan == nil {
		return nil, errors.New("service plan missing")
	}

	rows, err := h.db.QueryContext(ctx, `SELECT config_option_id, config_value_id FROM service_configs WHERE configurable_type = ? AND configurable_id = ? ORDER BY id`, serviceMorph, svc.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c serviceConfig
		if err := rows.Scan(&c.optionID, &c.valueID); err != nil {
			return nil, err
		}
		svc.configs = append(svc.configs, c)
	}
	return svc, rows.Err()
}

func (h *Handlers) loadProducts(ctx context.Context, ids []int64) ([]*product, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := h.db.QueryContext(ctx, `SELECT id, name, stock FROM products WHERE id IN (`+placeholders(len(ids))+`)`, anys(ids)...)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*product{}
	for rows.Next() {
		p := &product{}
		if err := rows.Scan(&p.id, &p.name, &p.stock); err != nil {
			rows.Close()
			return nil, err
		}
		byID[p.id] = p
	}
	rows.Close()
	plans, err := h.plans(ctx, productMorph, ids)
	if err != nil {
		return nil, err
	}
	out := []*product{}
	for _, id := range ids {
		if p := byID[id]; p != nil {
			p.plans = plans[id]
			out = append(out, p)
		}
	}
	return out, nil
}

func (h *Handlers) productUpgrades(ctx context.Context, svc *upgradeService) ([]*product, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT upgrade_id FROM product_upgrades WHERE product_id = ? ORDER BY id`, svc.productID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()

	products, err := h.loadProducts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := []*product{}
	for _, p := range products {
		if p.stock.Valid && p.stock.Int64-svc.quantity < 0 {
			continue
		}
		for _, pl := range p.plans {
			if samePtr(pl.BillingUnit, svc.plan.BillingUnit) && samePtr(pl.BillingPeriod, svc.plan.BillingPeriod) {
				out = append(out, p)
				break
			}
		}
	}
	return out, nil
}

func (h *Handlers) upgradableOptions(ctx context.Context, productID int64) ([]upgradeOption, error) {
	rows, err := h.db.QueryContext(ctx,
		`SELECT o.id, o.name, o.type FROM config_options o JOIN config_option_products cp ON cp.config_option_id = o.id
		WHERE cp.product_id = ? AND o.hidden = 0 AND o.upgradable = 1 ORDER BY o.sort ASC, o.id DESC`, productID)
	if err != nil {
		return nil, err
	}
	var out []upgradeOption
	for rows.Next() {
		var o upgradeOption
		var kind sql.NullString
		if err := rows.Scan(&o.id, &o.name, &kind); err != nil {
			rows.Close()
			return nil, err
		}
		o.kind = nullable(kind)
		out = append(out, o)
	}
	rows.Close()
	for i := range out {
		children, err := h.db.QueryContext(ctx, `SELECT id, name FROM config_options WHERE parent_id = ? ORDER BY sort, id`, out[i].id)
		if err != nil {
			return nil, err
		}
		for children.Next() {
			var c optionChild
			if err := children.Scan(&c.ID, &c.Name); err != nil {
				children.Close()
				return nil, err
			}
			out[i].children = append(out[i].children, c)
		}
		children.Close()
	}
	return out, nil
}

func (pr *storePricing) planFor(plans []*plan, svc *upgradeService) *plan {
	currency := svc.currency
	for _, pl := range pr.availableIn(plans, &currency) {
		if looseIntEq(pl.BillingPeriod, svc.plan.BillingPeriod) && looseStrEq(pl.BillingUnit, svc.plan.BillingUnit) {
			return pl
		}
	}
	return nil
}

func (h *Handlers) upgradeQuote(ctx context.Context, pr *storePricing, svc *upgradeService, from, to *product, options []upgradeOption, selected laravel.Object, childPlans map[int64][]*plan) (float64, error) {
	currency := svc.currency
	priceOf := func(plans []*plan) float64 {
		chosen, free := pr.hasPlansPrice(plans, 0, svc.plan.BillingPeriod, svc.plan.BillingUnit, &currency)
		if free || chosen == nil {
			return 0
		}
		return chosen.amount
	}
	days := billingDays(svc.plan)
	remaining := remainingDays(svc, days, h.location)
	prorate := func(oldPrice, newPrice float64) float64 {
		if !svc.expires.Valid {
			return newPrice
		}
		if days > 0 {
			return ((newPrice - oldPrice) / float64(days)) * float64(remaining)
		}
		return newPrice - oldPrice
	}

	total := 0.0
	if from.id != to.id {
		total = prorate(priceOf(from.plans), priceOf(to.plans))
	}

	for _, pair := range selected {
		var option *upgradeOption
		for i := range options {
			if strconv.FormatInt(options[i].id, 10) == pair.Key {
				option = &options[i]
				break
			}
		}
		if option == nil {
			continue
		}
		valueID, ok := looseID(pair.Value)
		if !ok {
			continue
		}
		found := false
		for _, c := range option.children {
			if c.ID == valueID {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		var oldValue *int64
		for _, c := range svc.configs {
			if c.optionID == option.id {
				if c.valueID.Valid {
					if exists, err := h.optionExists(ctx, c.valueID.Int64); err != nil {
						return 0, err
					} else if exists {
						v := c.valueID.Int64
						oldValue = &v
					}
				}
				break
			}
		}
		if oldValue != nil && *oldValue == valueID {
			continue
		}
		oldPrice := 0.0
		if oldValue != nil {
			oldPrice = priceOf(childPlans[*oldValue])
		}
		total += prorate(oldPrice, priceOf(childPlans[valueID]))
	}

	if total < 0 && svc.couponID.Valid {
		maxRefund, err := h.maxRefund(ctx, pr, svc, days, remaining, childPlans)
		if err != nil {
			return 0, err
		}
		total = math.Max(total, -maxRefund)
	}
	return total, nil
}

func (h *Handlers) optionExists(ctx context.Context, id int64) (bool, error) {
	var exists bool
	err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM config_options WHERE id = ?)`, id).Scan(&exists)
	return exists, err
}

func (h *Handlers) maxRefund(ctx context.Context, pr *storePricing, svc *upgradeService, days, remaining int, childPlans map[int64][]*plan) (float64, error) {
	if !svc.expires.Valid {
		return 0, nil
	}
	paid, err := h.servicePrice(ctx, pr, svc, childPlans)
	if err != nil {
		return 0, err
	}
	if days > 0 {
		return (paid / float64(days)) * float64(remaining), nil
	}
	return paid, nil
}

func (h *Handlers) servicePrice(ctx context.Context, pr *storePricing, svc *upgradeService, childPlans map[int64][]*plan) (float64, error) {
	price := 0.0
	if svc.plan.Type != "free" {
		for _, p := range svc.plan.prices {
			if p.code == svc.currency {
				price = p.amount
				break
			}
		}
	}
	currency := svc.currency
	for _, c := range svc.configs {
		if !c.valueID.Valid {
			continue
		}
		if exists, err := h.optionExists(ctx, c.valueID.Int64); err != nil || !exists {
			if err != nil {
				return 0, err
			}
			continue
		}
		plans := childPlans[c.valueID.Int64]
		chosen, free := pr.hasPlansPrice(plans, 0, svc.plan.BillingPeriod, svc.plan.BillingUnit, &currency)
		if !free && chosen != nil {
			price += chosen.amount
		}
	}

	if svc.couponID.Valid {
		cpn, err := h.coupon(ctx, svc.couponID.Int64)
		if err != nil {
			return 0, err
		}
		if cpn != nil {
			var recurring sql.NullInt64
			if err := h.db.QueryRowContext(ctx, `SELECT recurring FROM coupons WHERE id = ?`, svc.couponID.Int64).Scan(&recurring); err != nil {
				return 0, err
			}
			var paidInvoices int64
			if err := h.db.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM invoices i JOIN invoice_items ii ON ii.invoice_id = i.id
				WHERE ii.reference_type = ? AND ii.reference_id = ? AND i.status = 'paid'`, serviceMorph, svc.id).Scan(&paidInvoices); err != nil {
				return 0, err
			}
			if recurring.Int64 == 0 || paidInvoices+1 <= recurring.Int64 {
				price -= cpn.discount(price, "price")
			}
		}
	}

	rules, err := h.rules(ctx, svc.userID)
	if err != nil {
		return 0, err
	}
	p := rules.New(price, 0, nil, true)
	return parseFloat(money.NumberFormat(p.Price, 2, ".", "")), nil
}

func billingDays(pl *plan) int {
	if pl.BillingPeriod == nil || pl.BillingUnit == nil {
		return 0
	}
	period := int(*pl.BillingPeriod)
	switch *pl.BillingUnit {
	case "day":
		return period
	case "week":
		return period * 7
	case "month":
		return period * 30
	case "year":
		return period * 365
	}
	return 0
}

func remainingDays(svc *upgradeService, days int, loc *time.Location) int {
	if !svc.expires.Valid {
		return 0
	}
	e := svc.expires.Time.In(loc)
	n := time.Now().In(loc)
	a := time.Date(e.Year(), e.Month(), e.Day(), 0, 0, 0, 0, time.UTC)
	b := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
	diff := int(math.Abs(a.Sub(b).Hours() / 24))
	return min(diff, days)
}

func samePtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func looseIntEq(a, b *int64) bool {
	av, bv := int64(0), int64(0)
	if a != nil {
		av = *a
	}
	if b != nil {
		bv = *b
	}
	return av == bv
}

func looseStrEq(a, b *string) bool {
	av, bv := "", ""
	if a != nil {
		av = *a
	}
	if b != nil {
		bv = *b
	}
	return av == bv
}

func looseID(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n, err == nil
	}
	return 0, false
}

func parseFloat(value string) float64 {
	f, _ := strconv.ParseFloat(value, 64)
	return f
}
