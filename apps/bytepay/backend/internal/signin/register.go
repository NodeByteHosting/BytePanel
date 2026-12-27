package signin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/account"
	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type registerProperty struct {
	id         int64
	key        string
	name       string
	required   bool
	validation string
}

func acceptedValue(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "yes" || v == "on" || v == "1" || v == "true"
	case json.Number:
		return v.String() == "1"
	}
	return false
}

func filled(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(v) != ""
	case []any:
		return len(v) > 0
	case phpstr.OrderedObject:
		return len(v) > 0
	}
	return true
}

func (h *Handlers) Register(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if settings.Truthy(h.settingValue(ctx, "registration_disabled")) {
		laravel.WriteError(w, http.StatusForbidden, "Registration is disabled.", "registration_disabled")
		return
	}
	var props []registerProperty
	rows, err := h.db.QueryContext(ctx, "SELECT id, `key`, name, required, validation FROM custom_properties WHERE model = 'App\\\\Models\\\\User' ORDER BY id")
	if err != nil {
		h.fail(w, err)
		return
	}
	for rows.Next() {
		var p registerProperty
		var rules sql.NullString
		if err := rows.Scan(&p.id, &p.key, &p.name, &p.required, &rules); err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		p.validation = strings.TrimSpace(rules.String)
		props = append(props, p)
	}
	rows.Close()
	input := laravel.BufferInput(r)

	errs := validate.New(ctx)
	text := func(key string) string {
		value, _ := laravel.Field(input, key)
		s, isString := value.(string)
		switch {
		case value == nil:
			errs.Add(key, "required", nil)
		case !isString:
			errs.Add(key, "string", nil)
		case utf8.RuneCountInString(s) > 255:
			errs.Add(key, "max.string", map[string]string{"max": "255"})
		}
		return s
	}
	first := text("first_name")
	last := text("last_name")
	emailValue, _ := laravel.Field(input, "email")
	email, emailIsString := emailValue.(string)
	switch {
	case emailValue == nil:
		errs.Add("email", "required", nil)
	case !emailIsString:
		errs.Add("email", "email", nil)
	default:
		if !laravel.ValidEmail(email) {
			errs.Add("email", "email", nil)
		}
		if utf8.RuneCountInString(email) > 255 {
			errs.Add("email", "max.string", map[string]string{"max": "255"})
		}
	}
	if emailIsString {
		var taken bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE email = ?)`, email).Scan(&taken); err != nil {
			h.fail(w, err)
			return
		}
		if taken {
			errs.Add("email", "unique", nil)
		}
	}
	password := account.ValidateNewPassword(errs, input)
	captcha := captchaField(errs, input)
	propsValue, hasProps := laravel.Field(input, "properties")
	submitted, _ := propsValue.(phpstr.OrderedObject)
	if hasProps && propsValue != nil {
		if _, isObject := propsValue.(phpstr.OrderedObject); !isObject {
			if list, isList := propsValue.([]any); isList {
				submitted = phpstr.OrderedObject{}
				for i, v := range list {
					submitted = append(submitted, phpstr.KeyValue{Key: itoa(i), Value: v})
				}
			} else {
				errs.Add("properties", "array", nil)
			}
		}
	} else if hasProps {
		errs.Add("properties", "array", nil)
	}
	if settings.Truthy(h.settingValue(ctx, "tos")) {
		if v, _ := laravel.Field(input, "tos"); !acceptedValue(v) {
			errs.Add("tos", "accepted", nil)
		}
	}
	values := phpstr.OrderedObject{}
	for _, p := range props {
		value, present := laravel.Field(submitted, p.key)
		rules := "nullable|" + p.validation
		if p.required {
			rules = "required|" + p.validation
		}
		if err := errs.Rules("properties."+p.key, p.name, value, present, rules); errors.Is(err, validate.ErrUnsupportedRule) {
			reqctx.ToLaravel(w, r)
			return
		} else if err != nil {
			h.fail(w, err)
			return
		}
		if present {
			values = append(values, phpstr.KeyValue{Key: p.key, Value: value})
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if !h.captchaPasses(w, r, captcha) {
		return
	}

	hash, err := laravel.HashPassword(password)
	if err != nil {
		h.fail(w, err)
		return
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO users (first_name, last_name, email, password, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`, first, last, email, hash, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	userID, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	trusted := h.settings.Strings(ctx, "trusted_proxies")
	query, args := audit.Row(r, trusted, h.location, audit.Entry{Event: "created", AuditableType: userMorph, AuditableID: userID, New: phpstr.OrderedObject{
		{Key: "first_name", Value: first}, {Key: "last_name", Value: last}, {Key: "email", Value: email}, {Key: "password", Value: hash}, {Key: "id", Value: userID},
	}})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	if filled(propsValue) {
		for _, kv := range values {
			var prop *registerProperty
			for i := range props {
				if props[i].key == kv.Key {
					prop = &props[i]
				}
			}
			if prop == nil {
				continue
			}
			value := kv.Value
			if n, isNumber := value.(json.Number); isNumber {
				value = n.String()
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO properties (`key`, value, model_id, model_type, name, custom_property_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?) "+
					"ON DUPLICATE KEY UPDATE name = VALUES(name), value = VALUES(value), model_id = VALUES(model_id), model_type = VALUES(model_type), custom_property_id = VALUES(custom_property_id), updated_at = VALUES(updated_at)",
				kv.Key, value, userID, userMorph, prop.name, prop.id, now, now); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.events.Fire(ctx, h.origin(r), bridge.Event{Model: userMorph, ID: userID, Event: "created"})
	h.issueSession(w, r, userID, false, http.StatusCreated)
}

func itoa(i int) string {
	const digits = "0123456789"
	if i == 0 {
		return "0"
	}
	var out []byte
	for i > 0 {
		out = append([]byte{digits[i%10]}, out...)
		i /= 10
	}
	return string(out)
}

func (h *Handlers) settingValue(ctx context.Context, key string) any {
	value, _ := h.settings.Get(ctx, key)
	return value
}
