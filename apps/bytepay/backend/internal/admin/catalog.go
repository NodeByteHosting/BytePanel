package admin

import (
	"database/sql"
	"net/http"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) WithAppURL(url string) *Handlers {
	h.appURL = strings.TrimRight(url, "/")
	return h
}

type catalogPrice struct {
	Currency  string `json:"currency"`
	Formatted string `json:"formatted"`
}

type catalogPlan struct {
	ID            int64          `json:"id"`
	Name          *string        `json:"name"`
	Type          string         `json:"type"`
	BillingPeriod *int64         `json:"billing_period"`
	BillingUnit   *string        `json:"billing_unit"`
	Prices        []catalogPrice `json:"prices"`
}

type catalogProduct struct {
	ID                  int64          `json:"id"`
	Name                string         `json:"name"`
	Slug                *string        `json:"slug"`
	Hidden              bool           `json:"hidden"`
	Stock               *int64         `json:"stock"`
	Category            any            `json:"category"`
	Server              *string        `json:"server"`
	ActiveServicesCount int64          `json:"active_services_count"`
	Plans               []*catalogPlan `json:"plans"`
}

func (h *Handlers) Products(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.viewAny") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 255)
	categoryID, hasCategory := errs.Int("category_id", query, nil, nil)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	where := ` WHERE 1 = 1`
	var args []any
	if hasCategory && categoryID != 0 {
		where += ` AND p.category_id = ?`
		args = append(args, categoryID)
	}
	if settings.Truthy(search) {
		pattern := like(search)
		where += ` AND (p.name LIKE ? OR p.slug LIKE ?)`
		args = append(args, pattern, pattern)
	}

	pg := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM products p`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	products := []*catalogProduct{}
	index := map[int64]*catalogProduct{}
	var ids []any
	if err := h.each(ctx,
		`SELECT p.id, p.name, p.slug, p.hidden, p.stock, c.id, c.name, c.slug, e.name,
			(SELECT COUNT(*) FROM services s WHERE s.product_id = p.id AND s.status = 'active')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN extensions e ON e.id = p.server_id AND e.type = 'server' AND e.deleted_at IS NULL`+where+`
		ORDER BY p.category_id, p.sort, p.id LIMIT ? OFFSET ?`, append(args, pg.perPage, pg.offset()), func(rows *sql.Rows) error {
			p := &catalogProduct{Plans: []*catalogPlan{}}
			var slug, categoryName, categorySlug, server sql.NullString
			var stock, catID sql.NullInt64
			if err := rows.Scan(&p.ID, &p.Name, &slug, &p.Hidden, &stock, &catID, &categoryName, &categorySlug, &server, &p.ActiveServicesCount); err != nil {
				return err
			}
			p.Slug, p.Server = nullString(slug), nullString(server)
			if stock.Valid {
				p.Stock = &stock.Int64
			}
			if catID.Valid {
				p.Category = map[string]any{"id": catID.Int64, "name": categoryName.String, "slug": categorySlug.String}
			}
			products = append(products, p)
			index[p.ID] = p
			ids = append(ids, p.ID)
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}

	if len(ids) > 0 {
		plans := map[int64]*catalogPlan{}
		var planIDs []any
		if err := h.each(ctx,
			`SELECT id, priceable_id, name, type, billing_period, billing_unit FROM plans
			WHERE priceable_type = 'App\\Models\\Product' AND priceable_id IN (`+placeholders(len(ids))+`) ORDER BY sort, id`, ids, func(rows *sql.Rows) error {
				pl := &catalogPlan{Prices: []catalogPrice{}}
				var owner int64
				if err := rows.Scan(&pl.ID, &owner, &pl.Name, &pl.Type, &pl.BillingPeriod, &pl.BillingUnit); err != nil {
					return err
				}
				index[owner].Plans = append(index[owner].Plans, pl)
				plans[pl.ID] = pl
				planIDs = append(planIDs, pl.ID)
				return nil
			}); err != nil {
			h.fail(w, err)
			return
		}
		if len(planIDs) > 0 {
			type priceRow struct {
				planID int64
				code   string
				amount float64
			}
			var list []priceRow
			var codes []string
			if err := h.each(ctx, `SELECT plan_id, currency_code, price FROM prices WHERE plan_id IN (`+placeholders(len(planIDs))+`) ORDER BY id`, planIDs, func(rows *sql.Rows) error {
				var p priceRow
				var amount sql.NullString
				if err := rows.Scan(&p.planID, &p.code, &amount); err != nil {
					return err
				}
				p.amount = parse(amount.String)
				list = append(list, p)
				codes = append(codes, p.code)
				return nil
			}); err != nil {
				h.fail(w, err)
				return
			}
			currencies, err := money.LoadCurrencies(ctx, h.db, codes)
			if err != nil {
				h.fail(w, err)
				return
			}
			for _, p := range list {
				plans[p.planID].Prices = append(plans[p.planID].Prices, catalogPrice{Currency: p.code, Formatted: money.Make(p.amount, currencies[p.code]).Formatted})
			}
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": products, "meta": pg.meta(total, len(products))})
}

type adminCategory struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Slug          string  `json:"slug"`
	Parent        *string `json:"parent"`
	ParentID      *int64  `json:"parent_id"`
	Description   *string `json:"description"`
	Sort          *int64  `json:"sort"`
	ImageURL      *string `json:"image_url"`
	ProductsCount int64   `json:"products_count"`
	ChildrenCount int64   `json:"children_count"`
}

func (h *Handlers) Categories(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.categories.viewAny") {
		return
	}
	categories := []adminCategory{}
	if err := h.each(r.Context(),
		`SELECT c.id, c.name, c.slug, p.name, c.parent_id, c.description, c.sort, c.image,
			(SELECT COUNT(*) FROM products x WHERE x.category_id = c.id),
			(SELECT COUNT(*) FROM categories y WHERE y.parent_id = c.id)
		FROM categories c LEFT JOIN categories p ON p.id = c.parent_id ORDER BY c.sort, c.name`, nil, func(rows *sql.Rows) error {
			var c adminCategory
			var parent, description, image sql.NullString
			var parentID, sort sql.NullInt64
			if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &parent, &parentID, &description, &sort, &image, &c.ProductsCount, &c.ChildrenCount); err != nil {
				return err
			}
			c.Parent, c.Description = nullString(parent), nullString(description)
			if parentID.Valid {
				c.ParentID = &parentID.Int64
			}
			if sort.Valid {
				c.Sort = &sort.Int64
			}
			if settings.Truthy(image.String) {
				url := h.appURL + "/storage/" + strings.TrimLeft(image.String, "/")
				c.ImageURL = &url
			}
			categories = append(categories, c)
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": categories})
}
