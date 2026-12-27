package admin

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"path"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const userMorph = `App\Models\User`

var hiddenAuditFields = map[string]bool{"password": true, "remember_token": true, "tfa_secret": true, "updated_at": true, "created_at": true}

func classBasename(class string) string {
	if i := strings.LastIndex(class, `\`); i >= 0 {
		return class[i+1:]
	}
	return class
}

func auditScalar(value any) any {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		return phpstr.Limit(v, 300)
	case bool:
		if v {
			return "1"
		}
		return ""
	case json.Number:
		return phpstr.Limit(phpstr.JSONEncode(v), 300)
	}
	return phpstr.Limit(phpstr.JSONEncode(value), 300)
}

func auditFields(raw sql.NullString) phpstr.OrderedObject {
	if !raw.Valid {
		return nil
	}
	decoded, ok := phpstr.DecodeJSON(raw.String)
	if !ok {
		return nil
	}
	switch v := decoded.(type) {
	case phpstr.OrderedObject:
		return v
	case []any:
		out := phpstr.OrderedObject{}
		for i, item := range v {
			out = append(out, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
		}
		return out
	case nil:
		return nil
	}
	return phpstr.OrderedObject{{Key: "0", Value: decoded}}
}

func auditChanges(oldRaw, newRaw sql.NullString) []map[string]any {
	old, updated := auditFields(oldRaw), auditFields(newRaw)
	lookup := func(fields phpstr.OrderedObject, key string) any {
		for _, kv := range fields {
			if kv.Key == key {
				return kv.Value
			}
		}
		return nil
	}
	seen := map[string]bool{}
	out := []map[string]any{}
	for _, kv := range append(append(phpstr.OrderedObject{}, old...), updated...) {
		if seen[kv.Key] {
			continue
		}
		seen[kv.Key] = true
		if hiddenAuditFields[kv.Key] {
			continue
		}
		out = append(out, map[string]any{"field": kv.Key, "old": auditScalar(lookup(old, kv.Key)), "new": auditScalar(lookup(updated, kv.Key))})
	}
	return out
}

func (h *Handlers) Audits(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.audits.viewAny") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 255)
	event, _ := errs.String("event", query, 50)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	where := ` WHERE 1 = 1`
	var args []any
	if settings.Truthy(event) {
		where += ` AND a.event = ?`
		args = append(args, event)
	}
	if settings.Truthy(search) {
		pattern := like(search)
		where += ` AND (a.auditable_type LIKE ? OR a.auditable_id = ? OR a.ip_address LIKE ? OR (a.user_type = ? AND EXISTS (SELECT 1 FROM users su WHERE su.id = a.user_id AND su.email LIKE ?)))`
		args = append(args, pattern, search, pattern, userMorph, pattern)
	}
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audits a`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx,
		`SELECT a.id, a.event, a.auditable_type, a.auditable_id, a.old_values, a.new_values, a.ip_address, a.url, a.created_at, a.user_type,
			u.id, u.first_name, u.last_name, u.email
		FROM audits a LEFT JOIN users u ON u.id = a.user_id AND a.user_type = '`+strings.ReplaceAll(userMorph, `\`, `\\`)+`'`+where+` ORDER BY a.id DESC LIMIT ? OFFSET ?`,
		append(args, p.perPage, p.offset()), func(rows *sql.Rows) error {
			var id int64
			var event, auditableType string
			var auditableID sql.NullString
			var oldValues, newValues, ip, url, userType, first, last, email sql.NullString
			var created laravel.Timestamp
			var userID sql.NullInt64
			if err := rows.Scan(&id, &event, &auditableType, &auditableID, &oldValues, &newValues, &ip, &url, &created, &userType, &userID, &first, &last, &email); err != nil {
				return err
			}
			var subjectID any
			if auditableID.Valid {
				if n, err := strconv.ParseInt(auditableID.String, 10, 64); err == nil {
					subjectID = n
				} else {
					subjectID = auditableID.String
				}
			}
			var urlOut any
			if settings.Truthy(url.String) {
				urlOut = phpstr.Limit(url.String, 200)
			}
			out = append(out, map[string]any{
				"id": id, "event": event, "subject": classBasename(auditableType), "subject_id": subjectID,
				"user": summaryOf(userID, first, last, email), "changes": auditChanges(oldValues, newValues),
				"ip_address": nullString(ip), "url": urlOut, "created_at": created,
			})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

const emailSelect = `SELECT id, user_id, subject, ` + "`to`" + `, status, error, sent_at, created_at FROM email_logs`

func (h *Handlers) presentEmail(rows *sql.Rows) (map[string]any, error) {
	var id int64
	var userID sql.NullInt64
	var subject, to, status string
	var errText sql.NullString
	var sent sql.NullTime
	var created laravel.Timestamp
	if err := rows.Scan(&id, &userID, &subject, &to, &status, &errText, &sent, &created); err != nil {
		return nil, err
	}
	var errOut, sentOut any
	if settings.Truthy(errText.String) {
		errOut = phpstr.Limit(errText.String, 500)
	}
	if sent.Valid {
		sentOut = sent.Time.In(h.location).Format("2006-01-02 15:04:05")
	}
	return map[string]any{
		"id": id, "user_id": nullInt(userID), "subject": subject, "to": to, "status": status,
		"error": errOut, "sent_at": sentOut, "created_at": created,
	}, nil
}

func (h *Handlers) Emails(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.email_logs.viewAny") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 255)
	status, _ := errs.String("status", query, 50)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	where := ` WHERE 1 = 1`
	var args []any
	if settings.Truthy(status) {
		where += ` AND status = ?`
		args = append(args, status)
	}
	if settings.Truthy(search) {
		pattern := like(search)
		where += " AND (`to` LIKE ? OR subject LIKE ?)"
		args = append(args, pattern, pattern)
	}
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM email_logs`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx, emailSelect+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset()), func(rows *sql.Rows) error {
		item, err := h.presentEmail(rows)
		if err == nil {
			out = append(out, item)
		}
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

func (h *Handlers) Email(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.email_logs.view") {
		return
	}
	raw := r.PathValue("email")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\EmailLog] `+raw, "")
		return
	}
	var data map[string]any
	if err := h.each(r.Context(), emailSelect+` WHERE id = ?`, []any{id}, func(rows *sql.Rows) error {
		item, err := h.presentEmail(rows)
		data = item
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	if data == nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\EmailLog] `+strconv.FormatInt(id, 10), "")
		return
	}
	var body sql.NullString
	if err := h.db.QueryRowContext(r.Context(), `SELECT body FROM email_logs WHERE id = ?`, id).Scan(&body); err != nil {
		h.fail(w, err)
		return
	}
	data["body"] = nullString(body)
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (h *Handlers) presentDebug(rows *sql.Rows, full bool) (map[string]any, error) {
	var id int64
	var kind string
	var raw sql.NullString
	var created laravel.Timestamp
	if err := rows.Scan(&id, &kind, &raw, &created); err != nil {
		return nil, err
	}
	context := map[string]any{}
	var rawContext json.RawMessage = json.RawMessage("[]")
	if raw.Valid {
		if json.Unmarshal([]byte(raw.String), &context) == nil && len(context) > 0 {
			rawContext = json.RawMessage(raw.String)
		}
	}
	str := func(key string) string {
		s, _ := settings.PHPString(context[key])
		return s
	}
	var summary string
	if kind == "http" {
		summary = strings.Trim(str("method")+" "+str("url"), " \t\n\r\x00\x0B")
	} else {
		summary = phpstr.Limit(str("message"), 300)
	}
	var location any
	if file, ok := context["file"]; ok && file != nil {
		line := "?"
		if l, ok := context["line"]; ok && l != nil {
			line, _ = settings.PHPString(l)
		}
		fs, _ := settings.PHPString(file)
		location = path.Base(strings.ReplaceAll(fs, `\`, "/")) + ":" + line
	}
	var contextOut any
	if full {
		contextOut = rawContext
	}
	return map[string]any{
		"id": id, "type": kind, "summary": summary, "status": context["response_status"],
		"location": location, "context": contextOut, "created_at": created,
	}, nil
}

func (h *Handlers) Debug(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.debug_logs.view") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	kind, ok := errs.In("type", query, "exception", "http")
	if values, present := query["type"]; !present || len(values) == 0 || values[0] == "" {
		errs.Add("type", "required", nil)
		ok = false
	}
	search, _ := errs.String("search", query, 255)
	if errs.Failed() || !ok {
		errs.Write(w)
		return
	}
	where := ` WHERE type = ?`
	args := []any{kind}
	if settings.Truthy(search) {
		pattern := like(search)
		if kind == "http" {
			where += ` AND (json_unquote(json_extract(context, '$."url"')) LIKE ? OR json_unquote(json_extract(context, '$."response_status"')) LIKE ?)`
			args = append(args, pattern, pattern)
		} else {
			where += ` AND json_unquote(json_extract(context, '$."message"')) LIKE ?`
			args = append(args, pattern)
		}
	}
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM debug_logs`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx, `SELECT id, type, context, created_at FROM debug_logs`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset()), func(rows *sql.Rows) error {
		item, err := h.presentDebug(rows, false)
		if err == nil {
			out = append(out, item)
		}
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

func (h *Handlers) DebugEntry(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.debug_logs.view") {
		return
	}
	raw := r.PathValue("log")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\DebugLog] `+raw, "")
		return
	}
	var data map[string]any
	if err := h.each(r.Context(), `SELECT id, type, context, created_at FROM debug_logs WHERE id = ?`, []any{id}, func(rows *sql.Rows) error {
		item, err := h.presentDebug(rows, true)
		data = item
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	if data == nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\DebugLog] `+strconv.FormatInt(id, 10), "")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (h *Handlers) FailedJobs(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.failed_jobs.viewAny") {
		return
	}
	ctx := r.Context()
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM failed_jobs`).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx, `SELECT id, uuid, payload, queue, exception, failed_at FROM failed_jobs ORDER BY id DESC LIMIT ? OFFSET ?`, []any{p.perPage, p.offset()}, func(rows *sql.Rows) error {
		var id int64
		var uuid, payload, queue, exception sql.NullString
		var failed laravel.Timestamp
		if err := rows.Scan(&id, &uuid, &payload, &queue, &exception, &failed); err != nil {
			return err
		}
		job := "Unknown job"
		var decoded map[string]any
		if json.Unmarshal([]byte(payload.String), &decoded) == nil {
			if name, ok := decoded["displayName"]; ok && name != nil {
				job, _ = settings.PHPString(name)
			}
		}
		firstLine, _, _ := strings.Cut(exception.String, "\n")
		out = append(out, map[string]any{
			"id": id, "uuid": nullString(uuid), "job": classBasename(job), "queue": nullString(queue),
			"error": phpstr.Limit(firstLine, 300), "exception": phpstr.Limit(exception.String, 8000), "failed_at": failed,
		})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}
