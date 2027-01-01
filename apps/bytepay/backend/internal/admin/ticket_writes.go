package admin

import (
	"context"
	"database/sql"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/attachments"
	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	ticketMorph        = `App\Models\Ticket`
	ticketMessageMorph = `App\Models\TicketMessage`
)

func formInput(r *http.Request) (phpstr.OrderedObject, *laravel.Form, bool, error) {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType == "application/json" || mediaType == "" {
		return laravel.BufferInput(r), nil, false, nil
	}
	form, err := laravel.ReadForm(r)
	if err != nil {
		return nil, nil, false, err
	}
	out := phpstr.OrderedObject{}
	for key, values := range form.Values {
		if name, ok := strings.CutSuffix(key, "[]"); ok {
			list := make([]any, len(values))
			for i, v := range values {
				list[i] = nullIfEmpty(v)
			}
			out = append(out, phpstr.KeyValue{Key: name, Value: list})
			continue
		}
		if strings.Contains(key, "[") {
			return nil, form, true, nil
		}
		out = append(out, phpstr.KeyValue{Key: key, Value: nullIfEmpty(values[len(values)-1])})
	}
	return out, form, form.HasFiles, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type ticketTx struct {
	h      *Handlers
	r      *http.Request
	tx     *sql.Tx
	now    time.Time
	actor  int64
	events []bridge.Event
}

func (t *ticketTx) audit(e audit.Entry) error {
	query, args := audit.Row(t.r, t.h.settings.Strings(t.r.Context(), "trusted_proxies"), t.h.location, e)
	_, err := t.tx.ExecContext(t.r.Context(), query, args...)
	return err
}

func (t *ticketTx) setStatus(ctx context.Context, id int64, status string) error {
	var current string
	var updated sql.NullString
	if err := t.tx.QueryRowContext(ctx, `SELECT status, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM tickets WHERE id = ?`, id).Scan(&current, &updated); err != nil {
		return err
	}
	if current == status {
		return nil
	}
	if _, err := t.tx.ExecContext(ctx, `UPDATE tickets SET status = ?, updated_at = ? WHERE id = ?`, status, t.now, id); err != nil {
		return err
	}
	if err := t.audit(audit.Entry{Event: "updated", AuditableType: ticketMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "status", Value: current}}, New: phpstr.OrderedObject{{Key: "status", Value: status}}}); err != nil {
		return err
	}
	old := map[string]any{"status": current}
	if updated.Valid {
		old["updated_at"] = updated.String
	}
	t.events = append(t.events, bridge.Event{Model: ticketMorph, ID: id, Event: "updated", Old: old, UserID: &t.actor})
	return nil
}

func (t *ticketTx) addMessage(ctx context.Context, ticket, owner int64, message string) (int64, error) {
	target := "open"
	if owner != t.actor {
		target = "replied"
	}
	res, err := t.tx.ExecContext(ctx, `INSERT INTO ticket_messages (ticket_id, user_id, message, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, ticket, t.actor, message, t.now, t.now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := t.setStatus(ctx, ticket, target); err != nil {
		return 0, err
	}
	if err := t.audit(audit.Entry{Event: "created", AuditableType: ticketMessageMorph, AuditableID: id,
		New: phpstr.OrderedObject{{Key: "user_id", Value: t.actor}, {Key: "message", Value: message}, {Key: "ticket_id", Value: ticket}, {Key: "id", Value: id}}}); err != nil {
		return 0, err
	}
	t.events = append(t.events, bridge.Event{Model: ticketMessageMorph, ID: id, Event: "created", UserID: &t.actor})
	return id, nil
}

func (h *Handlers) beginTicketTx(r *http.Request) (*ticketTx, error) {
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		return nil, err
	}
	actor, _ := reqctx.UserID(r.Context())
	return &ticketTx{h: h, r: r, tx: tx, now: time.Now().In(h.location).Truncate(time.Second), actor: actor}, nil
}

func (t *ticketTx) commit() error {
	if err := t.tx.Commit(); err != nil {
		return err
	}
	t.h.events.Fire(t.r.Context(), t.h.origin(t.r), t.events...)
	return nil
}

func (h *Handlers) ReplyTicket(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tickets.update") {
		return
	}
	id, ok := h.findID(w, r, "ticket", "tickets", ticketMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	input, form, files, err := formInput(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	if files && (h.attachments == "" || input == nil) {
		reqctx.ToLaravel(w, r)
		return
	}
	errs := validate.New(ctx)
	message := requiredString(errs, input, "message", 65000)
	uploads := ticketUploads(errs, input, form)
	closeValue := lookup(input, "close")
	if closeValue.present {
		if _, ok := laravelBool(closeValue.value); !ok {
			errs.Add("close", "boolean", nil)
		}
	}
	for _, add := range uploads {
		add()
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	closing, _ := laravelBool(closeValue.value)

	var owner int64
	if err := h.db.QueryRowContext(ctx, `SELECT user_id FROM tickets WHERE id = ?`, id).Scan(&owner); err != nil {
		h.fail(w, err)
		return
	}
	t, err := h.beginTicketTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	messageID, err := t.addMessage(ctx, id, owner, message.text())
	if err != nil {
		h.fail(w, err)
		return
	}
	if form != nil {
		if err := attachments.StoreUploads(ctx, t.tx, h.attachments, messageID, form.FilesFor("attachments"), t.now); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	if closing {
		closer, err := h.beginTicketTx(r)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer closer.tx.Rollback()
		if err := closer.setStatus(ctx, id, "closed"); err != nil {
			h.fail(w, err)
			return
		}
		if err := closer.commit(); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.writeTicket(w, r, id, http.StatusCreated)
}

func (h *Handlers) staffExists(ctx context.Context, value any) (bool, error) {
	var exists bool
	err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND role_id IS NOT NULL)`, phpScalarArg(value)).Scan(&exists)
	return exists, err
}

