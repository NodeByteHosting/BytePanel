package admin

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/billing"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const serviceMorph = `App\Models\Service`

var serviceStatuses = []string{"pending", "active", "suspended", "cancelled"}

func (h *Handlers) WithBilling(b *billing.Handlers) *Handlers {
	h.billing = b
	return h
}

type adminService struct {
	*billing.ServiceSummary
	User *userSummary `json:"user"`
}

func (h *Handlers) Services(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.services.viewAny") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 255)
	status, _ := errs.In("status", query, serviceStatuses...)
	userID, hasUser := errs.Int("user_id", query, nil, nil)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	where := `1 = 1`
	var args []any
	if status != "" {
		where += ` AND status = ?`
		args = append(args, status)
	}
	if hasUser && userID != 0 {
		where += ` AND user_id = ?`
		args = append(args, userID)
	}
	if settings.Truthy(search) {
		pattern := like(search)
		where += ` AND (EXISTS (SELECT 1 FROM users u WHERE u.id = services.user_id AND (u.email LIKE ? OR concat(u.first_name, ' ', u.last_name) LIKE ?))
			OR EXISTS (SELECT 1 FROM products p WHERE p.id = services.product_id AND p.name LIKE ?)`
		args = append(args, pattern, pattern, pattern)
		if isDigits(search) {
			n, _ := strconv.ParseInt(search, 10, 64)
			where += ` OR id = ?`
			args = append(args, n)
		}
		where += `)`
	}

	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM services WHERE `+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	summaries, err := h.billing.ServiceSummaries(r, where+` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset())...)
	if err != nil {
		h.fail(w, err)
		return
	}
	users, err := h.serviceUsers(ctx, summaries)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]adminService, 0, len(summaries))
	for _, s := range summaries {
		out = append(out, adminService{ServiceSummary: s, User: users[s.ID]})
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

func (h *Handlers) serviceUsers(ctx context.Context, services []*billing.ServiceSummary) (map[int64]*userSummary, error) {
	out := map[int64]*userSummary{}
	if len(services) == 0 {
		return out, nil
	}
	ids := make([]any, len(services))
	for i, s := range services {
		ids[i] = s.ID
	}
	rows, err := h.db.QueryContext(ctx,
		`SELECT s.id, u.id, u.first_name, u.last_name, u.email FROM services s JOIN users u ON u.id = s.user_id WHERE s.id IN (`+placeholders(len(ids))+`)`, ids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var serviceID int64
		var u userSummary
		var first, last sql.NullString
		if err := rows.Scan(&serviceID, &u.ID, &first, &last, &u.Email); err != nil {
			return nil, err
		}
		u.Name = first.String + " " + last.String
		out[serviceID] = &u
	}
	return out, rows.Err()
}

type idCode struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
}

type idName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type planPrice struct {
	CurrencyCode string  `json:"currency_code"`
	Price        string  `json:"price"`
	SetupFee     *string `json:"setup_fee"`
}

type optionPlan struct {
	ID     int64       `json:"id"`
	Name   *string     `json:"name"`
	Type   string      `json:"type"`
	Prices []planPrice `json:"prices"`
}

type optionChoice struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	Type   *string  `json:"type"`
	Values []idName `json:"values"`
}

type optionProduct struct {
	ID            int64          `json:"id"`
	Name          string         `json:"name"`
	Category      *string        `json:"category"`
	HasServer     bool           `json:"has_server"`
	Stock         *int64         `json:"stock"`
	Plans         []optionPlan   `json:"plans"`
	ConfigOptions []optionChoice `json:"config_options"`
}

