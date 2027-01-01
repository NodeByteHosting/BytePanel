package admin

import (
	"database/sql"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	customPropertyMorph = `App\Models\CustomProperty`
	userModel           = `App\Models\User`
)

var (
	propertyKey   = regexp.MustCompile(`^[a-z0-9_]+\n?$`)
	propertyTypes = []string{"string", "text", "number", "select", "checkbox", "radio", "date"}
)

var customPropertyColumns = []string{"name", "description", "key", "type", "model", "validation", "allowed_values", "non_editable", "required", "show_on_invoice"}

func (h *Handlers) readCustomProperty(w http.ResponseWriter, r *http.Request, ignore int64) (phpstr.OrderedObject, bool) {
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	name := requiredString(errs, input, "name", 255)
	key := requiredString(errs, input, "key", 255)
	if s, ok := key.value.(string); ok {
		if !propertyKey.MatchString(s) {
			errs.Add("key", "regex", nil)
		}
		var taken bool
		if err := h.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM custom_properties WHERE `key` = ? AND id != ?)", s, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return nil, false
		}
		if taken {
			errs.Add("key", "unique", nil)
		}
	}
	requiredIn(errs, input, "model", []string{"user"})
	kind := requiredIn(errs, input, "type", propertyTypes)
	description := nullableString(errs, input, "description", 255)

	var choices []string
	allowed := lookup(input, "allowed_values")
	if allowed.present {
		var items []any
		switch v := allowed.value.(type) {
		case []any:
			items = v
		case phpstr.OrderedObject:
			for _, kv := range v {
				items = append(items, kv.Value)
			}
			if len(v) > 0 {
				reqctx.ToLaravel(w, r)
				return nil, false
			}
		default:
			errs.Add("allowed_values", "array", nil)
		}
		if len(items) > 100 {
			errs.Add("allowed_values", "max.array", map[string]string{"max": "100"})
		}
		for _, item := range items {
			s, ok := item.(string)
			if !ok {
				reqctx.ToLaravel(w, r)
				return nil, false
			}
			choices = append(choices, s)
		}
		for i, s := range choices {
			name := "allowed_values." + strconv.Itoa(i)
			if utf8.RuneCountInString(s) > 255 {
				errs.AddWildcard(name, "max.string", map[string]string{"max": "255"})
			}
			count := 0
			for _, other := range choices {
				if other == s {
					count++
				}
			}
			if count > 1 {
				errs.AddWildcard(name, "distinct", nil)
			}
		}
	}
	validation := nullableString(errs, input, "validation", 255)
	flags := map[string]bool{}
	for _, flag := range []string{"non_editable", "required", "show_on_invoice"} {
		value := booleanField(errs, input, flag, false)
		flags[flag], _ = laravelBool(value)
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}
	if rules := validation.text(); rules != "" {
		if err := validate.New(r.Context()).Rules("value", "value", "", true, rules); err != nil {
			reqctx.ToLaravel(w, r)
			return nil, false
		}
	}

	var stored any
	if t := kind.text(); t == "select" || t == "radio" {
		if len(choices) == 0 {
			laravel.WriteValidation(w, "allowed_values", "Add at least one choice.")
			return nil, false
		}
		list := make([]any, len(choices))
		for i, c := range choices {
			list[i] = c
		}
		stored = phpstr.JSONEncode(list)
	}
	return phpstr.OrderedObject{
		{Key: "name", Value: name.text()},
		{Key: "key", Value: key.text()},
		{Key: "model", Value: userModel},
		{Key: "type", Value: kind.text()},
		{Key: "description", Value: description.value},
		{Key: "allowed_values", Value: stored},
		{Key: "validation", Value: validation.value},
		{Key: "non_editable", Value: flags["non_editable"]},
		{Key: "required", Value: flags["required"]},
		{Key: "show_on_invoice", Value: flags["show_on_invoice"]},
	}, true
}

