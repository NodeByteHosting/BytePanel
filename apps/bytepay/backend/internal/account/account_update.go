package account

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type customProperty struct {
	id                    int64
	key, name             string
	required, nonEditable bool
	validation            string
}

func requiredText(errs *validate.Errors, input phpstr.OrderedObject, field string, max int) string {
	value, raw := stringField(input, field)
	switch raw.(type) {
	case nil:
		errs.Add(field, "required", nil)
	case string:
		if utf8.RuneCountInString(value) > max {
			errs.Add(field, "max.string", map[string]string{"max": "255"})
		}
	default:
		errs.Add(field, "string", nil)
	}
	return value
}

func (h *Handlers) UpdateAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)

	var properties []customProperty
	rows, err := h.db.QueryContext(ctx, "SELECT id, `key`, name, required, non_editable, validation FROM custom_properties WHERE model = ? ORDER BY id", userType)
	if err != nil {
		h.fail(w, err)
		return
	}
	for rows.Next() {
		var p customProperty
		var validation sql.NullString
		if err := rows.Scan(&p.id, &p.key, &p.name, &p.required, &p.nonEditable, &validation); err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		p.validation = strings.TrimSpace(validation.String)
		properties = append(properties, p)
	}
	rows.Close()

	input := laravel.BufferInput(r)

	var first, last sql.NullString
	var email string
	var verified sql.NullTime
	if err := h.db.QueryRowContext(ctx, `SELECT first_name, last_name, email, email_verified_at FROM users WHERE id = ?`, user).Scan(&first, &last, &email, &verified); err != nil {
		h.fail(w, err)
		return
	}

	errs := validate.New(ctx)
	newFirst := requiredText(errs, input, "first_name", 255)
	newLast := requiredText(errs, input, "last_name", 255)
	newEmailValue, rawEmail := stringField(input, "email")
	switch rawEmail.(type) {
	case nil:
		errs.Add("email", "required", nil)
	case string:
		if !laravel.ValidEmail(newEmailValue) {
			errs.Add("email", "email", nil)
		}
		if utf8.RuneCountInString(newEmailValue) > 255 {
			errs.Add("email", "max.string", map[string]string{"max": "255"})
		}
		var taken bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE email = ? AND id != ?)`, newEmailValue, user).Scan(&taken); err != nil {
			h.fail(w, err)
			return
		}
		if taken {
			errs.Add("email", "unique", nil)
		}
	default:
		errs.Add("email", "email", nil)
	}
	propsRaw, hasProps := laravel.Field(input, "properties")
	props, _ := propsRaw.(phpstr.OrderedObject)
	if hasProps && propsRaw != nil {
		if _, isObject := propsRaw.(phpstr.OrderedObject); !isObject {
			if list, isList := propsRaw.([]any); isList {
				props = phpstr.OrderedObject{}
				for i, v := range list {
					props = append(props, phpstr.KeyValue{Key: strconv.Itoa(i), Value: v})
				}
			} else {
				errs.Add("properties", "array", nil)
			}
		}
	}
	values := map[string]any{}
	present := map[string]bool{}
	for _, p := range properties {
		value, ok := laravel.Field(props, p.key)
		if ok {
			values[p.key], present[p.key] = value, true
		}
		if err := errs.Rules("properties."+p.key, p.name, value, ok, propertyRules(p.required, p.validation)); errors.Is(err, validate.ErrUnsupportedRule) {
			reqctx.ToLaravel(w, r)
			return
		} else if err != nil {
			h.fail(w, err)
			return
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	trusted := h.settings.Strings(ctx, "trusted_proxies")
	now := time.Now().In(h.location).Truncate(time.Second)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()

	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	bridgeOld := map[string]any{}
	for _, change := range []struct {
		column string
		old    sql.NullString
		value  string
	}{{"first_name", first, newFirst}, {"last_name", last, newLast}, {"email", sql.NullString{String: email, Valid: true}, newEmailValue}} {
		if change.old.Valid && change.old.String == change.value {
			continue
		}
		var old any
		if change.old.Valid {
			old = change.old.String
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: change.column, Value: old})
		newValues = append(newValues, phpstr.KeyValue{Key: change.column, Value: change.value})
		bridgeOld[change.column] = old
	}
	var events []bridge.Event
	var notify []bridge.Notify
	if len(newValues) > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET first_name = ?, last_name = ?, email = ?, updated_at = ? WHERE id = ?`, newFirst, newLast, newEmailValue, now, user); err != nil {
			h.fail(w, err)
			return
		}
		query, args := audit.Row(r, trusted, h.location, audit.Entry{Event: "updated", AuditableType: userType, AuditableID: user, Old: oldValues, New: newValues})
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			h.fail(w, err)
			return
		}
		events = append(events, bridge.Event{Model: userType, ID: user, Event: "updated", Old: bridgeOld, UserID: &user})
	}
	if email != newEmailValue {
		if verified.Valid {
			old := verified.Time.In(h.location).Format("2006-01-02 15:04:05")
			if _, err := tx.ExecContext(ctx, `UPDATE users SET email_verified_at = NULL WHERE id = ?`, user); err != nil {
				h.fail(w, err)
				return
			}
			query, args := audit.Row(r, trusted, h.location, audit.Entry{
				Event: "updated", AuditableType: userType, AuditableID: user,
				Old: phpstr.OrderedObject{{Key: "email_verified_at", Value: old}},
				New: phpstr.OrderedObject{{Key: "email_verified_at", Value: nil}},
			})
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				h.fail(w, err)
				return
			}
			events = append(events, bridge.Event{Model: userType, ID: user, Event: "updated", Old: map[string]any{"email_verified_at": old}, UserID: &user})
		}
		notify = append(notify, h.VerificationNotice(r, user, newEmailValue))
	}

	if len(present) > 0 {
		existing := map[string]bool{}
		propRows, err := tx.QueryContext(ctx, "SELECT `key` FROM properties WHERE model_type = ? AND model_id = ?", userType, user)
		if err != nil {
			h.fail(w, err)
			return
		}
		for propRows.Next() {
			var key string
			if err := propRows.Scan(&key); err != nil {
				propRows.Close()
				h.fail(w, err)
				return
			}
			existing[key] = true
		}
		propRows.Close()
		for _, p := range properties {
			if !present[p.key] || (p.nonEditable && existing[p.key]) {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO properties (`key`, value, model_id, model_type, name, custom_property_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?) "+
					"ON DUPLICATE KEY UPDATE name = VALUES(name), value = VALUES(value), model_id = VALUES(model_id), model_type = VALUES(model_type), custom_property_id = VALUES(custom_property_id), updated_at = VALUES(updated_at)",
				p.key, values[p.key], user, userType, p.name, p.id, now, now); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}

	url, ip, agent, method := audit.Origin(r, trusted)
	h.events.Deliver(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}, bridge.Message{Events: events, Notify: notify})
	h.Account(w, r)
}

func (h *Handlers) VerificationNotice(r *http.Request, user int64, email string) bridge.Notify {
	notice := bridge.Notify{Method: "emailVerificationNotification", UserID: user}
	if h.links != nil {
		if link := h.links.Verification(r, user, email, time.Now()); link != "" {
			notice.Data = map[string]string{"url": link}
		}
	}
	return notice
}

func propertyRules(required bool, validation string) string {
	if required {
		return "required|" + validation
	}
	return "nullable|" + validation
}
