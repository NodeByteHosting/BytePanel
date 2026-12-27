package admin

import (
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const configOptionMorph = `App\Models\ConfigOption`

var (
	optionTypes       = []string{"text", "number", "select", "radio", "checkbox", "slider"}
	optionWithChoices = []string{"select", "radio", "checkbox", "slider"}
)

type childInput struct {
	path  string
	id    any
	name  any
	env   any
	plans []*planInput
	raw   phpstr.OrderedObject
}

type optionInput struct {
	values    map[string]any
	sortGiven bool
	products  []int64
	children  []*childInput
}

func (h *Handlers) readConfigOption(w http.ResponseWriter, r *http.Request) (in *optionInput, ok bool) {
	defer func() {
		if rec := recover(); rec != nil {
			if _, isUnsupported := rec.(unsupported); !isUnsupported {
				panic(rec)
			}
			reqctx.ToLaravel(w, r)
			in, ok = nil, false
		}
	}()
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	name := requiredString(errs, input, "name", 255)
	description := nullableString(errs, input, "description", 255)
	env := nullableString(errs, input, "env_variable", 255)
	kind := requiredIn(errs, input, "type", optionTypes)
	hidden := booleanField(errs, input, "hidden", false)
	upgradable := booleanField(errs, input, "upgradable", false)
	sort, sortOK := nullableInteger(errs, input, "sort", 0, 65535)
	if !sortOK {
		panic(unsupported{})
	}

	var products []int64
	if f := lookup(input, "product_ids"); f.present {
		items, isList := objectItems(f.value)
		if !isList {
			errs.Add("product_ids", "array", nil)
		}
		for _, item := range items {
			path := "product_ids." + item.Key
			id, valid := integerValue(item.Value)
			if !valid {
				switch item.Value.(type) {
				case nil, string:
				default:
					panic(unsupported{})
				}
				errs.AddWildcard(path, "integer", nil)
			}
			exists := false
			if valid {
				var err error
				if exists, err = h.rowExists(r, "products", id); err != nil {
					h.fail(w, err)
					return nil, false
				}
			}
			if !exists {
				errs.AddWildcard(path, "exists", nil)
				continue
			}
			if !slices.Contains(products, id) {
				products = append(products, id)
			}
		}
	}

	var children []*childInput
	if f := lookup(input, "children"); f.present {
		items, isList := objectItems(f.value)
		if !isList {
			errs.Add("children", "array", nil)
		}
		for _, item := range items {
			obj := asObject(item.Value)
			c := &childInput{path: "children." + item.Key, raw: obj, id: field2(obj, "id"), name: field2(obj, "name"), env: field2(obj, "env_variable")}
			c.plans = collectPlans(c.path+".plans", field2(obj, "plans"))
			children = append(children, c)
		}
	}
	for _, c := range children {
		checkInteger(errs, c.path+".id", c.id, noLimit, noLimit)
	}
	for _, c := range children {
		checkString(errs, c.path+".name", c.name, true, 255)
	}
	for _, c := range children {
		checkString(errs, c.path+".env_variable", c.env, true, 255)
	}
	for _, c := range children {
		value, _ := laravel.Field(c.raw, "plans")
		items, isList := objectItems(value)
		switch {
		case value == nil || (isList && len(items) == 0):
			errs.AddWildcard(c.path+".plans", "required", nil)
		case !isList:
			errs.AddWildcard(c.path+".plans", "array", nil)
		}
	}
	var allPlans []*planInput
	for _, c := range children {
		allPlans = append(allPlans, c.plans...)
	}
	if err := h.validatePlans(ctx, errs, allPlans); err != nil {
		h.fail(w, err)
		return nil, false
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}

	t := kind.text()
	withChoices := slices.Contains(optionWithChoices, t)
	if withChoices && len(children) == 0 {
		laravel.WriteValidation(w, "children", "Add at least one choice.")
		return nil, false
	}
	if t == "checkbox" && len(children) > 1 {
		laravel.WriteValidation(w, "children", "A checkbox has exactly one choice: what ticking it costs.")
		return nil, false
	}
	if !withChoices {
		children = nil
	}
	for i, c := range children {
		if !assertPlanPrices(w, c.plans, "children."+strconv.Itoa(i)+".plans") {
			return nil, false
		}
	}
	hiddenValue, _ := laravelBool(hidden)
	upgradableValue, _ := laravelBool(upgradable)
	return &optionInput{
		values: map[string]any{
			"name": name.text(), "description": description.value, "env_variable": env.value, "type": t,
			"hidden": hiddenValue, "upgradable": upgradableValue, "sort": phpValue(sort.value),
		},
		sortGiven: sort.value != nil,
		products:  products,
		children:  children,
	}, true
}

type storedOption struct {
	id                     int64
	name                   string
	kind, description, env sql.NullString
	sort, parent           sql.NullInt64
	hidden, upgradable     sql.NullInt64
}

func (o storedOption) attrs() map[string]any {
	return map[string]any{
		"name": o.name, "description": nullStringAny(o.description), "env_variable": nullStringAny(o.env), "type": nullStringAny(o.kind),
		"sort": nullInt(o.sort), "hidden": nullInt(o.hidden), "upgradable": nullInt(o.upgradable), "parent_id": nullInt(o.parent),
	}
}

var optionColumns = []string{"name", "description", "env_variable", "type", "sort", "hidden", "upgradable", "parent_id"}

func (c *catalogTx) loadOptions(where string, args ...any) ([]storedOption, error) {
	rows, err := c.tx.QueryContext(c.r.Context(), `SELECT id, name, type, description, env_variable, sort, parent_id, hidden, upgradable FROM config_options WHERE `+where+` ORDER BY sort, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storedOption
	for rows.Next() {
		var o storedOption
		if err := rows.Scan(&o.id, &o.name, &o.kind, &o.description, &o.env, &o.sort, &o.parent, &o.hidden, &o.upgradable); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (c *catalogTx) saveOption(existing *storedOption, values map[string]any, order []string) (int64, error) {
	ctx := c.r.Context()
	now := nowIn(c.h.location)
	if existing == nil {
		columns := append(slices.Clone(order), "updated_at", "created_at")
		args := make([]any, 0, len(columns))
		newValues := phpstr.OrderedObject{}
		for _, column := range order {
			args = append(args, values[column])
			newValues = append(newValues, phpstr.KeyValue{Key: column, Value: values[column]})
		}
		args = append(args, now, now)
		res, err := c.tx.ExecContext(ctx, "INSERT INTO config_options ("+joinColumns(columns)+") VALUES ("+placeholders(len(columns))+")", args...)
		if err != nil {
			return 0, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return 0, err
		}
		return id, c.audit(audit.Entry{Event: "created", AuditableType: configOptionMorph, AuditableID: id, New: append(newValues, phpstr.KeyValue{Key: "id", Value: id})})
	}
	current := existing.attrs()
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	var sets []string
	var args []any
	for _, column := range optionColumns {
		value, given := values[column]
		if !given || sameRaw(value, current[column]) {
			continue
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: current[column]})
		newValues = append(newValues, phpstr.KeyValue{Key: column, Value: value})
		sets = append(sets, "`"+column+"` = ?")
		args = append(args, value)
	}
	if len(sets) == 0 {
		return existing.id, nil
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, now, existing.id)
	if _, err := c.tx.ExecContext(ctx, "UPDATE config_options SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
		return 0, err
	}
	return existing.id, c.audit(audit.Entry{Event: "updated", AuditableType: configOptionMorph, AuditableID: existing.id, Old: oldValues, New: newValues})
}

func (c *catalogTx) deleteOption(o storedOption) error {
	ctx := c.r.Context()
	if err := c.deleteOwnerPlans(ctx, configOptionMorph, o.id); err != nil {
		return err
	}
	if _, err := c.tx.ExecContext(ctx, `DELETE FROM config_options WHERE id = ?`, o.id); err != nil {
		return err
	}
	old := phpstr.OrderedObject{{Key: "id", Value: o.id}}
	attrs := o.attrs()
	for _, column := range optionColumns {
		old = append(old, phpstr.KeyValue{Key: column, Value: attrs[column]})
	}
	return c.audit(audit.Entry{Event: "deleted", AuditableType: configOptionMorph, AuditableID: o.id, Old: old})
}

func (c *catalogTx) syncOptionProducts(id int64, products []int64) error {
	ctx := c.r.Context()
	rows, err := c.tx.QueryContext(ctx, `SELECT product_id FROM config_option_products WHERE config_option_id = ?`, id)
	if err != nil {
		return err
	}
	var current []int64
	for rows.Next() {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			rows.Close()
			return err
		}
		current = append(current, pid)
	}
	rows.Close()
	for _, pid := range current {
		if !slices.Contains(products, pid) {
			if _, err := c.tx.ExecContext(ctx, `DELETE FROM config_option_products WHERE config_option_id = ? AND product_id = ?`, id, pid); err != nil {
				return err
			}
		}
	}
	for _, pid := range products {
		if !slices.Contains(current, pid) {
			if _, err := c.tx.ExecContext(ctx, `INSERT INTO config_option_products (config_option_id, product_id) VALUES (?, ?)`, id, pid); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *Handlers) saveConfigOption(w http.ResponseWriter, r *http.Request, existing *storedOption) (int64, bool) {
	in, ok := h.readConfigOption(w, r)
	if !ok {
		return 0, false
	}
	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return 0, false
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}

	existingChildren := map[int64]storedOption{}
	var childOrder []int64
	if existing != nil {
		kids, err := c.loadOptions(`parent_id = ?`, existing.id)
		if err != nil {
			h.fail(w, err)
			return 0, false
		}
		for _, k := range kids {
			existingChildren[k.id] = k
			childOrder = append(childOrder, k.id)
		}
	}
	var kept []int64
	for _, child := range in.children {
		if id, ok := integerValue(child.id); ok && id != 0 {
			if _, found := existingChildren[id]; !found {
				laravel.WriteValidation(w, "children", "A choice does not belong to this option.")
				return 0, false
			}
			kept = append(kept, id)
		}
	}
	var removed []int64
	for _, id := range childOrder {
		if !slices.Contains(kept, id) {
			removed = append(removed, id)
		}
	}
	if len(removed) > 0 {
		args := make([]any, len(removed))
		for i, id := range removed {
			args[i] = id
		}
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM service_configs WHERE config_value_id IN (`+placeholders(len(args))+`))`, args...).Scan(&used); err != nil {
			h.fail(w, err)
			return 0, false
		}
		if used {
			laravel.WriteValidation(w, "children", "Choices that services use cannot be removed.")
			return 0, false
		}
	}

	values := in.values
	if !in.sortGiven {
		values["sort"] = int64(0)
		if existing != nil && existing.sort.Valid {
			values["sort"] = existing.sort.Int64
		}
	}
	id, err := c.saveOption(existing, values, []string{"name", "description", "env_variable", "type", "hidden", "upgradable", "sort"})
	if err != nil {
		h.fail(w, err)
		return 0, false
	}
	if err := c.syncOptionProducts(id, in.products); err != nil {
		h.fail(w, err)
		return 0, false
	}
	for _, rid := range removed {
		if err := c.deleteOption(existingChildren[rid]); err != nil {
			h.fail(w, err)
			return 0, false
		}
	}
	for sort, child := range in.children {
		var current *storedOption
		if cid, ok := integerValue(child.id); ok && cid != 0 {
			k := existingChildren[cid]
			current = &k
		}
		childValues := map[string]any{"name": child.name, "env_variable": child.env, "type": values["type"], "sort": int64(sort), "parent_id": id}
		childID, err := c.saveOption(current, childValues, []string{"name", "env_variable", "type", "sort", "parent_id"})
		if err != nil {
			h.fail(w, err)
			return 0, false
		}
		plans := map[int64]*storedPlan{}
		var order []int64
		if current != nil {
			if plans, order, err = h.loadPlans(ctx, tx, configOptionMorph, childID); err != nil {
				h.fail(w, err)
				return 0, false
			}
		}
		removedPlans, ok := h.removedPlans(ctx, w, plans, order, child.plans, "children."+strconv.Itoa(sort)+".plans")
		if !ok {
			return 0, false
		}
		if err := c.syncPlans(ctx, configOptionMorph, childID, plans, child.plans, removedPlans); err != nil {
			h.fail(w, err)
			return 0, false
		}
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return 0, false
	}
	return id, true
}

