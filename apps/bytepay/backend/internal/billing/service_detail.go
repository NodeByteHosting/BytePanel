package billing

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
)

const productMorph = `App\Models\Product`

type ServiceDetail struct {
	*ServiceSummary
	UpgradePending     bool                `json:"upgrade_pending"`
	Cancellable        bool                `json:"cancellable"`
	Upgradable         bool                `json:"upgradable"`
	OutstandingInvoice *outstandingInvoice `json:"outstanding_invoice"`
	BillingAgreement   *billingAgreement   `json:"billing_agreement"`
	ConfigOptions      []configOption      `json:"config_options"`
	Storage            bool                `json:"storage"`
	PanelSupported     bool                `json:"panel_supported"`
	Buttons            []any               `json:"buttons"`
	Fields             []any               `json:"fields"`
	Views              []any               `json:"views"`
}

type outstandingInvoice struct {
	ID     int64   `json:"id"`
	Number *string `json:"number"`
}

type billingAgreement struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type configOption struct {
	Name  string  `json:"name"`
	Value *string `json:"value"`
}

func (h *Handlers) ShowService(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	raw := r.PathValue("service")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Service`, raw)
		return
	}

	s := &ServiceSummary{}
	var price sql.NullString
	var expires sql.NullTime
	var agreementID sql.NullInt64
	err = h.db.QueryRowContext(ctx,
		`SELECT id, label, status, product_id, plan_id, price, quantity, currency_code, expires_at, created_at, billing_agreement_id
		FROM services WHERE user_id = ? AND id = ?`, userID(r), id,
	).Scan(&s.ID, &s.label, &s.Status, &s.productID, &s.planID, &price, &s.Quantity, &s.currencyCode, &expires, &s.CreatedAt, &agreementID)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w, `App\Models\Service`, strconv.FormatInt(id, 10))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	s.price = parseFloat(price)
	s.ExpiresAt = dateString(expires)

	extension, err := h.serverExtension(ctx, s.productID)
	if err != nil {
		h.fail(w, err)
		return
	}
	capabilities := servers.For(extension)
	var actions []servers.Action
	if s.Status == "active" && !capabilities.Panel {
		list, supported, err := h.serviceActions(ctx, s.ID, s.productID, extension)
		if err != nil {
			h.fail(w, err)
			return
		}
		if !supported {
			reqctx.ToLaravel(w, r)
			return
		}
		actions = list
	}

	if err := h.fillServices(r, []*ServiceSummary{s}, []int64{s.ID}, []int64{s.productID}, []int64{s.planID}, []string{s.currencyCode}); err != nil {
		h.fail(w, err)
		return
	}

	detail := &ServiceDetail{
		ServiceSummary: s,
		ConfigOptions:  []configOption{},
		Storage:        s.Status == "active" && extension == "ObjectStorage",
		PanelSupported: capabilities.Panel,
		Buttons:        []any{},
		Fields:         []any{},
		Views:          []any{},
	}
	for _, a := range actions {
		switch a.Type {
		case "button":
			detail.Buttons = append(detail.Buttons, map[string]any{"label": a.Label, "url": a.URL, "function": a.Function, "target": nil})
		case "text":
			detail.Fields = append(detail.Fields, map[string]any{"label": a.Label, "text": a.Text})
		}
	}
	if err := h.fillServiceDetail(ctx, detail, agreementID); err != nil {
		h.fail(w, err)
		return
	}

	if r.Context().Value(freshServiceKey{}) != nil {
		laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": freshDetail{ServiceDetail: detail}})
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": detail})
}

type freshServiceKey struct{}

type freshDetail struct {
	*ServiceDetail
	UpgradePending *bool `json:"upgrade_pending,omitempty"`
}

func (h *Handlers) serverExtension(ctx context.Context, productID int64) (string, error) {
	var extension string
	err := h.db.QueryRowContext(ctx,
		`SELECT e.extension FROM products p
		JOIN extensions e ON e.id = p.server_id AND e.type = 'server' AND e.deleted_at IS NULL
		WHERE p.id = ?`, productID,
	).Scan(&extension)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return extension, err
}

func (h *Handlers) fillServiceDetail(ctx context.Context, d *ServiceDetail, agreementID sql.NullInt64) error {
	s := d.ServiceSummary
	db := h.db

	if err := db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM service_upgrades WHERE service_id = ? AND status = 'pending')`, s.ID,
	).Scan(&d.UpgradePending); err != nil {
		return err
	}

	var cancelled bool
	if err := db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM service_cancellations WHERE service_id = ?)`, s.ID,
	).Scan(&cancelled); err != nil {
		return err
	}
	d.Cancellable = s.Status != "cancelled" && s.Plan.Type != "free" && s.Plan.Type != "one-time" && !cancelled

	upgradeTargets, err := h.hasProductUpgrades(ctx, s)
	if err != nil {
		return err
	}
	if !upgradeTargets {
		if err := db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM config_options o
			JOIN config_option_products cp ON cp.config_option_id = o.id
			WHERE cp.product_id = ? AND o.hidden = 0 AND o.upgradable = 1)`, s.productID,
		).Scan(&upgradeTargets); err != nil {
			return err
		}
	}
	d.Upgradable = upgradeTargets && s.Status == "active" && !d.UpgradePending

	var invoice outstandingInvoice
	var number sql.NullString
	err = db.QueryRowContext(ctx,
		`SELECT inv.id, inv.number FROM invoices inv
		JOIN invoice_items ii ON ii.invoice_id = inv.id
		WHERE ii.reference_type = ? AND ii.reference_id = ? AND inv.status = 'pending'
		ORDER BY inv.id LIMIT 1`, serviceMorph, s.ID,
	).Scan(&invoice.ID, &number)
	switch {
	case err == nil:
		if number.Valid {
			invoice.Number = &number.String
		}
		d.OutstandingInvoice = &invoice
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}

	if agreementID.Valid {
		var agreement billingAgreement
		err = db.QueryRowContext(ctx,
			`SELECT ulid, name FROM billing_agreements WHERE id = ? AND deleted_at IS NULL`, agreementID.Int64,
		).Scan(&agreement.ID, &agreement.Name)
		switch {
		case err == nil:
			d.BillingAgreement = &agreement
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
	}

	rows, err := db.QueryContext(ctx,
		`SELECT o.name, v.name FROM service_configs sc
		JOIN config_options o ON o.id = sc.config_option_id AND o.hidden = 0
		LEFT JOIN config_options v ON v.id = sc.config_value_id
		WHERE sc.configurable_type = ? AND sc.configurable_id = ?
		ORDER BY sc.id`, serviceMorph, s.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var option configOption
		var value sql.NullString
		if err := rows.Scan(&option.Name, &value); err != nil {
			return err
		}
		if value.Valid {
			option.Value = &value.String
		}
		d.ConfigOptions = append(d.ConfigOptions, option)
	}
	return rows.Err()
}

