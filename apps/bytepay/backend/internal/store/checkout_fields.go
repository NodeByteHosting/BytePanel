package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) WithServers(c *servers.Checkout) *Handlers {
	h.servers = c
	return h
}

func (h *Handlers) checkoutFields(ctx context.Context, product int64, server sql.NullInt64, values phpstr.OrderedObject) ([]servers.Field, bool, error) {
	if !server.Valid || server.Int64 == 0 {
		return nil, true, nil
	}
	var extension string
	err := h.db.QueryRowContext(ctx, `SELECT extension FROM extensions WHERE id = ? AND type = 'server' AND deleted_at IS NULL`, server.Int64).Scan(&extension)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	if h.servers == nil {
		return nil, false, nil
	}
	plain := map[string]any{}
	for _, kv := range values {
		plain[kv.Key] = phpJSONValue(kv.Value)
	}
	return h.servers.Fields(ctx, extension, server.Int64, product, plain)
}

func fieldLabel(f servers.Field) string {
	if s, ok := f.Label.(string); ok {
		return s
	}
	return f.Name
}

func blank(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return len([]rune(t)) == 0 || isWhitespace(t)
	case []any:
		return len(t) == 0
	case phpstr.OrderedObject:
		return len(t) == 0
	}
	return false
}

func isWhitespace(s string) bool {
	for _, r := range s {
		if r != ' ' && r != '\t' && r != '\n' && r != '\r' && r != '\v' && r != '\f' {
			return false
		}
	}
	return true
}

func validateCheckoutFields(errs *validate.Errors, fields []servers.Field, values phpstr.OrderedObject) bool {
	for _, f := range fields {
		key := "checkout_config." + f.Name
		name := fieldLabel(f)
		value, present := laravel.Field(values, f.Name)
		if f.Required && blank(value) {
			errs.AddNamed(key, name, "required", nil)
			continue
		}
		if !present {
			continue
		}
		switch f.Type {
		case "text", "number":
			if _, ok := value.(string); !ok {
				errs.AddNamed(key, name, "string", nil)
			}
		case "select", "radio":
			s, ok := scalarString(value)
			allowed := false
			for _, o := range f.Options {
				disabled := false
				for _, d := range f.Disabled {
					disabled = disabled || d == o.Value
				}
				allowed = allowed || (ok && !disabled && s == o.Value)
			}
			if !allowed {
				errs.AddNamed(key, name, "in", nil)
			}
		case "checkbox":
			if value != nil {
				switch v := value.(type) {
				case bool:
				case string:
					if v != "0" && v != "1" {
						errs.AddNamed(key, name, "boolean", nil)
					}
				case json.Number:
					if v.String() != "0" && v.String() != "1" {
						errs.AddNamed(key, name, "boolean", nil)
					}
				default:
					errs.AddNamed(key, name, "boolean", nil)
				}
			}
		}
		if f.Pattern != nil {
			var subject string
			matchable := false
			switch v := value.(type) {
			case string:
				subject, matchable = v, true
			case json.Number:
				subject, matchable = v.String(), true
			}
			if !matchable || !f.Pattern.MatchString(subject) {
				errs.AddNamed(key, name, "regex", nil)
			}
		}
		if f.Domain {
			if s, ok := value.(string); !ok || !servers.ValidDomain(s) {
				if ok || value != nil {
					errs.AddMessage(key, name, "The :attribute is not a valid domain.")
				}
			}
		}
	}
	return true
}

func snapshotCheckout(fields []servers.Field, values phpstr.OrderedObject) string {
	if len(fields) == 0 {
		return "[]"
	}
	out := phpstr.OrderedObject{}
	for _, f := range fields {
		value, _ := laravel.Field(values, f.Name)
		out = append(out, phpstr.KeyValue{Key: f.Name, Value: phpJSONValue(value)})
	}
	return phpstr.JSONEncode(out)
}

func defaultCheckout(fields []servers.Field, values phpstr.OrderedObject) laravel.Object {
	out := laravel.Object{}
	for _, f := range fields {
		value, _ := laravel.Field(values, f.Name)
		if value == nil {
			value = f.Default
		}
		if value == nil && (f.Type == "select" || f.Type == "radio") && len(f.Options) > 0 {
			value = f.Options[0].Raw
		}
		out = append(out, laravel.Pair{Key: f.Name, Value: phpJSONValue(value)})
	}
	return out
}

func presentFields(fields []servers.Field) []any {
	out := []any{}
	for _, f := range fields {
		kind := f.Type
		if kind == "" {
			kind = "text"
		}
		var label any = f.Name
		if f.Label != nil {
			label = f.Label
		}
		var options any
		if f.HasOptions {
			list := []any{}
			for _, o := range f.Options {
				var hint any
				if h, ok := f.Hints[o.Value]; ok {
					hint = h
				}
				disabled := false
				for _, d := range f.Disabled {
					disabled = disabled || d == o.Value
				}
				list = append(list, laravel.Object{{Key: "value", Value: o.Value}, {Key: "label", Value: o.Label}, {Key: "hint", Value: hint}, {Key: "disabled", Value: disabled}})
			}
			options = list
		}
		out = append(out, laravel.Object{
			{Key: "name", Value: f.Name}, {Key: "label", Value: label}, {Key: "type", Value: kind}, {Key: "description", Value: f.Description},
			{Key: "required", Value: f.Required}, {Key: "live", Value: f.Live}, {Key: "options", Value: options},
		})
	}
	return out
}
