package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/extensions"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const cancellationMorph = `App\Models\ServiceCancellation`

func (h *Handlers) WithEvents(events *bridge.Client, location *time.Location) *Handlers {
	h.events = events
	h.location = location
	return h
}

func (h *Handlers) CancelService(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := userID(r)
	raw := r.PathValue("service")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Service`, raw)
		return
	}
	var status string
	var planType sql.NullString
	err = h.db.QueryRowContext(ctx, `SELECT s.status, p.type FROM services s LEFT JOIN plans p ON p.id = s.plan_id WHERE s.user_id = ? AND s.id = ?`, user, id).Scan(&status, &planType)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w, `App\Models\Service`, strconv.FormatInt(id, 10))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}

	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	kindValue, _ := laravel.Field(input, "type")
	kind, _ := kindValue.(string)
	switch {
	case kindValue == nil:
		errs.Add("type", "required", nil)
	case kind != "end_of_period" && kind != "immediate":
		errs.Add("type", "in", nil)
	}
	reasonValue, _ := laravel.Field(input, "reason")
	reason, isString := reasonValue.(string)
	switch {
	case reasonValue == nil:
		errs.Add("reason", "required", nil)
	case !isString:
		errs.Add("reason", "string", nil)
	case utf8.RuneCountInString(reason) > 2000:
		errs.Add("reason", "max.string", map[string]string{"max": "2000"})
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	var cancelled bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM service_cancellations WHERE service_id = ?)`, id).Scan(&cancelled); err != nil {
		h.fail(w, err)
		return
	}
	if status == "cancelled" || planType.String == "free" || planType.String == "one-time" || cancelled {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This service cannot be cancelled.", "not_cancellable")
		return
	}

	now := time.Now().In(h.location).Truncate(time.Second)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO service_cancellations (service_id, type, reason, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, id, kind, reason, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	cancellationID, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	trusted := h.settings.Strings(ctx, "trusted_proxies")
	query, args := audit.Row(r, trusted, h.location, audit.Entry{
		Event: "created", AuditableType: cancellationMorph, AuditableID: cancellationID,
		New: phpstr.OrderedObject{{Key: "service_id", Value: id}, {Key: "type", Value: kind}, {Key: "reason", Value: reason}, {Key: "id", Value: cancellationID}},
	})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	url, ip, agent, method := audit.Origin(r, trusted)
	h.events.Fire(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method},
		bridge.Event{Model: cancellationMorph, ID: cancellationID, Event: "created", UserID: &user})
	laravel.WriteJSON(w, http.StatusCreated, map[string]string{"message": lang.T(ctx, "services.cancellation_requested", nil)})
}

func (h *Handlers) RenameService(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := userID(r)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	labelValue, _ := laravel.Field(input, "label")
	label, isString := labelValue.(string)
	switch {
	case labelValue == nil:
	case !isString:
		errs.Add("label", "string", nil)
	case utf8.RuneCountInString(label) > 255:
		errs.Add("label", "max.string", map[string]string{"max": "255"})
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	raw := r.PathValue("service")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Service`, raw)
		return
	}
	var current, updated sql.NullString
	err = h.db.QueryRowContext(ctx, `SELECT label, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM services WHERE user_id = ? AND id = ?`, user, id).Scan(&current, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w, `App\Models\Service`, strconv.FormatInt(id, 10))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	var next, old any
	if labelValue != nil {
		next = label
	}
	if current.Valid {
		old = current.String
	}
	if next != old {
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE services SET label = ?, updated_at = ? WHERE id = ?`, next, time.Now().In(h.location).Truncate(time.Second), id); err != nil {
			h.fail(w, err)
			return
		}
		trusted := h.settings.Strings(ctx, "trusted_proxies")
		query, args := audit.Row(r, trusted, h.location, audit.Entry{
			Event: "updated", AuditableType: `App\Models\Service`, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "label", Value: old}}, New: phpstr.OrderedObject{{Key: "label", Value: next}},
		})
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
		url, ip, agent, method := audit.Origin(r, trusted)
		previous := map[string]any{"label": old}
		if updated.Valid {
			previous["updated_at"] = updated.String
		}
		h.events.Fire(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method},
			bridge.Event{Model: `App\Models\Service`, ID: id, Event: "updated", Old: previous, UserID: &user})
	}
	h.ShowService(w, r.WithContext(context.WithValue(ctx, freshServiceKey{}, true)))
}

