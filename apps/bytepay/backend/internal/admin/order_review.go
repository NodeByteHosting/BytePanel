package admin

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/fraud"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type ReviewProvisioning struct {
	Fraud  *fraud.Screener
	Renew  func(ctx context.Context, r *http.Request, service int64) error
	Create func(ctx context.Context, service int64) error
}

func (h *Handlers) WithReview(p ReviewProvisioning) *Handlers {
	h.review = &p
	return h
}

type reviewService struct {
	id      int64
	status  string
	price   float64
	server  sql.NullInt64
	updated sql.NullString
}

func (h *Handlers) ReviewOrder(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.orders.update") {
		return
	}
	ctx := r.Context()
	if h.review == nil || h.payments == nil || h.gateways == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	decision := requiredIn(errs, input, "decision", []string{"approve", "reject", "blacklist"})
	refundField := booleanField(errs, input, "refund", true)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	refund, _ := laravelBool(refundField)
	raw := r.PathValue("order")
	id, _ := strconv.ParseInt(raw, 10, 64)
	var hold bool
	var orderUpdated sql.NullString
	err := h.db.QueryRowContext(ctx, "SELECT fraud_hold, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM orders WHERE id = ?", id).Scan(&hold, &orderUpdated)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Order] `+raw, "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	var checkID int64
	var checkContext, checkReference sql.NullString
	err = h.db.QueryRowContext(ctx, "SELECT id, context, reference FROM fraud_checks WHERE order_id = ? ORDER BY id DESC LIMIT 1", id).Scan(&checkID, &checkContext, &checkReference)
	hasCheck := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}
	if !hold && !hasCheck {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This order was not screened.", "")
		return
	}
	var services []reviewService
	err = h.each(ctx, `SELECT s.id, s.status, s.price, sv.id, DATE_FORMAT(s.updated_at, '%Y-%m-%d %H:%i:%s') FROM services s
		LEFT JOIN products p ON p.id = s.product_id LEFT JOIN extensions sv ON sv.id = p.server_id AND sv.type = 'server' AND sv.deleted_at IS NULL WHERE s.order_id = ? ORDER BY s.id`, []any{id}, func(rows *sql.Rows) error {
		var s reviewService
		if err := rows.Scan(&s.id, &s.status, &s.price, &s.server, &s.updated); err != nil {
			return err
		}
		services = append(services, s)
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	name := decision.text()
	var paidInvoices []int64
	if name != "approve" {
		for _, s := range services {
			if s.status == "cancelled" || s.status == "pending" {
				continue
			}
			if h.lifecycle == nil {
				reqctx.ToLaravel(w, r)
				return
			}
			loaded, err := h.lifecycle.Load(ctx, s.id)
			if err != nil {
				h.fail(w, err)
				return
			}
			if loaded.ServerID != 0 && !h.lifecycle.InGo(loaded) {
				reqctx.ToLaravel(w, r)
				return
			}
		}
		if refund {
			ids := []any{serviceMorph}
			holders := ""
			for i, s := range services {
				if i > 0 {
					holders += ", "
				}
				holders += "?"
				ids = append(ids, s.id)
			}
			if len(services) > 0 {
				err := h.each(ctx, `SELECT i.id FROM invoices i WHERE i.status = 'paid' AND EXISTS (SELECT 1 FROM invoice_items ii WHERE ii.invoice_id = i.id AND ii.reference_type = ? AND ii.reference_id IN (`+holders+`)) ORDER BY i.id`, ids, func(rows *sql.Rows) error {
					var invoice int64
					if err := rows.Scan(&invoice); err != nil {
						return err
					}
					paidInvoices = append(paidInvoices, invoice)
					return nil
				})
				if err != nil {
					h.fail(w, err)
					return
				}
			}
			for _, invoice := range paidInvoices {
				list, err := h.payments.SucceededTransactions(ctx, invoice)
				if err != nil {
					h.fail(w, err)
					return
				}
				for _, t := range list {
					if !t.Credit && t.GatewayID.Valid && payments.Refundable(t.Extension) && t.Extension != "Stripe" && t.Extension != "PayPal" && (t.Extension != "Mollie" || h.gateways.mollie == nil) {
						reqctx.ToLaravel(w, r)
						return
					}
				}
			}
		}
	}

	actor, _ := reqctx.UserID(ctx)
	t, err := h.beginInvoiceTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	now := nowIn(h.location)
	if hold {
		if _, err := t.tx.ExecContext(ctx, "UPDATE orders SET fraud_hold = 0, updated_at = ? WHERE id = ?", now, id); err != nil {
			h.fail(w, err)
			return
		}
		if err := t.audit(audit.Entry{Event: "updated", AuditableType: `App\Models\Order`, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "fraud_hold", Value: int64(1)}}, New: phpstr.OrderedObject{{Key: "fraud_hold", Value: false}}}); err != nil {
			h.fail(w, err)
			return
		}
		t.event(`App\Models\Order`, id, "updated", map[string]any{"fraud_hold": int64(1), "updated_at": nullStringAny(orderUpdated)}, nil)
	}
	if hasCheck {
		if _, err := t.tx.ExecContext(ctx, "UPDATE fraud_checks SET decision = ?, decided_by = ?, decided_at = ?, updated_at = ? WHERE id = ?", name, actor, now, now, checkID); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	feedback := map[string]string{"approve": "APPROVE", "reject": "REJECT", "blacklist": "REJECT_BLACKLIST"}[name]
	if hasCheck {
		h.review.Fraud.Feedback(ctx, checkID, checkReference.String, feedback)
	}

	var refunds any
	if name == "approve" {
		for _, s := range services {
			if s.status != "pending" {
				continue
			}
			if checkContext.String == "trial" {
				if err := h.activateTrialService(r, s); err != nil {
					h.fail(w, err)
					return
				}
				continue
			}
			var paid bool
			if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoices i JOIN invoice_items ii ON ii.invoice_id = i.id WHERE ii.reference_type = ? AND ii.reference_id = ? AND i.status = 'paid')`, serviceMorph, s.id).Scan(&paid); err != nil {
				h.fail(w, err)
				return
			}
			if paid || s.price <= 0 {
				if err := h.review.Renew(ctx, r, s.id); err != nil {
					h.fail(w, err)
					return
				}
			}
		}
	} else {
		t, err := h.beginInvoiceTx(r)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer t.tx.Rollback()
		for _, s := range services {
			if s.status != "pending" {
				continue
			}
			if _, err := t.tx.ExecContext(ctx, "UPDATE services SET status = 'cancelled', updated_at = ? WHERE id = ?", now, s.id); err != nil {
				h.fail(w, err)
				return
			}
			if err := t.audit(audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: s.id,
				Old: phpstr.OrderedObject{{Key: "status", Value: "pending"}}, New: phpstr.OrderedObject{{Key: "status", Value: "cancelled"}}}); err != nil {
				h.fail(w, err)
				return
			}
			t.event(serviceMorph, s.id, "updated", map[string]any{"status": "pending", "updated_at": nullStringAny(s.updated)}, nil)
			if _, err := t.tx.ExecContext(ctx, `UPDATE invoices i JOIN invoice_items ii ON ii.invoice_id = i.id SET i.status = 'cancelled', i.updated_at = ?
				WHERE ii.reference_type = ? AND ii.reference_id = ? AND i.status = 'pending'`, now, serviceMorph, s.id); err != nil {
				h.fail(w, err)
				return
			}
		}
		if err := t.commit(); err != nil {
			h.fail(w, err)
			return
		}
		for _, s := range services {
			if s.status == "cancelled" || s.status == "pending" {
				continue
			}
			loaded, err := h.lifecycle.Load(ctx, s.id)
			if err != nil {
				h.log.Error("loading service for fraud rejection", "service", s.id, "error", err)
				continue
			}
			if _, failed, err := h.runServiceAction(r, loaded, s.id, "terminate", false); failed != nil || err != nil {
				h.log.Error("terminating service for fraud rejection", "service", s.id, "failed", failed, "error", err)
			}
		}
		summary := map[string]any{"refunded": []any{}, "manual": []any{}}
		if refund {
			refunded, manual := []any{}, []any{}
			for _, invoice := range paidInvoices {
				result, err := h.payments.Refund(ctx, r, invoice, &actor, func(ctx context.Context, t payments.Transaction) (string, error) {
					cfg, err := h.settings.For(ctx, `App\Models\Gateway`, t.GatewayID.Int64)
					if err != nil {
						return "", err
					}
					if t.Extension == "Stripe" {
						return h.gateways.stripe.Refund(ctx, cfg, t)
					}
					if t.Extension == "Mollie" {
						return h.gateways.mollie.Refund(ctx, cfg, t, h.invoiceCurrency(ctx, invoice))
					}
					return h.gateways.paypal.Refund(ctx, cfg, t)
				})
				if err != nil {
					h.fail(w, err)
					return
				}
				for _, e := range result.Refunded {
					refunded = append(refunded, e)
				}
				for _, e := range result.Manual {
					manual = append(manual, map[string]any{"transaction_id": e.TransactionID, "amount": e.Amount, "method": e.Method, "reason": e.Reason, "invoice_id": invoice})
				}
			}
			summary = map[string]any{"refunded": refunded, "manual": manual}
		}
		refunds = summary
	}

	rec := httptest.NewRecorder()
	h.Order(rec, r)
	if rec.Code != http.StatusOK {
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
		return
	}
	var payload map[string]any
	dec := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		h.fail(w, err)
		return
	}
	payload["refunds"] = refunds
	laravel.WriteJSON(w, http.StatusOK, payload)
}

