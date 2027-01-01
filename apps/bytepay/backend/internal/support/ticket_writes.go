package support

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/attachments"
	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const messageMorph = `App\Models\TicketMessage`

func formValue(form *laravel.Form, key string) (string, bool, bool) {
	if _, isArray := form.Values[key+"[]"]; isArray {
		return "", true, true
	}
	values, ok := form.Values[key]
	if !ok || len(values) == 0 || values[0] == "" {
		return "", false, false
	}
	return values[0], true, false
}

func requireString(errs *validate.Errors, form *laravel.Form, key string, max int) string {
	value, present, isArray := formValue(form, key)
	switch {
	case !present:
		errs.Add(key, "required", nil)
	case isArray:
		errs.Add(key, "string", nil)
	case utf8.RuneCountInString(value) > max:
		errs.Add(key, "max.string", map[string]string{"max": strconv.Itoa(max)})
	}
	return value
}

func (h *Handlers) insertMessage(ctx context.Context, tx *sql.Tx, r *http.Request, ticketID, user int64, message string, now time.Time) (int64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO ticket_messages (ticket_id, user_id, message, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, ticketID, user, message, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "created", AuditableType: messageMorph, AuditableID: id,
		New: phpstr.OrderedObject{{Key: "user_id", Value: user}, {Key: "message", Value: message}, {Key: "ticket_id", Value: ticketID}, {Key: "id", Value: id}},
	})
	_, err = tx.ExecContext(ctx, query, args...)
	return id, err
}

func (h *Handlers) ReplyTicket(w http.ResponseWriter, r *http.Request) {
	if !h.enabled(w, r) {
		return
	}
	ctx := r.Context()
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
	form, err := laravel.ReadForm(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	if form.HasFiles && h.attachments == "" {
		reqctx.ToLaravel(w, r)
		return
	}
	errs := validate.New(ctx)
	message := requireString(errs, form, "message", 65000)
	for _, add := range attachments.ValidateUploads(errs, form) {
		add()
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	now := time.Now().In(h.location).Truncate(time.Second)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	var events []bridge.Event
	if status != "open" {
		if _, err := tx.ExecContext(ctx, `UPDATE tickets SET status = 'open', updated_at = ? WHERE id = ?`, now, id); err != nil {
			h.fail(w, err)
			return
		}
		query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
			Event: "updated", AuditableType: ticketMorph, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "status", Value: status}},
			New: phpstr.OrderedObject{{Key: "status", Value: "open"}},
		})
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			h.fail(w, err)
			return
		}
		old := map[string]any{"status": status}
		if updated.Valid {
			old["updated_at"] = updated.Time.In(h.location).Format("2006-01-02 15:04:05")
		}
		events = append(events, bridge.Event{Model: ticketMorph, ID: id, Event: "updated", Old: old, UserID: &user})
	}
	messageID, err := h.insertMessage(ctx, tx, r, id, user, message, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := attachments.StoreUploads(ctx, tx, h.attachments, messageID, form.FilesFor("attachments"), now); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	events = append(events, bridge.Event{Model: messageMorph, ID: messageID, Event: "created", UserID: &user})
	h.events.Fire(ctx, h.origin(r), events...)
	h.renderTicket(w, r, user, id, http.StatusCreated)
}

func (h *Handlers) departments(ctx context.Context) []string {
	out := []string{}
	switch v := h.setting(ctx, "ticket_departments").(type) {
	case []any:
		for _, d := range v {
			s, _ := settings.PHPString(d)
			out = append(out, s)
		}
	case map[string]any:
		for _, d := range v {
			s, _ := settings.PHPString(d)
			out = append(out, s)
		}
	case string:
		out = append(out, v)
	}
	return out
}

func (h *Handlers) CreateTicket(w http.ResponseWriter, r *http.Request) {
	if !h.enabled(w, r) {
		return
	}
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	form, err := laravel.ReadForm(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	if form.HasFiles && h.attachments == "" {
		reqctx.ToLaravel(w, r)
		return
	}

	errs := validate.New(ctx)
	var department any
	if departments := h.departments(ctx); len(departments) > 0 {
		value, present, isArray := formValue(form, "department")
		switch {
		case !present:
			errs.Add("department", "required", nil)
		case isArray || !contains(departments, value):
			errs.Add("department", "in", nil)
		default:
			department = value
		}
	} else if value, present, isArray := formValue(form, "department"); present && !isArray {
		department = value
	}

	var serviceID any
	if value, present, isArray := formValue(form, "service_id"); present {
		exists := false
		if !isArray {
			if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE id = ? AND user_id = ?)`, value, user).Scan(&exists); err != nil {
				h.fail(w, err)
				return
			}
		}
		if exists {
			serviceID = value
		} else {
			errs.Add("service_id", "exists", nil)
		}
	}
	subject := requireString(errs, form, "subject", 255)
	message := requireString(errs, form, "message", 65000)
	priority, present, isArray := formValue(form, "priority")
	switch {
	case !present:
		errs.Add("priority", "required", nil)
	case isArray || !contains([]string{"low", "medium", "high"}, priority):
		errs.Add("priority", "in", nil)
	}
	for _, add := range attachments.ValidateUploads(errs, form) {
		add()
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if !h.creations.allow(user) {
		const tooMany = "Too many ticket creation attempts. Please try again in 30 seconds."
		laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": tooMany, "errors": map[string][]string{"subject": {tooMany}}})
		return
	}

	now := time.Now().In(h.location).Truncate(time.Second)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO tickets (user_id, department, service_id, subject, priority, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		user, department, serviceID, subject, priority, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	ticketID, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "created", AuditableType: ticketMorph, AuditableID: ticketID,
		New: phpstr.OrderedObject{{Key: "user_id", Value: user}, {Key: "department", Value: department}, {Key: "service_id", Value: serviceID},
			{Key: "subject", Value: subject}, {Key: "priority", Value: priority}, {Key: "id", Value: ticketID}},
	})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	messageID, err := h.insertMessage(ctx, tx, r, ticketID, user, message, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := attachments.StoreUploads(ctx, tx, h.attachments, messageID, form.FilesFor("attachments"), now); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.events.Fire(ctx, h.origin(r),
		bridge.Event{Model: ticketMorph, ID: ticketID, Event: "created", UserID: &user},
		bridge.Event{Model: messageMorph, ID: messageID, Event: "created", UserID: &user},
	)
	h.renderTicket(w, r, user, ticketID, http.StatusCreated)
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

type creationLimiter struct {
	mu   sync.Mutex
	last map[int64]time.Time
}

func (c *creationLimiter) allow(user int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[int64]time.Time{}
	}
	now := time.Now()
	if last, ok := c.last[user]; ok && now.Sub(last) < 30*time.Second {
		return false
	}
	c.last[user] = now
	return true
}
