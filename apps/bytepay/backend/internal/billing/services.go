package billing

import (
	"database/sql"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
)

type ServiceCategory struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type ServiceProduct struct {
	ID       int64            `json:"id"`
	Name     string           `json:"name"`
	Category *ServiceCategory `json:"category"`
}

type ServicePlan struct {
	Name          *string `json:"name"`
	Type          string  `json:"type"`
	BillingPeriod *int64  `json:"billing_period"`
	BillingUnit   *string `json:"billing_unit"`
}

type ServiceSummary struct {
	ID                  int64             `json:"id"`
	Label               string            `json:"label"`
	BaseLabel           string            `json:"base_label"`
	Status              string            `json:"status"`
	CancellationPending bool              `json:"cancellation_pending"`
	Product             ServiceProduct    `json:"product"`
	Plan                ServicePlan       `json:"plan"`
	Price               money.Money       `json:"price"`
	Quantity            int64             `json:"quantity"`
	ExpiresAt           *string           `json:"expires_at"`
	CreatedAt           laravel.Timestamp `json:"created_at"`

	productID    int64
	planID       int64
	currencyCode string
	price        float64
	label        sql.NullString
}

func (h *Handlers) ListServices(w http.ResponseWriter, r *http.Request) {
	q, ok := h.parseList(w, r, "pending", "active", "suspended", "cancelled")
	if !ok {
		return
	}
	ctx := r.Context()

	where := `user_id = ?`
	args := []any{userID(r)}
	if q.status != "" {
		where += ` AND status = ?`
		args = append(args, q.status)
	}
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM services WHERE `+where, args...).Scan(&q.page.Total); err != nil {
		h.fail(w, err)
		return
	}

	services, err := h.ServiceSummaries(r, where+` ORDER BY created_at DESC LIMIT ? OFFSET ?`, append(args, q.page.PerPage, q.page.Offset())...)
	if err != nil {
		h.fail(w, err)
		return
	}

	laravel.WriteJSON(w, http.StatusOK, q.page.Resource(ctx, services, len(services)))
}

func (h *Handlers) ServiceSummaries(r *http.Request, where string, args ...any) ([]*ServiceSummary, error) {
	rows, err := h.db.QueryContext(r.Context(),
		`SELECT id, label, status, product_id, plan_id, price, quantity, currency_code, expires_at, created_at
		 FROM services WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	services := []*ServiceSummary{}
	var ids, productIDs, planIDs []int64
	var codes []string
	for rows.Next() {
		s := &ServiceSummary{}
		var price sql.NullString
		var expires sql.NullTime
		if err := rows.Scan(&s.ID, &s.label, &s.Status, &s.productID, &s.planID, &price, &s.Quantity, &s.currencyCode, &expires, &s.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		s.price = parseFloat(price)
		s.ExpiresAt = dateString(expires)
		services = append(services, s)
		ids = append(ids, s.ID)
		productIDs = append(productIDs, s.productID)
		planIDs = append(planIDs, s.planID)
		codes = append(codes, s.currencyCode)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(services) > 0 {
		if err := h.fillServices(r, services, ids, productIDs, planIDs, codes); err != nil {
			return nil, err
		}
	}
	return services, nil
}

func (h *Handlers) fillServices(r *http.Request, services []*ServiceSummary, ids, productIDs, planIDs []int64, codes []string) error {
	ctx := r.Context()

	products := map[int64]ServiceProduct{}
	categoryOf := map[int64]sql.NullInt64{}
	rows, err := h.db.QueryContext(ctx, `SELECT id, name, category_id FROM products WHERE id IN (`+placeholders(len(productIDs))+`)`, anys(productIDs)...)
	if err != nil {
		return err
	}
	var categoryIDs []int64
	for rows.Next() {
		var p ServiceProduct
		var category sql.NullInt64
		if err := rows.Scan(&p.ID, &p.Name, &category); err != nil {
			rows.Close()
			return err
		}
		products[p.ID] = p
		categoryOf[p.ID] = category
		if category.Valid {
			categoryIDs = append(categoryIDs, category.Int64)
		}
	}
	rows.Close()

	categories := map[int64]*ServiceCategory{}
	if len(categoryIDs) > 0 {
		rows, err = h.db.QueryContext(ctx, `SELECT id, name, slug FROM categories WHERE id IN (`+placeholders(len(categoryIDs))+`)`, anys(categoryIDs)...)
		if err != nil {
			return err
		}
		for rows.Next() {
			c := &ServiceCategory{}
			if err := rows.Scan(&c.ID, &c.Name, &c.Slug); err != nil {
				rows.Close()
				return err
			}
			categories[c.ID] = c
		}
		rows.Close()
	}

	plans := map[int64]ServicePlan{}
	rows, err = h.db.QueryContext(ctx, `SELECT id, name, type, billing_period, billing_unit FROM plans WHERE id IN (`+placeholders(len(planIDs))+`)`, anys(planIDs)...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var p ServicePlan
		if err := rows.Scan(&id, &p.Name, &p.Type, &p.BillingPeriod, &p.BillingUnit); err != nil {
			rows.Close()
			return err
		}
		plans[id] = p
	}
	rows.Close()

	cancelled := map[int64]bool{}
	rows, err = h.db.QueryContext(ctx, `SELECT service_id FROM service_cancellations WHERE service_id IN (`+placeholders(len(ids))+`)`, anys(ids)...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		cancelled[id] = true
	}
	rows.Close()

	currencies, err := h.currencies(ctx, unique(codes))
	if err != nil {
		return err
	}

	for _, s := range services {
		product := products[s.productID]
		if category := categoryOf[s.productID]; category.Valid {
			product.Category = categories[category.Int64]
		}
		s.Product = product
		s.Plan = plans[s.planID]
		s.BaseLabel = product.Name + " #" + strconv.FormatInt(s.ID, 10)
		s.Label = s.BaseLabel
		if s.label.Valid && s.label.String != "" {
			s.Label = s.label.String
		}
		s.CancellationPending = s.Status == "active" && cancelled[s.ID]
		s.Price = money.Make(s.price*float64(s.Quantity), currencies[s.currencyCode])
	}
	return nil
}