func phpScalarArg(value any) any {
	if v := phpValue(value); v != nil {
		return v
	}
	return nil
}

func (h *Handlers) UpdateTicket(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tickets.update") {
		return
	}
	id, ok := h.findID(w, r, "ticket", "tickets", ticketMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	changes := map[string]any{}
	for _, rule := range []struct {
		key     string
		allowed []string
	}{{"status", ticketStatuses}, {"priority", ticketPriorities}} {
		f := lookup(input, rule.key)
		if !f.present {
			continue
		}
		if f.value == nil {
			errs.Add(rule.key, "in", nil)
		} else {
			requiredIn(errs, input, rule.key, rule.allowed)
		}
		changes[rule.key] = phpValue(f.value)
	}
	if f := lookup(input, "department"); f.present {
		nullableString(errs, input, "department", 255)
		changes["department"] = f.value
	}
	if f := lookup(input, "assigned_to"); f.present {
		if f.value != nil {
			switch f.value.(type) {
			case string, interface{ String() string }:
			default:
				reqctx.ToLaravel(w, r)
				return
			}
			exists, err := h.staffExists(ctx, f.value)
			if err != nil {
				h.fail(w, err)
				return
			}
			if !exists {
				errs.Add("assigned_to", "exists", nil)
			}
		}
		changes["assigned_to"] = phpValue(f.value)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	var subject, status, priority string
	var department sql.NullString
	var assigned sql.NullInt64
	var updated sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT subject, status, priority, department, assigned_to, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM tickets WHERE id = ?`, id).
		Scan(&subject, &status, &priority, &department, &assigned, &updated); err != nil {
		h.fail(w, err)
		return
	}
	current := map[string]any{"status": status, "priority": priority, "department": nil, "assigned_to": nil}
	if department.Valid {
		current["department"] = department.String
	}
	if assigned.Valid {
		current["assigned_to"] = assigned.Int64
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	old := map[string]any{}
	var sets []string
	var args []any
	for _, column := range []string{"status", "priority", "department", "assigned_to"} {
		value, given := changes[column]
		if !given || sameRaw(value, current[column]) {
			continue
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: current[column]})
		newValues = append(newValues, phpstr.KeyValue{Key: column, Value: value})
		old[column] = current[column]
		sets = append(sets, "`"+column+"` = ?")
		args = append(args, value)
	}
	if len(sets) > 0 {
		t, err := h.beginTicketTx(r)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer t.tx.Rollback()
		sets = append(sets, "updated_at = ?")
		args = append(args, t.now, id)
		if _, err := t.tx.ExecContext(ctx, "UPDATE tickets SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := t.audit(audit.Entry{Event: "updated", AuditableType: ticketMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
			h.fail(w, err)
			return
		}
		if updated.Valid {
			old["updated_at"] = updated.String
		}
		t.events = append(t.events, bridge.Event{Model: ticketMorph, ID: id, Event: "updated", Old: old, UserID: &t.actor})
		if err := t.commit(); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.writeTicket(w, r, id, http.StatusOK)
}

func (h *Handlers) StoreTicket(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tickets.create") {
		return
	}
	ctx := r.Context()
	input, form, files, err := formInput(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	if files && (h.attachments == "" || input == nil) {
		reqctx.ToLaravel(w, r)
		return
	}
	errs := validate.New(ctx)
	user := lookup(input, "user_id")
	if user.value == nil {
		errs.Add("user_id", "required", nil)
	} else {
		checked, ok := nullableInteger(errs, input, "user_id", noLimit, noLimit)
		if !ok {
			reqctx.ToLaravel(w, r)
			return
		}
		if !h.existingID(w, r, errs, checked, "user_id", "users") {
			return
		}
	}
	subject := requiredString(errs, input, "subject", 255)
	priority := requiredIn(errs, input, "priority", ticketPriorities)
	department := nullableString(errs, input, "department", 255)
	service, ok := nullableInteger(errs, input, "service_id", noLimit, noLimit)
	if !ok {
		reqctx.ToLaravel(w, r)
		return
	}
	if service.value != nil {
		serviceID, valid := integerValue(service.value)
		exists := false
		if valid {
			if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE id = ? AND user_id = ?)`, serviceID, phpScalarArg(user.value)).Scan(&exists); err != nil {
				h.fail(w, err)
				return
			}
		}
		if !exists {
			errs.Add("service_id", "exists", nil)
		}
	}
	assigned := lookup(input, "assigned_to")
	if assigned.value != nil {
		switch assigned.value.(type) {
		case string, interface{ String() string }:
		default:
			reqctx.ToLaravel(w, r)
			return
		}
		exists, err := h.staffExists(ctx, assigned.value)
		if err != nil {
			h.fail(w, err)
			return
		}
		if !exists {
			errs.Add("assigned_to", "exists", nil)
		}
	}
	message := requiredString(errs, input, "message", 65000)
	for _, add := range ticketUploads(errs, input, form) {
		add()
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	owner, _ := integerValue(user.value)
	values := phpstr.OrderedObject{
		{Key: "user_id", Value: phpValue(user.value)},
		{Key: "subject", Value: subject.text()},
		{Key: "priority", Value: priority.text()},
		{Key: "department", Value: department.value},
		{Key: "service_id", Value: phpValue(service.value)},
		{Key: "assigned_to", Value: phpValue(assigned.value)},
		{Key: "status", Value: "replied"},
	}
	t, err := h.beginTicketTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	columns := make([]string, 0, len(values)+2)
	args := make([]any, 0, len(values)+2)
	for _, kv := range values {
		columns = append(columns, kv.Key)
		args = append(args, kv.Value)
	}
	columns = append(columns, "updated_at", "created_at")
	args = append(args, t.now, t.now)
	res, err := t.tx.ExecContext(ctx, "INSERT INTO tickets ("+joinColumns(columns)+") VALUES ("+placeholders(len(columns))+")", args...)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := t.audit(audit.Entry{Event: "created", AuditableType: ticketMorph, AuditableID: id, New: append(values, phpstr.KeyValue{Key: "id", Value: id})}); err != nil {
		h.fail(w, err)
		return
	}
	t.events = append(t.events, bridge.Event{Model: ticketMorph, ID: id, Event: "created", UserID: &t.actor})
	messageID, err := t.addMessage(ctx, id, owner, message.text())
	if err != nil {
		h.fail(w, err)
		return
	}
	if form != nil {
		if err := attachments.StoreUploads(ctx, t.tx, h.attachments, messageID, form.FilesFor("attachments"), t.now); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.writeTicket(w, r, id, http.StatusCreated)
}

func (h *Handlers) DestroyTicket(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tickets.delete") {
		return
	}
	id, ok := h.findID(w, r, "ticket", "tickets", ticketMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var hasAttachments bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ticket_message_attachments a JOIN ticket_messages m ON m.id = a.ticket_message_id WHERE m.ticket_id = ?)`, id).Scan(&hasAttachments); err != nil {
		h.fail(w, err)
		return
	}
	if hasAttachments && h.attachments == "" {
		reqctx.ToLaravel(w, r)
		return
	}
	var removed []string
	t, err := h.beginTicketTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	type messageRow struct {
		id, user         int64
		message          string
		mailLog          sql.NullInt64
		created, updated sql.NullString
	}
	var messages []messageRow
	rows, err := t.tx.QueryContext(ctx, `SELECT id, user_id, message, ticket_mail_log_id, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM ticket_messages WHERE ticket_id = ? ORDER BY id`, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	for rows.Next() {
		var m messageRow
		if err := rows.Scan(&m.id, &m.user, &m.message, &m.mailLog, &m.created, &m.updated); err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		messages = append(messages, m)
	}
	rows.Close()
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	for _, m := range messages {
		paths, err := t.tx.QueryContext(ctx, `SELECT path FROM ticket_message_attachments WHERE ticket_message_id = ? ORDER BY id`, m.id)
		if err != nil {
			h.fail(w, err)
			return
		}
		for paths.Next() {
			var p string
			paths.Scan(&p)
			removed = append(removed, p)
		}
		paths.Close()
		if _, err := t.tx.ExecContext(ctx, `DELETE FROM ticket_message_attachments WHERE ticket_message_id = ?`, m.id); err != nil {
			h.fail(w, err)
			return
		}
		if _, err := t.tx.ExecContext(ctx, `DELETE FROM ticket_messages WHERE id = ?`, m.id); err != nil {
			h.fail(w, err)
			return
		}
		var mailLog any
		if m.mailLog.Valid {
			mailLog = m.mailLog.Int64
		}
		if err := t.audit(audit.Entry{Event: "deleted", AuditableType: ticketMessageMorph, AuditableID: m.id, Old: phpstr.OrderedObject{
			{Key: "id", Value: m.id}, {Key: "ticket_id", Value: id}, {Key: "user_id", Value: m.user}, {Key: "message", Value: m.message}, {Key: "ticket_mail_log_id", Value: mailLog},
		}}); err != nil {
			h.fail(w, err)
			return
		}
		t.events = append(t.events, bridge.Event{Model: ticketMessageMorph, ID: m.id, Event: "deleted", UserID: &t.actor, Old: map[string]any{
			"ticket_id": id, "user_id": m.user, "message": m.message, "ticket_mail_log_id": mailLog, "created_at": str(m.created), "updated_at": str(m.updated),
		}})
	}
	var subject, status, priority string
	var department sql.NullString
	var owner int64
	var assigned, service sql.NullInt64
	var created, updated sql.NullString
	if err := t.tx.QueryRowContext(ctx, `SELECT subject, status, priority, department, user_id, assigned_to, service_id, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM tickets WHERE id = ?`, id).
		Scan(&subject, &status, &priority, &department, &owner, &assigned, &service, &created, &updated); err != nil {
		h.fail(w, err)
		return
	}
	num := func(v sql.NullInt64) any {
		if v.Valid {
			return v.Int64
		}
		return nil
	}
	if _, err := t.tx.ExecContext(ctx, `DELETE FROM tickets WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if err := t.audit(audit.Entry{Event: "deleted", AuditableType: ticketMorph, AuditableID: id, Old: phpstr.OrderedObject{
		{Key: "id", Value: id}, {Key: "subject", Value: subject}, {Key: "status", Value: status}, {Key: "priority", Value: priority},
		{Key: "department", Value: str(department)}, {Key: "user_id", Value: owner}, {Key: "assigned_to", Value: num(assigned)}, {Key: "service_id", Value: num(service)},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	t.events = append(t.events, bridge.Event{Model: ticketMorph, ID: id, Event: "deleted", UserID: &t.actor, Old: map[string]any{
		"subject": subject, "status": status, "priority": priority, "department": str(department), "user_id": owner,
		"assigned_to": num(assigned), "service_id": num(service), "created_at": str(created), "updated_at": str(updated),
	}})
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	for _, p := range removed {
		os.Remove(filepath.Join(h.attachments, filepath.FromSlash(p)))
	}
	noContent(w)
}

func ticketUploads(errs *validate.Errors, input phpstr.OrderedObject, form *laravel.Form) []func() {
	if form == nil {
		if v, has := laravel.Field(input, "attachments"); has {
			if _, isList := v.([]any); !isList {
				if _, isObj := v.(phpstr.OrderedObject); !isObj {
					errs.Add("attachments", "array", nil)
				}
			}
		}
		return nil
	}
	return attachments.ValidateUploads(errs, form)
}