func (h *Handlers) ServiceOptions(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.services.viewAny") {
		return
	}
	ctx := r.Context()
	errs := validate.New(ctx)
	userID, hasUser := errs.Int("user_id", r.URL.Query(), nil, nil)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	currencies, err := h.strings(ctx, `SELECT code FROM currencies ORDER BY code`)
	if err != nil {
		h.fail(w, err)
		return
	}
	coupons := []idCode{}
	if err := h.each(ctx, `SELECT id, code FROM coupons ORDER BY code`, nil, func(rows *sql.Rows) error {
		var c idCode
		if err := rows.Scan(&c.ID, &c.Code); err != nil {
			return err
		}
		coupons = append(coupons, c)
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	agreements := []idName{}
	if hasUser && userID != 0 {
		if err := h.each(ctx, `SELECT id, name FROM billing_agreements WHERE user_id = ? AND deleted_at IS NULL ORDER BY id`, []any{userID}, func(rows *sql.Rows) error {
			var a idName
			if err := rows.Scan(&a.ID, &a.Name); err != nil {
				return err
			}
			agreements = append(agreements, a)
			return nil
		}); err != nil {
			h.fail(w, err)
			return
		}
	}

	products, err := h.optionProducts(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"statuses":           serviceStatuses,
		"currencies":         currencies,
		"default_currency":   h.setting(ctx, "default_currency"),
		"coupons":            coupons,
		"billing_agreements": agreements,
		"products":           products,
	}})
}

