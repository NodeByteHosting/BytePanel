package admin

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) NotificationTemplates(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.email_templates.viewAny") {
		return
	}
	out := []map[string]any{}
	if err := h.each(r.Context(), "SELECT id, `key`, subject, enabled, mail_enabled, in_app_enabled FROM notification_templates ORDER BY `key`", nil, func(rows *sql.Rows) error {
		var id int64
		var key string
		var subject, mail, app sql.NullString
		var enabled bool
		if err := rows.Scan(&id, &key, &subject, &enabled, &mail, &app); err != nil {
			return err
		}
		out = append(out, map[string]any{
			"id": id, "key": key, "name": phpstr.Headline(key), "subject": nullString(subject), "enabled": enabled,
			"mail_enabled": nullString(mail), "in_app_enabled": nullString(app),
		})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) NotificationTemplate(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.email_templates.viewAny") {
		return
	}
	raw := r.PathValue("template")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\NotificationTemplate] `+raw, "")
		return
	}
	h.writeTemplate(w, r, id)
}

func (h *Handlers) writeTemplate(w http.ResponseWriter, r *http.Request, id int64) {
	var found bool
	var data map[string]any
	if err := h.each(r.Context(),
		"SELECT id, `key`, enabled, edit_preference_message, subject, mail_enabled, body, cc, bcc, in_app_enabled, in_app_title, in_app_body, in_app_url, updated_at FROM notification_templates WHERE id = ?",
		[]any{id}, func(rows *sql.Rows) error {
			var tid int64
			var key string
			var enabled bool
			var message, subject, mail, body, cc, bcc, app, title, appBody, url sql.NullString
			var updated laravel.Timestamp
			if err := rows.Scan(&tid, &key, &enabled, &message, &subject, &mail, &body, &cc, &bcc, &app, &title, &appBody, &url, &updated); err != nil {
				return err
			}
			found = true
			data = map[string]any{
				"id": tid, "key": key, "name": phpstr.Headline(key), "enabled": enabled, "edit_preference_message": nullString(message),
				"subject": nullString(subject), "mail_enabled": nullString(mail), "body": nullString(body),
				"cc": arrayValues(cc), "bcc": arrayValues(bcc), "in_app_enabled": nullString(app),
				"in_app_title": nullString(title), "in_app_body": nullString(appBody), "in_app_url": nullString(url), "updated_at": updated,
			}
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	if !found {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\NotificationTemplate] `+strconv.FormatInt(id, 10), "")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func arrayValues(raw sql.NullString) []any {
	out := []any{}
	if !raw.Valid {
		return out
	}
	var decoded any
	if json.Unmarshal([]byte(raw.String), &decoded) != nil {
		return out
	}
	switch v := decoded.(type) {
	case nil:
	case []any:
		out = v
	case map[string]any:
		dec := json.NewDecoder(strings.NewReader(raw.String))
		dec.Token()
		for dec.More() {
			dec.Token()
			var value any
			if dec.Decode(&value) != nil {
				break
			}
			out = append(out, value)
		}
	default:
		out = append(out, v)
	}
	return out
}

func (h *Handlers) CustomProperties(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.custom_properties.viewAny") {
		return
	}
	ctx := r.Context()
	usage := map[int64]int64{}
	if err := h.each(ctx, `SELECT custom_property_id, COUNT(*) FROM properties WHERE custom_property_id IS NOT NULL GROUP BY custom_property_id`, nil, func(rows *sql.Rows) error {
		var id, n int64
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		usage[id] = n
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx, "SELECT id, name, `key`, type, description, allowed_values, validation, non_editable, required, show_on_invoice FROM custom_properties ORDER BY name", nil, func(rows *sql.Rows) error {
		var id int64
		var name, key, kind string
		var description, allowed, validation sql.NullString
		var nonEditable, required, showOnInvoice bool
		if err := rows.Scan(&id, &name, &key, &kind, &description, &allowed, &validation, &nonEditable, &required, &showOnInvoice); err != nil {
			return err
		}
		out = append(out, map[string]any{
			"id": id, "name": name, "key": key, "model": "user", "type": kind, "description": nullString(description),
			"allowed_values": arrayValues(allowed), "validation": nullString(validation), "non_editable": nonEditable,
			"required": required, "show_on_invoice": showOnInvoice, "values_count": usage[id],
		})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) Cancellations(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.service_cancellations.viewAny") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 100)
	kind, _ := errs.In("type", query, "end_of_period", "immediate")
	if errs.Failed() {
		errs.Write(w)
		return
	}

	where := ` WHERE 1 = 1`
	var args []any
	if term := phpstr.Trim(search); term != "" {
		pattern := like(term)
		inner := ``
		if isDigits(term) {
			n, _ := strconv.ParseInt(term, 10, 64)
			inner = `s.id = ? OR `
			args = append(args, pattern, n)
		} else {
			args = append(args, pattern)
		}
		where += ` AND (c.reason LIKE ? OR EXISTS (SELECT 1 FROM services s WHERE s.id = c.service_id AND (` + inner + `
			EXISTS (SELECT 1 FROM users u WHERE u.id = s.user_id AND u.email LIKE ?)
			OR EXISTS (SELECT 1 FROM products p WHERE p.id = s.product_id AND p.name LIKE ?))))`
		args = append(args, pattern, pattern)
	}
	if kind != "" {
		where += ` AND c.type = ?`
		args = append(args, kind)
	}

	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM service_cancellations c`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx, cancellationSelect+where+` ORDER BY c.id DESC LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset()), func(rows *sql.Rows) error {
		item, err := h.scanCancellation(rows)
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

const cancellationSelect = `SELECT c.id, c.type, c.reason, c.created_at, s.id, s.status, s.expires_at, p.name, pl.name, u.id, u.first_name, u.last_name, u.email
	FROM service_cancellations c
	LEFT JOIN services s ON s.id = c.service_id
	LEFT JOIN products p ON p.id = s.product_id
	LEFT JOIN plans pl ON pl.id = s.plan_id
	LEFT JOIN users u ON u.id = s.user_id`

func (h *Handlers) scanCancellation(rows *sql.Rows) (map[string]any, error) {
	var id int64
	var kind, reason, status, product, plan, first, last, email sql.NullString
	var created laravel.Timestamp
	var serviceID, userID sql.NullInt64
	var expires sql.NullTime
	if err := rows.Scan(&id, &kind, &reason, &created, &serviceID, &status, &expires, &product, &plan, &userID, &first, &last, &email); err != nil {
		return nil, err
	}
	var service any
	if serviceID.Valid {
		var expiresAt laravel.Timestamp
		if expires.Valid {
			expiresAt = laravel.TimestampOf(dateInLocation(expires.Time, h.location))
		}
		service = map[string]any{"id": serviceID.Int64, "status": status.String, "product": nullString(product), "plan": nullString(plan), "expires_at": expiresAt}
	}
	return map[string]any{
		"id": id, "type": nullString(kind), "reason": nullString(reason), "created_at": created,
		"service": service, "user": summaryOf(userID, first, last, email),
	}, nil
}