func (h *Handlers) rootOption(w http.ResponseWriter, r *http.Request) (*storedOption, bool) {
	raw := r.PathValue("option")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+configOptionMorph+"] "+raw, "")
		return nil, false
	}
	var o storedOption
	err = h.db.QueryRowContext(r.Context(), `SELECT id, name, type, description, env_variable, sort, parent_id, hidden, upgradable FROM config_options WHERE parent_id IS NULL AND id = ?`, id).
		Scan(&o.id, &o.name, &o.kind, &o.description, &o.env, &o.sort, &o.parent, &o.hidden, &o.upgradable)
	if err == sql.ErrNoRows {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+configOptionMorph+"] "+strconv.FormatInt(id, 10), "")
		return nil, false
	}
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	return &o, true
}

func (h *Handlers) StoreConfigOption(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.config_options.create") {
		return
	}
	id, ok := h.saveConfigOption(w, r, nil)
	if !ok {
		return
	}
	h.writeConfigOption(w, r, id, http.StatusCreated)
}

func (h *Handlers) UpdateConfigOption(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.config_options.update") {
		return
	}
	existing, ok := h.rootOption(w, r)
	if !ok {
		return
	}
	id, ok := h.saveConfigOption(w, r, existing)
	if !ok {
		return
	}
	h.writeConfigOption(w, r, id, http.StatusOK)
}

func (h *Handlers) DestroyConfigOption(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.config_options.delete") {
		return
	}
	o, ok := h.rootOption(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var used bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM service_configs WHERE config_option_id = ?)`, o.id).Scan(&used); err != nil {
		h.fail(w, err)
		return
	}
	if used {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Services use this option. Hide it instead of deleting it.", "")
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}
	kids, err := c.loadOptions(`parent_id = ?`, o.id)
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, k := range kids {
		if err := c.deleteOption(k); err != nil {
			h.fail(w, err)
			return
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM config_option_products WHERE config_option_id = ?`, o.id); err != nil {
		h.fail(w, err)
		return
	}
	if err := c.deleteOption(*o); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}