func (h *Handlers) optionProducts(ctx context.Context) ([]optionProduct, error) {
	products := []optionProduct{}
	index := map[int64]int{}
	if err := h.each(ctx, `SELECT p.id, p.name, c.name, p.server_id, p.stock FROM products p LEFT JOIN categories c ON c.id = p.category_id ORDER BY p.name`, nil, func(rows *sql.Rows) error {
		var p optionProduct
		var category sql.NullString
		var server, stock sql.NullInt64
		if err := rows.Scan(&p.ID, &p.Name, &category, &server, &stock); err != nil {
			return err
		}
		p.Category, p.HasServer = nullString(category), server.Valid
		if stock.Valid {
			p.Stock = &stock.Int64
		}
		p.Plans, p.ConfigOptions = []optionPlan{}, []optionChoice{}
		index[p.ID] = len(products)
		products = append(products, p)
		return nil
	}); err != nil {
		return nil, err
	}

	planIndex := map[int64][2]int{}
	if err := h.each(ctx, `SELECT id, priceable_id, name, type FROM plans WHERE priceable_type = 'App\\Models\\Product' ORDER BY sort, id`, nil, func(rows *sql.Rows) error {
		var pl optionPlan
		var owner int64
		if err := rows.Scan(&pl.ID, &owner, &pl.Name, &pl.Type); err != nil {
			return err
		}
		i, ok := index[owner]
		if !ok {
			return nil
		}
		pl.Prices = []planPrice{}
		planIndex[pl.ID] = [2]int{i, len(products[i].Plans)}
		products[i].Plans = append(products[i].Plans, pl)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := h.each(ctx, `SELECT plan_id, currency_code, price, setup_fee FROM prices ORDER BY id`, nil, func(rows *sql.Rows) error {
		var planID int64
		var p planPrice
		var setup sql.NullString
		if err := rows.Scan(&planID, &p.CurrencyCode, &p.Price, &setup); err != nil {
			return err
		}
		p.SetupFee = nullString(setup)
		if at, ok := planIndex[planID]; ok {
			plan := &products[at[0]].Plans[at[1]]
			plan.Prices = append(plan.Prices, p)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	type option struct {
		choice   optionChoice
		products []int64
	}
	var options []*option
	byID := map[int64]*option{}
	if err := h.each(ctx, `SELECT id, name, type FROM config_options WHERE parent_id IS NULL AND type IN ('select', 'radio', 'checkbox', 'slider') ORDER BY sort, id`, nil, func(rows *sql.Rows) error {
		o := &option{}
		var kind sql.NullString
		if err := rows.Scan(&o.choice.ID, &o.choice.Name, &kind); err != nil {
			return err
		}
		o.choice.Type = nullString(kind)
		o.choice.Values = []idName{}
		options = append(options, o)
		byID[o.choice.ID] = o
		return nil
	}); err != nil {
		return nil, err
	}
	if err := h.each(ctx, `SELECT id, parent_id, name FROM config_options WHERE parent_id IS NOT NULL ORDER BY sort, id`, nil, func(rows *sql.Rows) error {
		var v idName
		var parent int64
		if err := rows.Scan(&v.ID, &parent, &v.Name); err != nil {
			return err
		}
		if o := byID[parent]; o != nil {
			o.choice.Values = append(o.choice.Values, v)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := h.each(ctx, `SELECT config_option_id, product_id FROM config_option_products ORDER BY id`, nil, func(rows *sql.Rows) error {
		var optionID, productID int64
		if err := rows.Scan(&optionID, &productID); err != nil {
			return err
		}
		if o := byID[optionID]; o != nil {
			o.products = append(o.products, productID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	for _, o := range options {
		for i := range products {
			for _, pid := range o.products {
				if pid == products[i].ID {
					products[i].ConfigOptions = append(products[i].ConfigOptions, o.choice)
					break
				}
			}
		}
	}
	return products, nil
}

func (h *Handlers) Service(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.services.viewAny") {
		return
	}
	raw := r.PathValue("service")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Service] `+raw, "")
		return
	}
	h.writeService(w, r, id, http.StatusOK)
}

func (h *Handlers) writeService(w http.ResponseWriter, r *http.Request, id int64, status int) {
	if !authorize(w, r, "admin.services.viewAny") {
		return
	}
	ctx := r.Context()
	summaries, err := h.billing.ServiceSummaries(r, `id = ?`, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(summaries) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Service] `+strconv.FormatInt(id, 10), "")
		return
	}
	summary := summaries[0]
	users, err := h.serviceUsers(ctx, summaries)
	if err != nil {
		h.fail(w, err)
		return
	}

	var orderID, productID, planID, quantity, couponID, agreementID, serverID sql.NullInt64
	var unitPrice, currencyCode, subscriptionID, couponCode, serverName, serverExtension, agreementULID, agreementName, planType sql.NullString
	var expires sql.NullTime
	err = h.db.QueryRowContext(ctx,
		`SELECT s.order_id, s.product_id, s.plan_id, s.quantity, s.coupon_id, s.billing_agreement_id, s.price, s.currency_code, s.subscription_id, s.expires_at,
			c.code, e.id, e.name, e.extension, b.ulid, b.name, pl.type
		FROM services s
		LEFT JOIN coupons c ON c.id = s.coupon_id
		LEFT JOIN products p ON p.id = s.product_id
		LEFT JOIN extensions e ON e.id = p.server_id AND e.type = 'server' AND e.deleted_at IS NULL
		LEFT JOIN billing_agreements b ON b.id = s.billing_agreement_id AND b.deleted_at IS NULL
		LEFT JOIN plans pl ON pl.id = s.plan_id
		WHERE s.id = ?`, id,
	).Scan(&orderID, &productID, &planID, &quantity, &couponID, &agreementID, &unitPrice, &currencyCode, &subscriptionID, &expires,
		&couponCode, &serverID, &serverName, &serverExtension, &agreementULID, &agreementName, &planType)
	if err != nil {
		h.fail(w, err)
		return
	}

	var server, agreement, cancellation any
	if serverID.Valid {
		server = map[string]any{"id": serverID.Int64, "name": serverName.String, "extension": serverExtension.String}
	}
	if agreementULID.Valid {
		agreement = map[string]any{"id": agreementULID.String, "name": agreementName.String}
	}
	var cancelID int64
	var cancelType, cancelReason sql.NullString
	var cancelCreated sql.NullTime
	err = h.db.QueryRowContext(ctx, `SELECT id, type, reason, created_at FROM service_cancellations WHERE service_id = ? ORDER BY id LIMIT 1`, id).Scan(&cancelID, &cancelType, &cancelReason, &cancelCreated)
	switch {
	case err == nil:
		cancellation = map[string]any{"id": cancelID, "type": nullString(cancelType), "reason": nullString(cancelReason), "created_at": h.iso8601(cancelCreated)}
	case !errors.Is(err, sql.ErrNoRows):
		h.fail(w, err)
		return
	}
	cancellable := summary.Status != "cancelled" && planType.String != "free" && planType.String != "one-time" && cancellation == nil

	properties := []property{}
	if err := h.each(ctx, `SELECT `+"`key`"+`, name, value FROM properties WHERE model_type = ? AND model_id = ? ORDER BY id`, []any{serviceMorph, id}, func(rows *sql.Rows) error {
		var p property
		var name sql.NullString
		if err := rows.Scan(&p.Key, &name, &p.Value); err != nil {
			return err
		}
		p.Name = nullString(name)
		properties = append(properties, p)
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}

	configs := []map[string]any{}
	editConfigs := []map[string]any{}
	if err := h.each(ctx,
		`SELECT sc.config_option_id, sc.config_value_id, o.name, v.name FROM service_configs sc
		JOIN config_options o ON o.id = sc.config_option_id
		LEFT JOIN config_options v ON v.id = sc.config_value_id
		WHERE sc.configurable_type = ? AND sc.configurable_id = ? ORDER BY sc.id`, []any{serviceMorph, id}, func(rows *sql.Rows) error {
			var optionID int64
			var valueID sql.NullInt64
			var name string
			var value sql.NullString
			if err := rows.Scan(&optionID, &valueID, &name, &value); err != nil {
				return err
			}
			configs = append(configs, map[string]any{"name": name, "value": nullString(value)})
			var vid any
			if valueID.Valid {
				vid = valueID.Int64
			}
			editConfigs = append(editConfigs, map[string]any{"option_id": optionID, "value_id": vid})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}

	invoices, err := h.serviceInvoices(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}

	actions := []string{}
	if can(ctx, "admin.services.update") {
		actions = []string{"create", "suspend", "unsuspend", "terminate"}
	}
	var expiresISO *string
	if expires.Valid {
		t := expires.Time
		day := sql.NullTime{Time: dateInLocation(t, h.location), Valid: true}
		expiresISO = h.iso8601(day)
	}

	data := map[string]any{}
	for key, value := range structMap(summary) {
		data[key] = value
	}
	for key, value := range map[string]any{
		"user":              users[id],
		"order_id":          nullInt(orderID),
		"unit_price":        nullString(unitPrice),
		"currency_code":     nullString(currencyCode),
		"server":            server,
		"billing_agreement": agreement,
		"cancellable":       cancellable,
		"cancellation":      cancellation,
		"properties":        properties,
		"config_options":    configs,
		"edit": map[string]any{
			"product_id":           nullInt(productID),
			"plan_id":              nullInt(planID),
			"quantity":             nullInt(quantity),
			"coupon_id":            nullInt(couponID),
			"coupon":               nullString(couponCode),
			"billing_agreement_id": nullInt(agreementID),
			"subscription_id":      nullString(subscriptionID),
			"expires_at":           expiresISO,
			"configs":              editConfigs,
		},
		"invoices": invoices,
		"actions":  actions,
		"can": map[string]bool{
			"update": can(ctx, "admin.services.update"),
			"delete": can(ctx, "admin.services.delete"),
		},
	} {
		data[key] = value
	}
	laravel.WriteJSON(w, status, map[string]any{"data": data})
}

func (h *Handlers) serviceInvoices(ctx context.Context, serviceID int64) ([]map[string]any, error) {
	type row struct {
		id     int64
		number sql.NullString
		status string
		code   string
		due    sql.NullTime
		items  string
	}
	var list []row
	var codes []string
	if err := h.each(ctx,
		`SELECT i.id, i.number, i.status, i.currency_code, i.due_at,
			(SELECT COALESCE(GROUP_CONCAT(CONCAT(x.price, '*', x.quantity) ORDER BY x.id SEPARATOR ','), '') FROM invoice_items x WHERE x.invoice_id = i.id)
		FROM invoices i JOIN invoice_items ii ON ii.invoice_id = i.id
		WHERE ii.reference_type = ? AND ii.reference_id = ? ORDER BY i.id DESC LIMIT 10`, []any{serviceMorph, serviceID}, func(rows *sql.Rows) error {
			var r row
			if err := rows.Scan(&r.id, &r.number, &r.status, &r.code, &r.due, &r.items); err != nil {
				return err
			}
			list = append(list, r)
			codes = append(codes, r.code)
			return nil
		}); err != nil {
		return nil, err
	}
	currencies, err := money.LoadCurrencies(ctx, h.db, codes)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, r := range list {
		var due *string
		if r.due.Valid {
			s := r.due.Time.Format("2006-01-02")
			due = &s
		}
		out = append(out, map[string]any{
			"id": r.id, "number": nullString(r.number), "status": r.status,
			"total": money.Make(invoiceTotal(r.items), currencies[r.code]), "due_at": due,
		})
	}
	return out, nil
}