func (h *Handlers) loadCustomProperty(r *http.Request, id int64) (map[string]any, error) {
	var name, key, kind, model string
	var description, validation, allowed sql.NullString
	var nonEditable, required, showOnInvoice int64
	err := h.db.QueryRowContext(r.Context(), "SELECT name, description, `key`, type, model, validation, allowed_values, non_editable, required, show_on_invoice FROM custom_properties WHERE id = ?", id).
		Scan(&name, &description, &key, &kind, &model, &validation, &allowed, &nonEditable, &required, &showOnInvoice)
	if err != nil {
		return nil, err
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	return map[string]any{
		"name": name, "description": str(description), "key": key, "type": kind, "model": model, "validation": str(validation),
		"allowed_values": str(allowed), "non_editable": nonEditable, "required": required, "show_on_invoice": showOnInvoice,
	}, nil
}

func presentCustomProperty(id int64, attrs map[string]any) map[string]any {
	allowed := []any{}
	if s, ok := attrs["allowed_values"].(string); ok {
		if decoded, ok := phpstr.DecodeJSON(s); ok {
			switch v := decoded.(type) {
			case []any:
				allowed = v
			case phpstr.OrderedObject:
				for _, kv := range v {
					allowed = append(allowed, kv.Value)
				}
			}
		}
	}
	truthy := func(v any) bool {
		switch b := v.(type) {
		case bool:
			return b
		case int64:
			return b != 0
		}
		return false
	}
	return map[string]any{
		"id": id, "name": attrs["name"], "key": attrs["key"], "model": "user", "type": attrs["type"], "description": attrs["description"],
		"allowed_values": allowed, "validation": attrs["validation"], "non_editable": truthy(attrs["non_editable"]),
		"required": truthy(attrs["required"]), "show_on_invoice": truthy(attrs["show_on_invoice"]), "values_count": 0,
	}
}

func sameJSONArray(next, original any) bool {
	a, aok := next.(string)
	b, bok := original.(string)
	if !aok || !bok {
		return false
	}
	da, ok1 := phpstr.DecodeJSON(a)
	db, ok2 := phpstr.DecodeJSON(b)
	return ok1 && ok2 && phpstr.JSONEncode(da) == phpstr.JSONEncode(db)
}

func (h *Handlers) StoreCustomProperty(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.custom_properties.create") {
		return
	}
	values, ok := h.readCustomProperty(w, r, 0)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	columns := make([]string, len(values))
	args := make([]any, len(values))
	for i, kv := range values {
		columns[i], args[i] = kv.Key, kv.Value
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO custom_properties ("+joinColumns(columns)+") VALUES ("+placeholders(len(columns))+")", args...)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	query, auditArgs := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "created", AuditableType: customPropertyMorph, AuditableID: id,
		New: append(slices.Clone(values), phpstr.KeyValue{Key: "id", Value: id}),
	})
	if _, err := tx.ExecContext(ctx, query, auditArgs...); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	attrs := map[string]any{}
	for _, kv := range values {
		attrs[kv.Key] = kv.Value
	}
	laravel.WriteJSON(w, http.StatusCreated, map[string]any{"data": presentCustomProperty(id, attrs)})
}

func (h *Handlers) UpdateCustomProperty(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.custom_properties.update") {
		return
	}
	id, ok := h.findID(w, r, "property", "custom_properties", customPropertyMorph)
	if !ok {
		return
	}
	values, ok := h.readCustomProperty(w, r, id)
	if !ok {
		return
	}
	ctx := r.Context()
	attrs, err := h.loadCustomProperty(r, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	next := map[string]any{}
	for _, kv := range values {
		next[kv.Key] = kv.Value
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	var sets []string
	var args []any
	for _, column := range customPropertyColumns {
		value, original := next[column], attrs[column]
		attrs[column] = value
		same := value == original
		if column == "allowed_values" && !same {
			same = sameJSONArray(value, original)
		} else if !same {
			same = sameRaw(value, original)
		}
		if same {
			continue
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: original})
		newValues = append(newValues, phpstr.KeyValue{Key: column, Value: value})
		sets = append(sets, "`"+column+"` = ?")
		args = append(args, value)
	}
	if len(sets) > 0 {
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, "UPDATE custom_properties SET "+joinColumns(sets)+" WHERE id = ?", append(args, id)...); err != nil {
			h.fail(w, err)
			return
		}
		query, auditArgs := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
			Event: "updated", AuditableType: customPropertyMorph, AuditableID: id, Old: oldValues, New: newValues,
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
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": presentCustomProperty(id, attrs)})
}

func (h *Handlers) DestroyCustomProperty(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.custom_properties.delete") {
		return
	}
	id, ok := h.findID(w, r, "property", "custom_properties", customPropertyMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	attrs, err := h.loadCustomProperty(r, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	old := phpstr.OrderedObject{{Key: "id", Value: id}}
	for _, column := range customPropertyColumns {
		old = append(old, phpstr.KeyValue{Key: column, Value: attrs[column]})
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM properties WHERE custom_property_id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM custom_properties WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	query, auditArgs := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "deleted", AuditableType: customPropertyMorph, AuditableID: id, Old: old,
	})
	if _, err := tx.ExecContext(ctx, query, auditArgs...); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}
