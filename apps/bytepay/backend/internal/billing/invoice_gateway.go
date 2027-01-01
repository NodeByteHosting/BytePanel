package billing

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/extensions"
	"nodebytehosting/bytepay-backend/internal/gateways"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/links"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type paymentGateways struct {
	stripe *gateways.Stripe
	paypal *gateways.PayPal
	mollie *gateways.Mollie
	links  *links.Links
}

func (h *Handlers) WithMollie(m *gateways.Mollie) *Handlers {
	if h.gateways != nil {
		h.gateways.mollie = m
	}
	return h
}

func (h *Handlers) WithRecorder(recorder *payments.Recorder) *Handlers {
	h.recorder = recorder
	return h
}

func (h *Handlers) WithGateways(stripe *gateways.Stripe, paypal *gateways.PayPal, panel *links.Links) *Handlers {
	h.gateways = &paymentGateways{stripe: stripe, paypal: paypal, links: panel}
	return h
}

func gatewayInput(value any) int64 {
	switch v := value.(type) {
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	case interface{ String() string }:
		n, _ := strconv.ParseInt(v.String(), 10, 64)
		return n
	}
	return 0
}

func (h *Handlers) payWithGateway(w http.ResponseWriter, r *http.Request, id int64, gatewayValue any) {
	ctx := r.Context()
	var status string
	inv := gateways.Invoice{ID: id, UserID: userID(r)}
	if err := h.db.QueryRowContext(ctx, `SELECT status, number, currency_code FROM invoices WHERE id = ?`, id).Scan(&status, &inv.Number, &inv.Currency); err != nil {
		h.fail(w, err)
		return
	}
	remaining, err := payments.Remaining(ctx, h.db, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if status != "pending" || remaining <= 0 {
		payUnavailable(w, lang.T(ctx, "This invoice cannot be paid.", nil))
		return
	}
	all, err := extensions.Gateways(ctx, h.db)
	if err != nil {
		h.fail(w, err)
		return
	}
	wanted := gatewayInput(gatewayValue)
	var chosen *extensions.Gateway
	for i := range all {
		if all[i].ID == wanted {
			chosen = &all[i]
			break
		}
	}
	if chosen == nil {
		payUnavailable(w, lang.T(ctx, "Invalid payment method.", nil))
		return
	}
	if chosen.Extension != "Stripe" && chosen.Extension != "PayPal" && (chosen.Extension != "Mollie" || h.gateways.mollie == nil) {
		reqctx.ToLaravel(w, r)
		return
	}
	cfg, err := h.settings.For(ctx, `App\Models\Gateway`, chosen.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	returnURL := h.gateways.links.To(r, "/invoices/"+strconv.FormatInt(id, 10), []links.Pair{{Key: "payment", Value: "return"}})
	if returnURL == "" {
		h.log.Warn("Panel payment return URL fell back to the backend's own address. Set PANEL_URL here or ALLOWED_HOSTS on the panel.")
		returnURL = h.appURL + "/invoices/" + strconv.FormatInt(id, 10)
	}
	var action map[string]any
	if chosen.Extension == "Stripe" {
		action, err = h.gateways.stripe.PayHeadless(ctx, r, cfg, inv, remaining, returnURL)
	} else if chosen.Extension == "Mollie" {
		action, err = h.gateways.mollie.PayHeadless(ctx, cfg, inv, remaining, returnURL)
	} else {
		action, err = h.gateways.paypal.PayHeadless(ctx, cfg, inv, remaining, returnURL)
	}
	if errors.Is(err, gateways.ErrUnavailable) {
		payUnavailable(w, lang.T(ctx, "This payment method is not available here yet.", nil))
		return
	}
	if err != nil {
		h.log.Error("gateway payment failed", "invoice", id, "gateway", chosen.Extension, "error", err)
		laravel.WriteError(w, http.StatusBadGateway, lang.T(ctx, "The payment provider could not be reached. Please try again.", nil), "gateway_error")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"status": "action_required", "action": action}})
}

