package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type productServer struct {
	id        int64
	extension string
}

func (h *Handlers) findProductServer(ctx context.Context, id int64) (*productServer, error) {
	s := &productServer{id: id}
	err := h.db.QueryRowContext(ctx, "SELECT extension FROM extensions WHERE id = ? AND type = 'server' AND deleted_at IS NULL", id).Scan(&s.extension)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (h *Handlers) serverDefinitions(ctx context.Context, s *productServer, values map[string]any) ([]settingDef, error) {
	if h.lifecycle == nil {
		return nil, servers.ErrNoProductConfig
	}
	raw, err := h.lifecycle.ProductConfig(ctx, s.id, s.extension, values)
	if err != nil {
		return nil, err
	}
	var defs []settingDef
	if err := json.Unmarshal(raw, &defs); err != nil {
		return nil, err
	}
	out := defs[:0]
	for _, d := range defs {
		if d.Name != "" && d.Type != "" {
			out = append(out, d)
		}
	}
	return out, nil
}

func (h *Handlers) serverFields(ctx context.Context, s *productServer, values map[string]any) ([]any, error) {
	if s == nil {
		return []any{}, nil
	}
	defs, err := h.serverDefinitions(ctx, s, values)
	if errors.Is(err, servers.ErrNoProductConfig) {
		return nil, err
	}
	if err != nil {
		return []any{phpstr.OrderedObject{
			{Key: "name", Value: "__error"}, {Key: "type", Value: "error"},
			{Key: "label", Value: "The server settings could not be loaded."}, {Key: "description", Value: err.Error()},
		}}, nil
	}
	return h.presentSettingFields(ctx, defs, values)
}

func (h *Handlers) productSettings(ctx context.Context, product int64) (map[string]any, error) {
	values, err := h.settings.For(ctx, productMorph, product)
	if values == nil {
		values = map[string]any{}
	}
	return values, err
}

func mergeServerValues(stored map[string]any, submitted phpstr.OrderedObject) map[string]any {
	values := make(map[string]any, len(stored)+len(submitted))
	for k, v := range stored {
		values[k] = v
	}
	for _, kv := range submitted {
		values[kv.Key] = kv.Value
	}
	return values
}

func (h *Handlers) serverIDRule(w http.ResponseWriter, r *http.Request, errs *validate.Errors, f field, required bool) (*productServer, bool) {
	if isBlank(f.value) {
		if required {
			errs.Add("server_id", "required", nil)
		}
		return nil, true
	}
	id, ok := lgInteger(f.value)
	if !ok {
		errs.Add("server_id", "integer", nil)
		return nil, true
	}
	s, err := h.findProductServer(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	if s == nil {
		errs.Add("server_id", "exists", nil)
	}
	return s, true
}

func (h *Handlers) ProductSchema(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.viewAny") {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	server, ok := h.serverIDRule(w, r, errs, lookup(input, "server_id"), true)
	if !ok {
		return
	}
	var product int64
	if f := lookup(input, "product_id"); !isBlank(f.value) {
		id, valid := lgInteger(f.value)
		if !valid {
			errs.Add("product_id", "integer", nil)
		} else {
			exists, err := h.rowExists(r, "products", id)
			if err != nil {
				h.fail(w, err)
				return
			}
			if !exists {
				errs.Add("product_id", "exists", nil)
			}
			product = id
		}
	}
	submitted := phpstr.OrderedObject{}
	if f := lookup(input, "values"); f.present {
		if items, isArray := entries(f.value); isArray {
			submitted = items
		} else {
			errs.Add("values", "array", nil)
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	stored := map[string]any{}
	if product != 0 {
		var err error
		if stored, err = h.productSettings(ctx, product); err != nil {
			h.fail(w, err)
			return
		}
	}
	fields, err := h.serverFields(ctx, server, mergeServerValues(stored, submitted))
	if errors.Is(err, servers.ErrNoProductConfig) {
		reqctx.ToLaravel(w, r)
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{{Key: "fields", Value: fields}}}})
}

func (h *Handlers) productServerSettings(w http.ResponseWriter, r *http.Request, in *productInput, self int64) ([]settingDef, map[string]any, bool) {
	if in.server == nil {
		return nil, nil, true
	}
	ctx := r.Context()
	stored := map[string]any{}
	if self != 0 {
		var err error
		if stored, err = h.productSettings(ctx, self); err != nil {
			h.fail(w, err)
			return nil, nil, false
		}
	}
	values := mergeServerValues(stored, in.settings)
	defs, err := h.serverDefinitions(ctx, in.server, values)
	if errors.Is(err, servers.ErrNoProductConfig) {
		reqctx.ToLaravel(w, r)
		return nil, nil, false
	}
	if err != nil {
		single := validate.New(ctx)
		single.AddMessage("server_id", "server_id", "The server settings could not be loaded: "+err.Error())
		single.Write(w)
		return nil, nil, false
	}
	errs := validate.New(ctx)
	if err := h.validateSettingFields(ctx, errs, defs, values, stored); errors.Is(err, errUnsupportedSettingRule) {
		reqctx.ToLaravel(w, r)
		return nil, nil, false
	} else if err != nil {
		h.fail(w, err)
		return nil, nil, false
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, nil, false
	}
	return defs, values, true
}
