package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const cancellationMorph = `App\Models\ServiceCancellation`

func (h *Handlers) respondCancellation(w http.ResponseWriter, r *http.Request, id int64, status int) {
	var data map[string]any
	if err := h.each(r.Context(), cancellationSelect+` WHERE c.id = ?`, []any{id}, func(rows *sql.Rows) error {
		item, err := h.scanCancellation(rows)
		data = item
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, status, map[string]any{"data": data})
}

func (h *Handlers) StoreCancellation(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.service_cancellations.create") {
		return
	}
	ctx := r.Context()
	raw := r.PathValue("service")
	serviceID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Service] `+raw, "")
		return
	}
	var status string
	var planType sql.NullString
	var cancelled bool
	err = h.db.QueryRowContext(ctx, `SELECT s.status, p.type, EXISTS (SELECT 1 FROM service_cancellations c WHERE c.service_id = s.id) FROM services s LEFT JOIN plans p ON p.id = s.plan_id WHERE s.id = ?`, serviceID).
		Scan(&status, &planType, &cancelled)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Service] `+strconv.FormatInt(serviceID, 10), "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	kind := requiredIn(errs, input, "type", []string{"end_of_period", "immediate"})
	reason := nullableString(errs, input, "reason", 255)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if !planType.Valid {
		reqctx.ToLaravel(w, r)
		return
	}
	if status == "cancelled" || planType.String == "free" || planType.String == "one-time" || cancelled {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This service cannot be cancelled.", "")
		return
	}

	now := time.Now().In(h.location).Truncate(time.Second)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO service_cancellations (service_id, type, reason, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, serviceID, kind.text(), reason.value, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "created", AuditableType: cancellationMorph, AuditableID: id,
		New: phpstr.OrderedObject{{Key: "service_id", Value: serviceID}, {Key: "type", Value: kind.text()}, {Key: "reason", Value: reason.value}, {Key: "id", Value: id}},
	})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	actor, _ := reqctx.UserID(ctx)
	h.events.Fire(ctx, h.origin(r), bridge.Event{Model: cancellationMorph, ID: id, Event: "created", UserID: &actor})
	h.respondCancellation(w, r, id, http.StatusCreated)
}

func (h *Handlers) UpdateCancellation(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.service_cancellations.update") {
		return
	}
	id, ok := h.findID(w, r, "cancellation", "service_cancellations", cancellationMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	reason := nullableString(errs, input, "reason", 255)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	var current sql.NullString
	var updated sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT reason, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM service_cancellations WHERE id = ?`, id).Scan(&current, &updated); err != nil {
		h.fail(w, err)
		return
	}
	var original any
	if current.Valid {
		original = current.String
	}
	if !sameRaw(reason.value, original) {
		now := time.Now().In(h.location).Truncate(time.Second)
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE service_cancellations SET reason = ?, updated_at = ? WHERE id = ?`, reason.value, now, id); err != nil {
			h.fail(w, err)
			return
		}
		query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
			Event: "updated", AuditableType: cancellationMorph, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "reason", Value: original}}, New: phpstr.OrderedObject{{Key: "reason", Value: reason.value}},
		})
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
		old := map[string]any{"reason": original}
		if updated.Valid {
			old["updated_at"] = updated.String
		}
		actor, _ := reqctx.UserID(ctx)
		h.events.Fire(ctx, h.origin(r), bridge.Event{Model: cancellationMorph, ID: id, Event: "updated", Old: old, UserID: &actor})
	}
	h.respondCancellation(w, r, id, http.StatusOK)
}

func (h *Handlers) DestroyCancellation(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.service_cancellations.delete") {
		return
	}
	id, ok := h.findID(w, r, "cancellation", "service_cancellations", cancellationMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var serviceID int64
	var reason, kind, status sql.NullString
	var created, updated sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT c.service_id, c.reason, c.type, s.status, DATE_FORMAT(c.created_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(c.updated_at, '%Y-%m-%d %H:%i:%s')
		FROM service_cancellations c LEFT JOIN services s ON s.id = c.service_id WHERE c.id = ?`, id).Scan(&serviceID, &reason, &kind, &status, &created, &updated); err != nil {
		h.fail(w, err)
		return
	}
	if kind.String == "immediate" || status.String == "cancelled" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This service has already been cancelled, so the request can no longer be withdrawn.", "")
		return
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM service_cancellations WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "deleted", AuditableType: cancellationMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "id", Value: id}, {Key: "service_id", Value: serviceID}, {Key: "reason", Value: str(reason)}, {Key: "type", Value: str(kind)}},
	})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	actor, _ := reqctx.UserID(ctx)
	h.events.Fire(ctx, h.origin(r), bridge.Event{Model: cancellationMorph, ID: id, Event: "deleted", UserID: &actor, Old: map[string]any{
		"service_id": serviceID, "reason": str(reason), "type": str(kind), "created_at": str(created), "updated_at": str(updated),
	}})
	noContent(w)
}
