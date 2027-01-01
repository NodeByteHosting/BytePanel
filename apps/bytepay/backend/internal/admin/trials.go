package admin

import (
	"database/sql"
	"net/http"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) trialGate(w http.ResponseWriter, r *http.Request) bool {
	return h.extensionGate(w, r, "FreeTrial") && authorize(w, r, "extensions.Others.FreeTrial.view")
}

func (h *Handlers) FreeTrials(w http.ResponseWriter, r *http.Request) {
	if !h.trialGate(w, r) {
		return
	}
	out := []map[string]any{}
	if err := h.each(r.Context(),
		`SELECT t.id, t.name, t.slug, t.description, p.id, p.name, pl.id, pl.name, t.duration, t.duration_unit, t.limit_per_user, t.stock,
			t.enabled, t.show_to_guests, t.activation_method, t.sort,
			(SELECT COUNT(*) FROM ext_free_trial_usages u WHERE u.free_trial_id = t.id),
			(SELECT COUNT(*) FROM ext_free_trial_usages u WHERE u.free_trial_id = t.id AND EXISTS (SELECT 1 FROM services s WHERE s.id = u.service_id AND s.status IN ('active', 'suspended')))
		FROM ext_free_trials t LEFT JOIN products p ON p.id = t.product_id LEFT JOIN plans pl ON pl.id = t.plan_id
		ORDER BY t.sort, t.name`, nil, func(rows *sql.Rows) error {
			var id, duration, limit, usages, active int64
			var name string
			var slug, description, productName, planName, unit, method sql.NullString
			var productID, planID, stock, sort sql.NullInt64
			var enabled, guests bool
			if err := rows.Scan(&id, &name, &slug, &description, &productID, &productName, &planID, &planName, &duration, &unit, &limit, &stock,
				&enabled, &guests, &method, &sort, &usages, &active); err != nil {
				return err
			}
			var product, plan any
			if productID.Valid {
				product = map[string]any{"id": productID.Int64, "name": productName.String}
			}
			if planID.Valid {
				plan = map[string]any{"id": planID.Int64, "name": nullString(planName)}
			}
			activation := "immediate"
			if method.Valid {
				activation = method.String
			}
			out = append(out, map[string]any{
				"id": id, "name": name, "slug": nullString(slug), "description": nullString(description), "product": product, "plan": plan,
				"duration": duration, "duration_unit": nullString(unit), "limit_per_user": limit, "stock": nullInt(stock),
				"enabled": enabled, "show_to_guests": guests, "activation_method": activation, "sort": nullInt(sort),
				"usages_count": usages, "active_count": active,
			})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) FreeTrialOptions(w http.ResponseWriter, r *http.Request) {
	if !h.trialGate(w, r) {
		return
	}
	ctx := r.Context()
	products := []map[string]any{}
	index := map[int64]map[string]any{}
	if err := h.each(ctx, `SELECT p.id, p.name, c.name FROM products p LEFT JOIN categories c ON c.id = p.category_id ORDER BY p.name`, nil, func(rows *sql.Rows) error {
		var id int64
		var name string
		var category sql.NullString
		if err := rows.Scan(&id, &name, &category); err != nil {
			return err
		}
		product := map[string]any{"id": id, "name": name, "category": nullString(category), "plans": []map[string]any{}}
		products = append(products, product)
		index[id] = product
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.each(ctx, `SELECT id, priceable_id, name, type FROM plans WHERE priceable_type = 'App\\Models\\Product' ORDER BY sort, id`, nil, func(rows *sql.Rows) error {
		var id, owner int64
		var name sql.NullString
		var kind string
		if err := rows.Scan(&id, &owner, &name, &kind); err != nil {
			return err
		}
		if product, ok := index[owner]; ok {
			product["plans"] = append(product["plans"].([]map[string]any), map[string]any{"id": id, "name": nullString(name), "type": kind})
		}
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"products": products}})
}

func (h *Handlers) FreeTrialUsages(w http.ResponseWriter, r *http.Request) {
	if !h.trialGate(w, r) {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	trial, hasTrial := errs.Int("trial", query, nil, nil)
	search, _ := errs.String("search", query, 100)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	where := ` WHERE 1 = 1`
	var args []any
	if hasTrial && trial != 0 {
		where += ` AND u.free_trial_id = ?`
		args = append(args, trial)
	}
	if term := phpstr.Trim(search); term != "" {
		pattern := like(term)
		where += ` AND (u.ip_address LIKE ? OR EXISTS (SELECT 1 FROM users su WHERE su.id = u.user_id AND su.email LIKE ?))`
		args = append(args, pattern, pattern)
	}
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ext_free_trial_usages u`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx,
		`SELECT u.id, t.id, t.name, us.id, us.first_name, us.last_name, us.email, s.id, s.status, u.ip_address, u.activated_at, u.expires_at
		FROM ext_free_trial_usages u
		LEFT JOIN ext_free_trials t ON t.id = u.free_trial_id
		LEFT JOIN users us ON us.id = u.user_id
		LEFT JOIN services s ON s.id = u.service_id`+where+` ORDER BY u.activated_at DESC, u.id DESC LIMIT ? OFFSET ?`,
		append(args, p.perPage, p.offset()), func(rows *sql.Rows) error {
			var id int64
			var trialID, userID, serviceID sql.NullInt64
			var trialName, first, last, email, status, ip sql.NullString
			var activated, expires laravel.Timestamp
			if err := rows.Scan(&id, &trialID, &trialName, &userID, &first, &last, &email, &serviceID, &status, &ip, &activated, &expires); err != nil {
				return err
			}
			var trialOut, service any
			if trialID.Valid {
				trialOut = map[string]any{"id": trialID.Int64, "name": trialName.String}
			}
			if serviceID.Valid {
				service = map[string]any{"id": serviceID.Int64, "status": status.String}
			}
			out = append(out, map[string]any{
				"id": id, "trial": trialOut, "user": summaryOf(userID, first, last, email), "service": service,
				"ip_address": nullString(ip), "activated_at": activated, "expires_at": expires,
			})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}
