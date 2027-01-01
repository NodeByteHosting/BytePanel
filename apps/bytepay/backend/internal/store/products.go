package store

import (
	"context"
	"database/sql"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/richtext"
)

type Product struct {
	ID            int64        `json:"id"`
	Name          string       `json:"name"`
	Slug          *string      `json:"slug"`
	Category      *categoryRef `json:"category"`
	Description   *string      `json:"description"`
	ImageURL      *string      `json:"image_url"`
	InStock       bool         `json:"in_stock"`
	Stock         *int64       `json:"stock"`
	AllowQuantity string       `json:"allow_quantity"`
	StartingFrom  *startingAt  `json:"starting_from"`
	Plans         *[]planPrice `json:"plans,omitempty"`
	ConfigOptions *[]option    `json:"config_options,omitempty"`

	categoryID sql.NullInt64
	plans      []*plan
}

type PlanSummary struct {
	ID            int64   `json:"id"`
	Name          *string `json:"name"`
	Type          string  `json:"type"`
	BillingPeriod *int64  `json:"billing_period"`
	BillingUnit   *string `json:"billing_unit"`
}

type Priced struct {
	Free      bool         `json:"free"`
	Available bool         `json:"available"`
	Price     *money.Money `json:"price"`
	SetupFee  *money.Money `json:"setup_fee"`
}

type startingAt struct {
	Priced
	Plan PlanSummary `json:"plan"`
}

type planPrice struct {
	PlanSummary
	Priced
}

type option struct {
	ID          int64          `json:"id"`
	Name        string         `json:"name"`
	Description *string        `json:"description"`
	Type        *string        `json:"type"`
	Children    []optionChoice `json:"children"`
}

type optionChoice struct {
	ID     int64              `json:"id"`
	Name   string             `json:"name"`
	Prices laravel.OrderedMap `json:"prices"`
}

type plan struct {
	PlanSummary
	prices []price
}

type price struct {
	code     string
	amount   float64
	setupFee float64
}

type storePricing struct {
	currency   *string
	currencies map[string]*money.Currency
}

