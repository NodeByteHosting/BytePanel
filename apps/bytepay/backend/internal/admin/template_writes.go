package admin

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const templateMorph = `App\Models\NotificationTemplate`

var (
	enabledStatuses = []string{"force", "choice_on", "choice_off", "never"}
	templateColumns = []string{"subject", "in_app_title", "enabled", "mail_enabled", "in_app_enabled", "body", "in_app_body", "edit_preference_message", "in_app_url", "cc", "bcc"}
)

func displayName(r *http.Request, attribute string) string {
	if custom := lang.T(r.Context(), "validation.attributes."+attribute, nil); custom != "validation.attributes."+attribute {
		return custom
	}
	return strings.ReplaceAll(attribute, "_", " ")
}

func emailList(w http.ResponseWriter, r *http.Request, errs *validate.Errors, input phpstr.OrderedObject, key string) (any, bool, bool) {
	f := lookup(input, key)
	if !f.present {
		return nil, false, true
	}
	items, isList := f.value.([]any)
	if !isList {
		if obj, isObject := f.value.(phpstr.OrderedObject); isObject && len(obj) == 0 {
			items, isList = []any{}, true
		}
	}
	if !isList {
		errs.Add(key, "array", nil)
		return nil, true, true
	}
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			reqctx.ToLaravel(w, r)
			return nil, false, false
		}
		name := key + "." + strconv.Itoa(i)
		if !laravel.ValidEmail(s) {
			errs.AddWildcard(name, "email", nil)
		}
		if utf8.RuneCountInString(s) > 255 {
			errs.AddWildcard(name, "max.string", map[string]string{"max": "255"})
		}
	}
	return phpstr.JSONEncode(items), true, true
}

func (h *Handlers) UpdateTemplate(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.email_templates.update") {
		return
	}
	id, ok := h.findID(w, r, "template", "notification_templates", templateMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	next := map[string]any{}
	if f := lookup(input, "enabled"); f.present {
		next["enabled"] = booleanField(errs, input, "enabled", true)
	}
	if f := nullableString(errs, input, "edit_preference_message", 255); f.present {
		next["edit_preference_message"] = f.value
	}
	next["subject"] = requiredString(errs, input, "subject", 255).value
	next["mail_enabled"] = requiredIn(errs, input, "mail_enabled", enabledStatuses).value
	next["body"] = requiredString(errs, input, "body", 65535).value
	for _, key := range []string{"cc", "bcc"} {
		value, present, ok := emailList(w, r, errs, input, key)
		if !ok {
			return
		}
		if present {
			next[key] = value
		}
	}
	inApp := requiredIn(errs, input, "in_app_enabled", enabledStatuses)
	next["in_app_enabled"] = inApp.value
	for _, rule := range []struct {
		key string
		max int
	}{{"in_app_title", 255}, {"in_app_body", 1000}} {
		f := lookup(input, rule.key)
		if f.value == nil {
			if inApp.value != "never" {
				errs.Add(rule.key, "required_unless", map[string]string{"other": displayName(r, "in_app_enabled"), "values": "never"})
			}
		} else {
			nullableString(errs, input, rule.key, rule.max)
		}
		if f.present {
			next[rule.key] = f.value
		}
	}
	url := nullableString(errs, input, "in_app_url", 500)
	next["in_app_url"] = url.value
	if errs.Failed() {
		errs.Write(w)
		return
	}

	var subject, mail, app sql.NullString
	var title, body, appBody, message, link, cc, bcc sql.NullString
	var enabled sql.NullInt64
	if err := h.db.QueryRowContext(ctx, `SELECT subject, in_app_title, enabled, mail_enabled, in_app_enabled, body, in_app_body, edit_preference_message, in_app_url, cc, bcc FROM notification_templates WHERE id = ?`, id).
		Scan(&subject, &title, &enabled, &mail, &app, &body, &appBody, &message, &link, &cc, &bcc); err != nil {
		h.fail(w, err)
		return
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	var enabledValue any
	if enabled.Valid {
		enabledValue = enabled.Int64
	}
	current := map[string]any{
		"subject": str(subject), "in_app_title": str(title), "enabled": enabledValue, "mail_enabled": str(mail), "in_app_enabled": str(app),
		"body": str(body), "in_app_body": str(appBody), "edit_preference_message": str(message), "in_app_url": str(link), "cc": str(cc), "bcc": str(bcc),
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	var sets []string
	var args []any
	for _, column := range templateColumns {
		value, given := next[column]
		if !given {
			continue
		}
		original := current[column]
		var same bool
		switch column {
		case "enabled":
			a, _ := laravelBool(value)
			b, _ := laravelBool(original)
			same = value != nil && original != nil && a == b
		case "cc", "bcc":
			same = value == original || sameJSONArray(value, original)
		default:
			same = sameRaw(value, original)
		}
		if same {
			continue
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: original})
		newValues = append(newValues, phpstr.KeyValue{Key: column, Value: value})
		stored := value
		if column == "enabled" {
			stored, _ = laravelBool(value)
		}
		sets = append(sets, "`"+column+"` = ?")
		args = append(args, stored)
	}
	if len(sets) > 0 {
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		now := nowIn(h.location)
		sets = append(sets, "updated_at = ?")
		args = append(args, now, id)
		if _, err := tx.ExecContext(ctx, "UPDATE notification_templates SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		query, auditArgs := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
			Event: "updated", AuditableType: templateMorph, AuditableID: id, Old: oldValues, New: newValues,
		})
		if _, err := tx.ExecContext(ctx, query, auditArgs...); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.writeTemplate(w, r, id)
}