func (h *Handlers) ConfirmInvoice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := userID(r)
	raw := r.PathValue("invoice")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Invoice`, raw)
		return
	}
	inv := gateways.Invoice{ID: id, UserID: user}
	var status string
	err = h.db.QueryRowContext(ctx, `SELECT status, number, currency_code FROM invoices WHERE id = ? AND user_id = ?`, id, user).Scan(&status, &inv.Number, &inv.Currency)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w, `App\Models\Invoice`, strconv.FormatInt(id, 10))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	value, _ := laravel.Field(input, "reference")
	reference, isString := value.(string)
	if value != nil {
		if !isString {
			errs.Add("reference", "string", nil)
		} else if utf8.RuneCountInString(reference) > 255 {
			errs.Add("reference", "max.string", map[string]string{"max": "255"})
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if reference != "" && reference != "0" && status == "pending" && h.gateways != nil {
		all, err := extensions.Gateways(ctx, h.db)
		if err != nil {
			h.fail(w, err)
			return
		}
		confirmation := gateways.Confirmation{Invoice: inv, Status: status, Actor: &user}
		for _, g := range all {
			if g.Extension != "Stripe" && g.Extension != "PayPal" {
				continue
			}
			cfg, err := h.settings.For(ctx, `App\Models\Gateway`, g.ID)
			if err == nil {
				if g.Extension == "Stripe" {
					err = h.gateways.stripe.ConfirmPayment(ctx, r, cfg, confirmation, reference)
				} else {
					err = h.gateways.paypal.ConfirmPayment(ctx, r, cfg, confirmation, reference)
				}
			}
			if err != nil {
				h.log.Error("payment confirmation failed", "invoice", id, "gateway", g.Extension, "error", err)
			}
		}
	}
	if err := h.db.QueryRowContext(ctx, `SELECT status FROM invoices WHERE id = ?`, id).Scan(&status); err != nil {
		h.fail(w, err)
		return
	}
	failed := false
	if status == "pending" {
		var last sql.NullString
		err := h.db.QueryRowContext(ctx, `SELECT status FROM invoice_transactions WHERE invoice_id = ? ORDER BY updated_at DESC, id ASC LIMIT 1`, id).Scan(&last)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			h.fail(w, err)
			return
		}
		failed = last.Valid && last.String == "failed"
	}
	detail, _, err := h.LoadInvoiceDetail(ctx, id, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"status": status, "invoice": detail.InvoiceSummary, "last_transaction_failed": failed}})
}

func setAsDefault(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "1"
	case interface{ String() string }:
		return v.String() == "1"
	}
	return false
}

func (h *Handlers) payWithSavedMethod(w http.ResponseWriter, r *http.Request, id int64, ulid string, makeDefault any) {
	ctx := r.Context()
	user := userID(r)
	var status string
	inv := gateways.Invoice{ID: id, UserID: user}
	if err := h.db.QueryRowContext(ctx, `SELECT status, number, currency_code, user_id FROM invoices WHERE id = ?`, id).Scan(&status, &inv.Number, &inv.Currency, &inv.UserID); err != nil {
		h.fail(w, err)
		return
	}
	remaining, err := payments.Remaining(ctx, h.db, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if status != "pending" || remaining <= 0 {
		payUnavailable(w, lang.T(ctx, "This invoice cannot be paid.", nil))
		return
	}
	var agreement gateways.Agreement
	var gatewayID sql.NullInt64
	var reference sql.NullString
	err = h.db.QueryRowContext(ctx, `SELECT id, gateway_id, external_reference FROM billing_agreements WHERE user_id = ? AND ulid = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, user, ulid).Scan(&agreement.ID, &gatewayID, &reference)
	if errors.Is(err, sql.ErrNoRows) {
		payUnavailable(w, lang.T(ctx, "Invalid payment method.", nil))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	agreement.Reference = reference.String
	all, err := extensions.Gateways(ctx, h.db)
	if err != nil {
		h.fail(w, err)
		return
	}
	var gateway *extensions.Gateway
	for i := range all {
		if gatewayID.Valid && all[i].ID == gatewayID.Int64 {
			gateway = &all[i]
		}
	}
	if gateway == nil {
		laravel.WriteError(w, http.StatusBadGateway, lang.T(ctx, "The payment provider could not be reached. Please try again.", nil), "gateway_error")
		return
	}
	allowed, err := extensions.AgreementGateways(ctx, h.db, h.settings)
	if err != nil {
		h.fail(w, err)
		return
	}
	permitted := false
	for _, g := range allowed {
		permitted = permitted || g.ID == gateway.ID
	}
	if !permitted {
		payUnavailable(w, lang.T(ctx, "This payment method cannot be used for this invoice.", nil))
		return
	}
	if gateway.Extension != "Stripe" && gateway.Extension != "PayPal" {
		reqctx.ToLaravel(w, r)
		return
	}
	if setAsDefault(makeDefault) {
		if err := h.defaultAgreementForServices(r, id, agreement.ID, user); err != nil {
			h.fail(w, err)
			return
		}
	}
	cfg, err := h.settings.For(ctx, `App\Models\Gateway`, gateway.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	var charged bool
	if gateway.Extension == "Stripe" {
		charged, err = h.gateways.stripe.Charge(ctx, r, cfg, inv, remaining, agreement, &user)
	} else {
		charged, err = h.gateways.paypal.Charge(ctx, cfg, inv, remaining, agreement)
	}
	var display *gateways.DisplayError
	if errors.As(err, &display) {
		payUnavailable(w, display.Message)
		return
	}
	if err != nil {
		h.log.Error("saved method charge failed", "invoice", id, "gateway", gateway.Extension, "error", err)
		laravel.WriteError(w, http.StatusBadGateway, lang.T(ctx, "The payment provider could not be reached. Please try again.", nil), "gateway_error")
		return
	}
	if !charged {
		laravel.WriteError(w, http.StatusUnprocessableEntity, lang.T(ctx, "Could not process payment. Please try again or use a different payment method.", nil), "charge_failed")
		return
	}
	detail, _, err := h.LoadInvoiceDetail(ctx, id, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"status": "processing", "invoice": detail.InvoiceSummary}})
}

