package content

import (
	"database/sql"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/fraud"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type Activation struct {
	Fraud     *fraud.Screener
	Events    *bridge.Client
	Provision func(r *http.Request, service int64) error
}

func (h *Handlers) WithActivation(a Activation) *Handlers {
	h.activation = &a
	return h
}

var trialMessages = map[string]string{
	"used":         "You have already used this trial.",
	"out_of_stock": "This trial is out of stock right now. Please check back later.",
	"verify_email": "Verify your email address before starting a free trial.",
	"ip_limit":     "The free trial limit for your network has been reached.",
}

type activationTrial struct {
	row       trialRow
	productID int64
	planID    int64
	duration  sql.NullInt64
	unit      sql.NullString
	method    sql.NullString
}

const activationSelect = "SELECT id, product_id, plan_id, limit_per_user, stock, duration, duration_unit, activation_method FROM ext_free_trials WHERE enabled = 1 AND slug = ? LIMIT 1"

func scanActivation(row interface{ Scan(...any) error }) (*activationTrial, error) {
	var t activationTrial
	err := row.Scan(&t.row.id, &t.productID, &t.planID, &t.row.limitPerUser, &t.row.stock, &t.duration, &t.unit, &t.method)
	return &t, err
}

func (t *activationTrial) expiration(now time.Time) time.Time {
	d := time.Duration(t.duration.Int64)
	switch t.unit.String {
	case "minute":
		return now.Add(d * time.Minute)
	case "hour":
		return now.Add(d * time.Hour)
	}
	return now.AddDate(0, 0, int(t.duration.Int64))
}