func (h *Handlers) AssignPaymentMethod(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := userID(r)
	raw := r.PathValue("service")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Service`, raw)
		return
	}
	var current sql.NullInt64
	var updated sql.NullString
	err = h.db.QueryRowContext(ctx, `SELECT billing_agreement_id, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM services WHERE user_id = ? AND id = ?`, user, id).Scan(&current, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w, `App\Models\Service`, strconv.FormatInt(id, 10))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	value, _ := laravel.Field(input, "billing_agreement_id")
	ulid, isString := value.(string)
	if value != nil && !isString {
		errs.Add("billing_agreement_id", "string", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	var next, nextULID any
	if ulid != "" {
		var agreementID, gatewayID int64
		err := h.db.QueryRowContext(ctx, `SELECT id, gateway_id FROM billing_agreements WHERE user_id = ? AND ulid = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, user, ulid).Scan(&agreementID, &gatewayID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			h.fail(w, err)
			return
		}
		valid := err == nil
		if valid {
			gateways, err := extensions.AgreementGateways(ctx, h.db, h.settings)
			if err != nil {
				h.fail(w, err)
				return
			}
			valid = slices.ContainsFunc(gateways, func(g extensions.Gateway) bool { return g.ID == gatewayID })
		}
		if !valid {
			message := lang.T(ctx, "Invalid payment method.", nil)
			laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": message, "errors": map[string][]string{"billing_agreement_id": {message}}})
			return
		}
		next, nextULID = agreementID, ulid
	}
	var old any
	if current.Valid {
		old = current.Int64
	}
	if next != old {
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE services SET billing_agreement_id = ?, updated_at = ? WHERE id = ?`, next, time.Now().In(h.location).Truncate(time.Second), id); err != nil {
			h.fail(w, err)
			return
		}
		trusted := h.settings.Strings(ctx, "trusted_proxies")
		query, args := audit.Row(r, trusted, h.location, audit.Entry{
			Event: "updated", AuditableType: `App\Models\Service`, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "billing_agreement_id", Value: old}}, New: phpstr.OrderedObject{{Key: "billing_agreement_id", Value: next}},
		})
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
		link, ip, agent, method := audit.Origin(r, trusted)
		previous := map[string]any{"billing_agreement_id": old}
		if updated.Valid {
			previous["updated_at"] = updated.String
		}
		h.events.Fire(ctx, bridge.Context{URL: link, IP: ip, UserAgent: agent, Method: method},
			bridge.Event{Model: `App\Models\Service`, ID: id, Event: "updated", Old: previous, UserID: &user})
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"billing_agreement_id": nextULID}})
}

var httpLink = regexp.MustCompile(`(?i)^https?://`)

func (h *Handlers) ServiceFunction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := userID(r)
	raw := r.PathValue("service")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Service`, raw)
		return
	}
	var status string
	var productID int64
	var serverID sql.NullInt64
	err = h.db.QueryRowContext(ctx, `SELECT s.status, s.product_id, p.server_id FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.user_id = ? AND s.id = ?`, user, id).Scan(&status, &productID, &serverID)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w, `App\Models\Service`, strconv.FormatInt(id, 10))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if status != "active" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This service is not active.", "not_active")
		return
	}
	var extension string
	if serverID.Valid {
		err := h.db.QueryRowContext(ctx, `SELECT extension FROM extensions WHERE id = ? AND type = 'server' AND deleted_at IS NULL`, serverID.Int64).Scan(&extension)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			h.fail(w, err)
			return
		}
	}
	actions, supported, err := h.serviceActions(ctx, id, productID, extension)
	if err != nil || !supported || h.servers == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	function := r.PathValue("function")
	allowed := false
	if extension == "Virtfusion" {
		props, _, err := h.serviceProperties(ctx, id)
		if err != nil {
			h.fail(w, err)
			return
		}
		if v := props["server_id"]; v != nil && *v != "" && *v != "0" {
			actions = append(actions, servers.Action{Type: "button", Label: "Go to Server", Function: "ssoLink"})
		}
	}
	for _, a := range actions {
		if a.Type == "button" && a.Function != nil && a.Function != "" && fmt.Sprint(a.Function) == function {
			allowed = true
		}
	}
	if !allowed {
		laravel.WriteError(w, http.StatusForbidden, "This action is not allowed.", "action_not_allowed")
		return
	}
	server, err := h.settings.For(ctx, `App\Models\Server`, serverID.Int64)
	if err != nil {
		h.fail(w, err)
		return
	}
	link, handled, err := h.servers.CallFunction(ctx, extension, server, id, user, function)
	if !handled {
		reqctx.ToLaravel(w, r)
		return
	}
	if err != nil {
		h.log.Error("service action failed", "service", id, "function", function, "error", err)
		laravel.WriteError(w, http.StatusBadGateway, "The action failed. Please try again or contact support.", "action_failed")
		return
	}
	var url any
	if httpLink.MatchString(link) {
		url = link
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"url": url}})
}
