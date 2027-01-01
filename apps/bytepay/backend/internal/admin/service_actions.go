package admin

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var serviceActionMethods = map[string]string{"create": "createServer", "suspend": "suspendServer", "unsuspend": "unsuspendServer", "terminate": "terminateServer"}

var serviceActionNotices = map[string]string{"create": "serverCreatedNotification", "suspend": "serverSuspendedNotification", "terminate": "serverTerminatedNotification"}

func (h *Handlers) WithLifecycle(l *servers.Lifecycle) *Handlers {
	h.lifecycle = l
	return h
}

type adminRecorder struct{ h *Handlers }

func (a adminRecorder) Audit(ctx context.Context, r *http.Request, tx *sql.Tx, entry audit.Entry) error {
	query, args := audit.Row(r, a.h.settings.Strings(ctx, "trusted_proxies"), a.h.location, entry)
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func (a adminRecorder) Fire(ctx context.Context, r *http.Request, events ...bridge.Event) {
	a.h.events.Fire(ctx, a.h.origin(r), events...)
}

func (a adminRecorder) Now() time.Time {
	return nowIn(a.h.location)
}

func notifyData(data map[string]any) map[string]string {
	out := map[string]string{}
	for key, value := range data {
		switch value.(type) {
		case map[string]any, []any, phpstr.OrderedObject:
			continue
		}
		if value == nil {
			continue
		}
		s, _ := settings.PHPString(value)
		if n, ok := value.(interface{ String() string }); ok {
			s = n.String()
		}
		out[key] = s
	}
	return out
}

func (h *Handlers) ServiceAction(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.services.update") {
		return
	}
	if h.lifecycle == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	id, ok := h.findID(w, r, "service", "services", serviceMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	action := requiredIn(errs, input, "action", []string{"create", "suspend", "unsuspend", "terminate"})
	notifyField := booleanField(errs, input, "notify", false)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	notify, _ := laravelBool(notifyField)
	name := action.text()

	s, err := h.lifecycle.Load(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if s.ServerID != 0 && !h.lifecycle.InGo(s) {
		reqctx.ToLaravel(w, r)
		return
	}
	note, failed, err := h.runServiceAction(r, s, id, name, notify)
	if failed != nil {
		laravel.WriteError(w, http.StatusBadGateway, failed.Error(), "extension_failed")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	var fresh string
	if err := h.db.QueryRowContext(ctx, `SELECT status FROM services WHERE id = ?`, id).Scan(&fresh); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"status": fresh, "note": note}})
}

func (h *Handlers) WithPricing(p interface {
	ServicePrice(ctx context.Context, id int64) (string, error)
}) *Handlers {
	h.pricing = p
	return h
}

func (h *Handlers) runServiceAction(r *http.Request, s *servers.Service, id int64, name string, notify bool) (any, error, error) {
	ctx := r.Context()
	var note any
	data, err := h.lifecycle.Run(ctx, r, adminRecorder{h}, s, serviceActionMethods[name])
	switch {
	case errors.Is(err, servers.ErrNoServer):
		note = "This product has no server attached; only the status was changed."
	case err != nil:
		h.log.Error("service action failed", "service", id, "action", name, "error", err)
		return nil, err, nil
	}

	current, err := h.loadService(r, id)
	if err != nil {
		return nil, nil, err
	}
	status := map[string]string{"create": "active", "unsuspend": "active", "suspend": "suspended", "terminate": "cancelled"}[name]
	t, err := h.beginInvoiceTx(r)
	if err != nil {
		return nil, nil, err
	}
	defer t.tx.Rollback()
	now := nowIn(h.location)
	if current.status != status {
		if _, err := t.tx.ExecContext(ctx, `UPDATE services SET status = ?, updated_at = ? WHERE id = ?`, status, now, id); err != nil {
			return nil, nil, err
		}
		if err := t.audit(audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "status", Value: current.status}}, New: phpstr.OrderedObject{{Key: "status", Value: status}}}); err != nil {
			return nil, nil, err
		}
		t.event(serviceMorph, id, "updated", map[string]any{"status": current.status, "updated_at": nullStringAny(current.updated)}, nil)
	}
	if name == "terminate" {
		if _, err := t.tx.ExecContext(ctx, `UPDATE invoices i JOIN invoice_items ii ON ii.invoice_id = i.id SET i.status = 'cancelled', i.updated_at = ?
			WHERE ii.reference_id = ? AND ii.reference_type = ? AND i.status = 'pending'`, now, id, serviceMorph); err != nil {
			return nil, nil, err
		}
		var stock sql.NullInt64
		var productUpdated sql.NullString
		if err := t.tx.QueryRowContext(ctx, `SELECT stock, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM products WHERE id = ? FOR UPDATE`, s.ProductID).Scan(&stock, &productUpdated); err != nil {
			return nil, nil, err
		}
		if current.status != "cancelled" && stock.Valid && s.Quantity != 0 {
			if _, err := t.tx.ExecContext(ctx, `UPDATE products SET stock = stock + ?, updated_at = ? WHERE id = ?`, s.Quantity, now, s.ProductID); err != nil {
				return nil, nil, err
			}
			t.event(productMorph, s.ProductID, "updated", map[string]any{"stock": stock.Int64, "updated_at": nullStringAny(productUpdated)}, nil)
		}
	}
	if err := t.commit(); err != nil {
		return nil, nil, err
	}
	if method, ok := serviceActionNotices[name]; ok && notify {
		h.events.Deliver(ctx, h.origin(r), bridge.Message{Notify: []bridge.Notify{{Method: method, UserID: s.UserID, ModelID: id, Data: notifyData(data)}}})
	}
	return note, nil, nil
}