func (h *Handlers) ActivateFreeTrial(w http.ResponseWriter, r *http.Request) {
	if !h.requireExtension(w, r, "FreeTrial") {
		return
	}
	ctx := r.Context()
	if h.activation == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	checksum := ""
	if v, ok := laravel.Field(input, "flp_checksum"); ok && v != nil {
		s, isString := v.(string)
		if !isString {
			errs.Add("flp_checksum", "string", nil)
		} else if utf8.RuneCountInString(s) > 255 {
			errs.Add("flp_checksum", "max.string", map[string]string{"max": "255"})
		}
		checksum = s
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	slug := r.PathValue("trial")
	cfg, err := h.settings.ExtensionSettings(ctx, "FreeTrial")
	if err != nil {
		h.fail(w, err)
		return
	}
	eligibility := func(t *activationTrial) (*string, error) {
		inStock, err := h.trialInStock(ctx, t.row)
		if err != nil {
			return nil, err
		}
		return h.ineligibility(r, t.row, user, inStock, cfg)
	}
	var check *fraud.Check
	preview, err := scanActivation(h.db.QueryRowContext(ctx, activationSelect, slug))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}
	if err == nil {
		reason, err := eligibility(preview)
		if err != nil {
			h.fail(w, err)
			return
		}
		if reason == nil {
			if check, err = h.activation.Fraud.ScreenTrial(ctx, user, reqctx.ClientIP(ctx), checksum); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	if check != nil && check.Status == fraud.Reject {
		laravel.WriteError(w, http.StatusUnprocessableEntity, fraud.DeclinedMessage, "")
		return
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	trial, err := scanActivation(tx.QueryRowContext(ctx, activationSelect+" FOR UPDATE", slug))
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+trialModel+"].", "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if _, err := tx.ExecContext(ctx, "SELECT id FROM users WHERE id = ? LIMIT 1 FOR UPDATE", user); err != nil {
		h.fail(w, err)
		return
	}
	reason, err := eligibility(trial)
	if err != nil {
		h.fail(w, err)
		return
	}
	if reason != nil {
		tx.Rollback()
		laravel.WriteError(w, http.StatusUnprocessableEntity, trialMessages[*reason], "")
		return
	}
	currency := h.settings.String(ctx, "default_currency", "USD")
	now := time.Now().In(h.location).Truncate(time.Second)
	expires := trial.expiration(time.Now().In(h.location))
	expiresStamp := expires.Format("2006-01-02 15:04:05")
	trusted := h.settings.Strings(ctx, "trusted_proxies")
	record := func(e audit.Entry) error {
		query, args := audit.Row(r, trusted, h.location, e)
		_, err := tx.ExecContext(ctx, query, args...)
		return err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO orders (user_id, currency_code, updated_at, created_at) VALUES (?, ?, ?, ?)", user, currency, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	orderID, _ := res.LastInsertId()
	if err := record(audit.Entry{Event: "created", AuditableType: `App\Models\Order`, AuditableID: orderID, New: phpstr.OrderedObject{
		{Key: "user_id", Value: user}, {Key: "currency_code", Value: currency}, {Key: "id", Value: orderID},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	res, err = tx.ExecContext(ctx, "INSERT INTO services (order_id, user_id, product_id, plan_id, status, expires_at, price, quantity, currency_code, updated_at, created_at) VALUES (?, ?, ?, ?, 'pending', ?, 0.00, 1, ?, ?, ?)",
		orderID, user, trial.productID, trial.planID, expiresStamp, currency, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	serviceID, _ := res.LastInsertId()
	if err := record(audit.Entry{Event: "created", AuditableType: `App\Models\Service`, AuditableID: serviceID, New: phpstr.OrderedObject{
		{Key: "order_id", Value: orderID}, {Key: "user_id", Value: user}, {Key: "product_id", Value: trial.productID}, {Key: "plan_id", Value: trial.planID},
		{Key: "status", Value: "pending"}, {Key: "expires_at", Value: expiresStamp}, {Key: "price", Value: phpstr.Float(0)}, {Key: "quantity", Value: int64(1)},
		{Key: "currency_code", Value: currency}, {Key: "id", Value: serviceID},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	var ip any
	if v := reqctx.ClientIP(ctx); v != "" {
		ip = v
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO ext_free_trial_usages (free_trial_id, user_id, service_id, activated_at, expires_at, ip_address, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		trial.row.id, user, serviceID, now, expiresStamp, ip, now, now); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	url, auditIP, agent, method := audit.Origin(r, trusted)
	origin := bridge.Context{URL: url, IP: auditIP, UserAgent: agent, Method: method}
	events := []bridge.Event{
		{Model: `App\Models\Order`, ID: orderID, Event: "created", UserID: &user},
		{Model: `App\Models\Service`, ID: serviceID, Event: "created", UserID: &user},
	}
	held := false
	if check != nil {
		if err := h.activation.Fraud.Attach(ctx, check, orderID); err != nil {
			h.fail(w, err)
			return
		}
		held = check.Status == fraud.Review
	}
	manual := trial.method.String == "manual"
	status := "pending"
	if !manual && !held {
		later := time.Now().In(h.location).Truncate(time.Second)
		ok, err := h.activateService(r, trusted, serviceID, later)
		if err != nil {
			h.fail(w, err)
			return
		}
		if ok {
			status = "active"
			events = append(events, bridge.Event{Model: `App\Models\Service`, ID: serviceID, Event: "updated", UserID: &user,
				Old: map[string]any{"status": "pending", "updated_at": now.Format("2006-01-02 15:04:05")}})
		}
	}
	if h.activation.Events != nil {
		h.activation.Events.Fire(ctx, origin, events...)
	}
	if status == "active" {
		var server sql.NullInt64
		if err := h.db.QueryRowContext(ctx, "SELECT s.id FROM products p JOIN extensions s ON s.id = p.server_id AND s.type = 'server' AND s.deleted_at IS NULL WHERE p.id = ?", trial.productID).Scan(&server); err != nil && !errors.Is(err, sql.ErrNoRows) {
			h.fail(w, err)
			return
		}
		if server.Valid && h.activation.Provision != nil {
			if err := h.activation.Provision(r, serviceID); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	laravel.WriteJSON(w, http.StatusCreated, laravel.OrderedMap{{Key: "data", Value: laravel.OrderedMap{
		{Key: "service_id", Value: serviceID},
		{Key: "status", Value: status},
		{Key: "manual", Value: manual},
		{Key: "under_review", Value: held},
		{Key: "expires_at", Value: expires.UTC().Format("2006-01-02T15:04:05.000000Z")},
	}}})
}

func (h *Handlers) activateService(r *http.Request, trusted []string, service int64, now time.Time) (bool, error) {
	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE services SET status = 'active', updated_at = ? WHERE id = ?", now, service); err != nil {
		return false, err
	}
	query, args := audit.Row(r, trusted, h.location, audit.Entry{Event: "updated", AuditableType: `App\Models\Service`, AuditableID: service,
		Old: phpstr.OrderedObject{{Key: "status", Value: "pending"}}, New: phpstr.OrderedObject{{Key: "status", Value: "active"}}})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
