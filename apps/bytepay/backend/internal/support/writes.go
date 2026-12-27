package support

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
	"nodebytehosting/bytepay-backend/internal/settings"
)

const ticketMorph = `App\Models\Ticket`

func (h *Handlers) WithEvents(events *bridge.Client, location *time.Location) *Handlers {
	h.events = events
	h.location = location
	return h
}

func (h *Handlers) CloseTicket(w http.ResponseWriter, r *http.Request) {
	if !h.enabled(w, r) {
		return
	}
	ctx := r.Context()
	if settings.Truthy(h.setting(ctx, "ticket_client_closing_disabled")) {
		laravel.WriteError(w, http.StatusForbidden, "Closing tickets is disabled.", "closing_disabled")
		return
	}
	user, _ := reqctx.UserID(ctx)
	raw := r.PathValue("ticket")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Ticket] `+raw, "")
		return
	}
	var status string
	var updated sql.NullTime
	err = h.db.QueryRowContext(ctx, `SELECT status, updated_at FROM tickets WHERE user_id = ? AND id = ?`, user, id).Scan(&status, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Ticket] `+strconv.FormatInt(id, 10), "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}

	if status != "closed" {
		now := time.Now().In(h.location).Truncate(time.Second)
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE tickets SET status = 'closed', updated_at = ? WHERE id = ?`, now, id); err != nil {
			h.fail(w, err)
			return
		}
		query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
			Event: "updated", AuditableType: ticketMorph, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "status", Value: status}},
			New: phpstr.OrderedObject{{Key: "status", Value: "closed"}},
		})
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
		old := map[string]any{"status": status}
		if updated.Valid {
			old["updated_at"] = updated.Time.In(h.location).Format("2006-01-02 15:04:05")
		}
		h.events.Fire(ctx, h.origin(r), bridge.Event{Model: ticketMorph, ID: id, Event: "updated", Old: old, UserID: &user})
	}
	h.Ticket(w, r)
}

func (h *Handlers) origin(r *http.Request) bridge.Context {
	url, ip, agent, method := audit.Origin(r, h.settings.Strings(r.Context(), "trusted_proxies"))
	return bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}
}