func (h *Handlers) products(ctx context.Context, detailed bool, where string, args ...any) ([]*Product, error) {
	rows, err := h.db.QueryContext(ctx,
		`SELECT p.id, p.name, p.slug, p.description, p.image, p.stock, p.allow_quantity, p.category_id, c.slug, c.name
		FROM products p LEFT JOIN categories c ON c.id = p.category_id WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	products := []*Product{}
	for rows.Next() {
		p := &Product{}
		var slug, description, image, categorySlug, categoryName sql.NullString
		var stock sql.NullInt64
		if err := rows.Scan(&p.ID, &p.Name, &slug, &description, &image, &stock, &p.AllowQuantity, &p.categoryID, &categorySlug, &categoryName); err != nil {
			rows.Close()
			return nil, err
		}
		p.Slug = nullable(slug)
		p.Description = richtext.ToHTML(nullable(description))
		p.ImageURL = storageURL(image)
		if stock.Valid {
			p.Stock = &stock.Int64
		}
		p.InStock = !stock.Valid || stock.Int64 > 0
		if categorySlug.Valid {
			p.Category = &categoryRef{Slug: categorySlug.String, Name: categoryName.String}
		}
		products = append(products, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(products) == 0 {
		return products, err
	}

	ids := make([]int64, len(products))
	for i, p := range products {
		ids[i] = p.ID
	}
	plans, err := h.plans(ctx, productMorph, ids)
	if err != nil {
		return nil, err
	}

	var options map[int64][]*optionRow
	var childPlans map[int64][]*plan
	if detailed {
		if options, childPlans, err = h.options(ctx, ids); err != nil {
			return nil, err
		}
	}

	pr, err := h.pricing(ctx, plans, childPlans)
	if err != nil {
		return nil, err
	}

	for _, p := range products {
		p.plans = plans[p.ID]
		available := pr.available(p.plans)

		var cheapest *plan
		var cheapestPrice Priced
		candidates := []*plan{}
		for _, pl := range available {
			if pr.planPrice(pl).Available {
				candidates = append(candidates, pl)
			}
		}
		stableSortBy(candidates, func(pl *plan) float64 {
			if pl.Type == "free" {
				return -1
			}
			return pr.rawAmount(pl)
		})
		if len(candidates) > 0 {
			cheapest = candidates[0]
			cheapestPrice = pr.planPrice(cheapest)
			p.StartingFrom = &startingAt{Priced: cheapestPrice, Plan: cheapest.PlanSummary}
		}

		if !detailed {
			continue
		}
		planList := []planPrice{}
		for _, pl := range available {
			planList = append(planList, planPrice{PlanSummary: pl.PlanSummary, Priced: pr.planPrice(pl)})
		}
		p.Plans = &planList

		optionList := []option{}
		for _, o := range options[p.ID] {
			out := option{ID: o.id, Name: o.name, Description: o.description, Type: o.kind, Children: []optionChoice{}}
			for _, child := range o.children {
				choice := optionChoice{ID: child.id, Name: child.name, Prices: laravel.OrderedMap{}}
				for _, pl := range available {
					choice.Prices = append(choice.Prices, laravel.Pair{Key: itoa(pl.ID), Value: pr.childPrice(childPlans[child.id], pl)})
				}
				out.Children = append(out.Children, choice)
			}
			optionList = append(optionList, out)
		}
		p.ConfigOptions = &optionList
	}
	return products, nil
}

func (h *Handlers) plans(ctx context.Context, morph string, ids []int64) (map[int64][]*plan, error) {
	out := map[int64][]*plan{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := h.db.QueryContext(ctx,
		`SELECT id, priceable_id, name, type, billing_period, billing_unit FROM plans
		WHERE priceable_type = ? AND priceable_id IN (`+placeholders(len(ids))+`) ORDER BY sort, id`,
		append([]any{morph}, anys(ids)...)...)
	if err != nil {
		return nil, err
	}
	index := map[int64]*plan{}
	var planIDs []int64
	for rows.Next() {
		pl := &plan{}
		var owner int64
		if err := rows.Scan(&pl.ID, &owner, &pl.Name, &pl.Type, &pl.BillingPeriod, &pl.BillingUnit); err != nil {
			rows.Close()
			return nil, err
		}
		out[owner] = append(out[owner], pl)
		index[pl.ID] = pl
		planIDs = append(planIDs, pl.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(planIDs) == 0 {
		return out, err
	}

	rows, err = h.db.QueryContext(ctx,
		`SELECT plan_id, currency_code, price, setup_fee FROM prices WHERE plan_id IN (`+placeholders(len(planIDs))+`) ORDER BY id`,
		anys(planIDs)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var planID int64
		var pr price
		var amount, setup sql.NullFloat64
		if err := rows.Scan(&planID, &pr.code, &amount, &setup); err != nil {
			return nil, err
		}
		pr.amount, pr.setupFee = amount.Float64, setup.Float64
		index[planID].prices = append(index[planID].prices, pr)
	}
	return out, rows.Err()
}

type optionRow struct {
	id          int64
	name        string
	description *string
	kind        *string
	children    []*optionRow
}

func (h *Handlers) options(ctx context.Context, productIDs []int64) (map[int64][]*optionRow, map[int64][]*plan, error) {
	rows, err := h.db.QueryContext(ctx,
		`SELECT cp.product_id, o.id, o.name, o.description, o.type FROM config_options o
		JOIN config_option_products cp ON cp.config_option_id = o.id
		WHERE cp.product_id IN (`+placeholders(len(productIDs))+`) AND o.hidden = 0
		ORDER BY o.sort ASC, o.id DESC`, anys(productIDs)...)
	if err != nil {
		return nil, nil, err
	}
	byProduct := map[int64][]*optionRow{}
	parents := map[int64][]*optionRow{}
	var parentIDs []int64
	for rows.Next() {
		var productID int64
		o := &optionRow{}
		var description, kind sql.NullString
		if err := rows.Scan(&productID, &o.id, &o.name, &description, &kind); err != nil {
			rows.Close()
			return nil, nil, err
		}
		o.description, o.kind = nullable(description), nullable(kind)
		byProduct[productID] = append(byProduct[productID], o)
		if _, ok := parents[o.id]; !ok {
			parentIDs = append(parentIDs, o.id)
		}
		parents[o.id] = append(parents[o.id], o)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(parentIDs) == 0 {
		return byProduct, map[int64][]*plan{}, err
	}

	rows, err = h.db.QueryContext(ctx,
		`SELECT id, parent_id, name FROM config_options WHERE parent_id IN (`+placeholders(len(parentIDs))+`) ORDER BY sort, id`,
		anys(parentIDs)...)
	if err != nil {
		return nil, nil, err
	}
	var childIDs []int64
	for rows.Next() {
		child := &optionRow{}
		var parent int64
		if err := rows.Scan(&child.id, &parent, &child.name); err != nil {
			rows.Close()
			return nil, nil, err
		}
		for _, o := range parents[parent] {
			o.children = append(o.children, child)
		}
		childIDs = append(childIDs, child.id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	childPlans, err := h.plans(ctx, optionMorph, childIDs)
	return byProduct, childPlans, err
}

func (h *Handlers) pricing(ctx context.Context, sets ...map[int64][]*plan) (*storePricing, error) {
	pr := &storePricing{}
	if value, ok := h.settings.Get(ctx, "default_currency"); ok && value != nil {
		code := h.settings.String(ctx, "default_currency", "")
		pr.currency = &code
	}
	codes := map[string]bool{}
	for _, set := range sets {
		for _, plans := range set {
			for _, pl := range plans {
				for _, p := range pl.prices {
					codes[p.code] = true
				}
			}
		}
	}
	list := make([]string, 0, len(codes))
	for code := range codes {
		list = append(list, code)
	}
	currencies, err := money.LoadCurrencies(ctx, h.db, list)
	pr.currencies = currencies
	return pr, err
}

func (pr *storePricing) truthyCurrency() bool {
	return pr.currency != nil && *pr.currency != "" && *pr.currency != "0"
}

func (pr *storePricing) available(plans []*plan) []*plan {
	out := []*plan{}
	for _, pl := range plans {
		if pl.Type == "free" {
			out = append(out, pl)
			continue
		}
		for _, p := range pl.prices {
			if !pr.truthyCurrency() || p.code == *pr.currency {
				out = append(out, pl)
				break
			}
		}
	}
	return out
}

func (pr *storePricing) find(pl *plan) (price, bool) {
	for _, p := range pl.prices {
		if pr.currency != nil && p.code == *pr.currency {
			return p, true
		}
	}
	return price{}, false
}

func (pr *storePricing) rawAmount(pl *plan) float64 {
	p, _ := pr.find(pl)
	return p.amount
}

func (pr *storePricing) planPrice(pl *plan) Priced {
	if pl.Type == "free" {
		return Priced{Free: true, Available: true}
	}
	p, ok := pr.find(pl)
	if !ok {
		return Priced{}
	}
	return pr.priced(p)
}

func (pr *storePricing) priced(p price) Priced {
	currency := pr.currencies[p.code]
	if currency == nil {
		return Priced{}
	}
	amount := money.Make(p.amount, currency)
	out := Priced{Available: true, Price: &amount}
	if p.setupFee > 0 {
		fee := money.Make(p.setupFee, currency)
		out.SetupFee = &fee
	}
	return out
}

func (pr *storePricing) childPrice(plans []*plan, productPlan *plan) Priced {
	chosen, free := pr.childPick(plans, productPlan.BillingPeriod, productPlan.BillingUnit)
	if free {
		return Priced{Free: true, Available: true}
	}
	if chosen == nil {
		return Priced{}
	}
	return pr.priced(*chosen)
}

func (pr *storePricing) childPick(plans []*plan, period *int64, unit *string) (*price, bool) {
	return pr.hasPlansPrice(plans, 0, period, unit, pr.currency)
}

func (pr *storePricing) availableIn(plans []*plan, currency *string) []*plan {
	out := []*plan{}
	for _, pl := range plans {
		if pl.Type == "free" {
			out = append(out, pl)
			continue
		}
		for _, p := range pl.prices {
			if !truthyCode(currency) || p.code == *currency {
				out = append(out, pl)
				break
			}
		}
	}
	return out
}

func (pr *storePricing) hasPlansPrice(plans []*plan, planID int64, period *int64, unit *string, currency *string) (*price, bool) {
	available := pr.available(plans)
	for _, pl := range available {
		if pl.Type == "free" {
			return nil, true
		}
	}

	if planID == 0 && period != nil && *period != 0 && unit != nil && *unit != "" && *unit != "0" {
		for _, pl := range available {
			if pl.BillingPeriod != nil && *pl.BillingPeriod == *period && pl.BillingUnit != nil && *pl.BillingUnit == *unit {
				planID = pl.ID
				break
			}
		}
	}

	if currency == nil {
		currency = pr.currency
	}
	for _, pl := range pr.availableIn(plans, currency) {
		if planID != 0 && pl.ID != planID {
			continue
		}
		var chosen *price
		for i, p := range pl.prices {
			if !truthyCode(currency) || p.code == *currency {
				chosen = &pl.prices[i]
			}
		}
		if chosen != nil {
			return chosen, false
		}
	}
	return nil, false
}

func truthyCode(code *string) bool {
	return code != nil && *code != "" && *code != "0"
}