func (h *Handlers) hasProductUpgrades(ctx context.Context, s *ServiceSummary) (bool, error) {
	rows, err := h.db.QueryContext(ctx,
		`SELECT u.id, u.stock FROM product_upgrades pu JOIN products u ON u.id = pu.upgrade_id WHERE pu.product_id = ?`, s.productID)
	if err != nil {
		return false, err
	}
	type target struct {
		id    int64
		stock sql.NullInt64
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.stock); err != nil {
			rows.Close()
			return false, err
		}
		targets = append(targets, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	for _, t := range targets {
		if t.stock.Valid && t.stock.Int64-s.Quantity < 0 {
			continue
		}
		var found bool
		if err := h.db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM plans WHERE priceable_type = ? AND priceable_id = ? AND billing_unit <=> ? AND billing_period <=> ?)`,
			productMorph, t.id, s.Plan.BillingUnit, s.Plan.BillingPeriod,
		).Scan(&found); err != nil {
			return false, err
		}
		if found {
			return true, nil
		}
	}
	return false, nil
}

func (h *Handlers) serviceActions(ctx context.Context, serviceID, productID int64, extension string) ([]servers.Action, bool, error) {
	if extension == "" {
		return nil, true, nil
	}
	props, merged, err := h.serviceProperties(ctx, serviceID)
	if err != nil {
		return nil, false, err
	}
	var serverID int64
	if err := h.db.QueryRowContext(ctx, `SELECT server_id FROM products WHERE id = ?`, productID).Scan(&serverID); err != nil {
		return nil, false, err
	}
	server, err := h.settings.For(ctx, `App\Models\Server`, serverID)
	if err != nil {
		return nil, false, err
	}
	list, supported := servers.Actions(extension, servers.ServiceContext{ID: serviceID, AppURL: h.appURL, Properties: props, Merged: merged, Server: server})
	return list, supported, nil
}

func (h *Handlers) serviceProperties(ctx context.Context, serviceID int64) (map[string]*string, map[string]*string, error) {
	props := map[string]*string{}
	merged := map[string]*string{}
	rows, err := h.db.QueryContext(ctx, "SELECT `key`, value FROM properties WHERE model_type = ? AND model_id = ? ORDER BY id", `App\Models\Service`, serviceID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var key string
		var value sql.NullString
		if err := rows.Scan(&key, &value); err != nil {
			rows.Close()
			return nil, nil, err
		}
		var v *string
		if value.Valid {
			v = &value.String
		}
		props[key], merged[key] = v, v
	}
	rows.Close()
	rows, err = h.db.QueryContext(ctx, `SELECT o.env_variable, v.env_variable, v.name FROM service_configs sc
		LEFT JOIN config_options o ON o.id = sc.config_option_id LEFT JOIN config_options v ON v.id = sc.config_value_id
		WHERE sc.configurable_type = ? AND sc.configurable_id = ? ORDER BY sc.id`, `App\Models\Service`, serviceID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var key, env, name sql.NullString
		if err := rows.Scan(&key, &env, &name); err != nil {
			rows.Close()
			return nil, nil, err
		}
		value := name
		if env.Valid {
			value = env
		}
		var v *string
		if value.Valid {
			v = &value.String
		}
		merged[key.String] = v
	}
	rows.Close()
	return props, merged, nil
}