func (h *Handlers) activateTrialService(r *http.Request, s reviewService) error {
	ctx := r.Context()
	var method sql.NullString
	err := h.db.QueryRowContext(ctx, `SELECT t.activation_method FROM ext_free_trial_usages u LEFT JOIN ext_free_trials t ON t.id = u.free_trial_id WHERE u.service_id = ? ORDER BY u.id LIMIT 1`, s.id).Scan(&method)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if method.String == "manual" {
		return nil
	}
	t, err := h.beginInvoiceTx(r)
	if err != nil {
		return err
	}
	defer t.tx.Rollback()
	now := nowIn(h.location)
	if _, err := t.tx.ExecContext(ctx, "UPDATE services SET status = 'active', updated_at = ? WHERE id = ?", now, s.id); err != nil {
		return err
	}
	if err := t.audit(audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: s.id,
		Old: phpstr.OrderedObject{{Key: "status", Value: "pending"}}, New: phpstr.OrderedObject{{Key: "status", Value: "active"}}}); err != nil {
		return err
	}
	t.event(serviceMorph, s.id, "updated", map[string]any{"status": "pending", "updated_at": nullStringAny(s.updated)}, nil)
	if err := t.commit(); err != nil {
		return err
	}
	if s.server.Valid && h.review.Create != nil {
		return h.review.Create(ctx, s.id)
	}
	return nil
}
