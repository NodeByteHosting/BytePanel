package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const productType = `App\Models\Product`

type Category struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description *string `json:"description"`
	ParentID    *int64  `json:"parent_id"`
	Sort        *int64  `json:"sort"`
}

type Price struct {
	CurrencyCode string  `json:"currency_code"`
	Price        float64 `json:"price"`
	SetupFee     float64 `json:"setup_fee"`
}

type Plan struct {
	ID            int64   `json:"id"`
	Name          *string `json:"name"`
	Type          string  `json:"type"`
	BillingPeriod *int64  `json:"billing_period"`
	BillingUnit   *string `json:"billing_unit"`
	Sort          *int64  `json:"sort"`
	Prices        []Price `json:"prices"`
}

type Product struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
	CategoryID  *int64  `json:"category_id"`
	Stock       *int64  `json:"stock"`
	Sort        *int64  `json:"sort"`
	Plans       []Plan  `json:"plans"`
}

type Catalog struct {
	Categories []Category `json:"categories"`
	Products   []Product  `json:"products"`
}

type Handler struct {
	db  *sql.DB
	log *slog.Logger
	ttl time.Duration

	mu      sync.Mutex
	cached  []byte
	builtAt time.Time
}

func NewHandler(db *sql.DB, log *slog.Logger) *Handler {
	return &Handler{db: db, log: log, ttl: 2 * time.Minute}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := h.body(r.Context())
	if err != nil {
		h.log.Error("catalog build failed", "error", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"message":"Server Error"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "max-age=60, public")
	w.Write(body)
}

func (h *Handler) body(ctx context.Context) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cached != nil && time.Since(h.builtAt) < h.ttl {
		return h.cached, nil
	}

	catalog, err := Build(ctx, h.db)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]Catalog{"data": catalog})
	if err != nil {
		return nil, err
	}
	h.cached, h.builtAt = body, time.Now()
	return body, nil
}

func Build(ctx context.Context, db *sql.DB) (Catalog, error) {
	catalog := Catalog{Categories: []Category{}, Products: []Product{}}

	rows, err := db.QueryContext(ctx, `SELECT id, name, slug, description, parent_id, sort FROM categories ORDER BY sort, id`)
	if err != nil {
		return catalog, err
	}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.ParentID, &c.Sort); err != nil {
			rows.Close()
			return catalog, err
		}
		catalog.Categories = append(catalog.Categories, c)
	}
	rows.Close()

	rows, err = db.QueryContext(ctx, `SELECT id, name, slug, description, category_id, stock, sort FROM products WHERE hidden = 0 ORDER BY category_id, sort`)
	if err != nil {
		return catalog, err
	}
	index := map[int64]int{}
	ids := []any{}
	for rows.Next() {
		p := Product{Plans: []Plan{}}
		if err := rows.Scan(&p.ID, &p.Name, &p.Slug, &p.Description, &p.CategoryID, &p.Stock, &p.Sort); err != nil {
			rows.Close()
			return catalog, err
		}
		index[p.ID] = len(catalog.Products)
		ids = append(ids, p.ID)
		catalog.Products = append(catalog.Products, p)
	}
	rows.Close()
	if len(ids) == 0 {
		return catalog, nil
	}

	rows, err = db.QueryContext(ctx,
		`SELECT id, priceable_id, name, type, billing_period, billing_unit, sort FROM plans WHERE priceable_type = ? AND priceable_id IN (`+placeholders(len(ids))+`) ORDER BY sort`,
		append([]any{productType}, ids...)...)
	if err != nil {
		return catalog, err
	}
	type planRef struct{ product, plan int }
	plans := map[int64]planRef{}
	planIDs := []any{}
	for rows.Next() {
		var pl Plan
		var productID int64
		if err := rows.Scan(&pl.ID, &productID, &pl.Name, &pl.Type, &pl.BillingPeriod, &pl.BillingUnit, &pl.Sort); err != nil {
			rows.Close()
			return catalog, err
		}
		pl.Prices = []Price{}
		pi := index[productID]
		plans[pl.ID] = planRef{product: pi, plan: len(catalog.Products[pi].Plans)}
		planIDs = append(planIDs, pl.ID)
		catalog.Products[pi].Plans = append(catalog.Products[pi].Plans, pl)
	}
	rows.Close()
	if len(planIDs) == 0 {
		return catalog, nil
	}

	rows, err = db.QueryContext(ctx,
		`SELECT plan_id, currency_code, price, setup_fee FROM prices WHERE plan_id IN (`+placeholders(len(planIDs))+`) ORDER BY id`,
		planIDs...)
	if err != nil {
		return catalog, err
	}
	defer rows.Close()
	for rows.Next() {
		var planID int64
		var pr Price
		var price, setup sql.NullString
		if err := rows.Scan(&planID, &pr.CurrencyCode, &price, &setup); err != nil {
			return catalog, err
		}
		pr.Price = decimal(price)
		pr.SetupFee = decimal(setup)
		ref := plans[planID]
		plan := &catalog.Products[ref.product].Plans[ref.plan]
		plan.Prices = append(plan.Prices, pr)
	}
	return catalog, rows.Err()
}

func decimal(value sql.NullString) float64 {
	if !value.Valid {
		return 0
	}
	f, err := strconv.ParseFloat(value.String, 64)
	if err != nil {
		return 0
	}
	return f
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