func (h *Handlers) defaultAgreementForServices(r *http.Request, invoice, agreement, user int64) error {
	ctx := r.Context()
	type change struct {
		id      int64
		old     sql.NullInt64
		updated sql.NullString
	}
	var changes []change
	rows, err := h.db.QueryContext(ctx, `SELECT s.id, s.billing_agreement_id, DATE_FORMAT(s.updated_at, '%Y-%m-%d %H:%i:%s') FROM invoice_items i
		JOIN services s ON s.id = i.reference_id JOIN plans p ON p.id = s.plan_id
		WHERE i.invoice_id = ? AND i.reference_type = ? AND i.reference_id IS NOT NULL AND p.type NOT IN ('one-time', 'free') ORDER BY i.id`, invoice, serviceMorph)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c change
		if err := rows.Scan(&c.id, &c.old, &c.updated); err != nil {
			rows.Close()
			return err
		}
		if !c.old.Valid || c.old.Int64 != agreement {
			changes = append(changes, c)
		}
	}
	rows.Close()
	if len(changes) == 0 {
		return nil
	}
	trusted := h.settings.Strings(ctx, "trusted_proxies")
	now := time.Now().In(h.location).Truncate(time.Second)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var events []bridge.Event
	for _, c := range changes {
		if _, err := tx.ExecContext(ctx, `UPDATE services SET billing_agreement_id = ?, updated_at = ? WHERE id = ?`, agreement, now, c.id); err != nil {
			return err
		}
		var old any
		if c.old.Valid {
			old = c.old.Int64
		}
		query, args := audit.Row(r, trusted, h.location, audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: c.id,
			Old: phpstr.OrderedObject{{Key: "billing_agreement_id", Value: old}}, New: phpstr.OrderedObject{{Key: "billing_agreement_id", Value: agreement}}})
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		previous := map[string]any{"billing_agreement_id": old}
		if c.updated.Valid {
			previous["updated_at"] = c.updated.String
		}
		events = append(events, bridge.Event{Model: serviceMorph, ID: c.id, Event: "updated", Old: previous, UserID: &user})
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	url, ip, agent, method := audit.Origin(r, trusted)
	h.events.Fire(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}, events...)
	return nil
}
