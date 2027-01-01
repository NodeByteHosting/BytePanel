package admin

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const productMorph = `App\Models\Product`

type productInput struct {
	values   map[string]any
	plans    []*planInput
	upgrades []int64
	server   *productServer
	settings phpstr.OrderedObject
}

func (h *Handlers) readProduct(w http.ResponseWriter, r *http.Request, self int64) (in *productInput, ok bool) {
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
	slug, okSlug := h.uniqueSlug(w, r, errs, input, "products", self)
	if !okSlug {
		return nil, false
	}
	category := lookup(input, "category_id")
	if category.value == nil {
		errs.Add("category_id", "required", nil)
	} else {
		checkInteger(errs, "category_id", category.value, noLimit, noLimit)
		if !h.existingID(w, r, errs, category, "category_id", "categories") {
			return nil, false
		}
	}
	description := nullableString(errs, input, "description", 65535)
	stock := lookup(input, "stock")
	checkInteger(errs, "stock", stock.value, 0, noLimit)
	limit := lookup(input, "per_user_limit")
	checkInteger(errs, "per_user_limit", limit.value, 1, noLimit)
	quantity := requiredIn(errs, input, "allow_quantity", []string{"disabled", "separated", "combined"})
	template := nullableString(errs, input, "email_template", 65535)
	hidden := booleanField(errs, input, "hidden", false)

	plansValue := lookup(input, "plans")
	items, isList := objectItems(plansValue.value)
	switch {
	case plansValue.value == nil || (isList && len(items) == 0):
		errs.Add("plans", "required", nil)
	case !isList:
		errs.Add("plans", "array", nil)
	}
	plans := collectPlans("plans", plansValue.value)
	if err := h.validatePlans(ctx, errs, plans); err != nil {
		h.fail(w, err)
		return nil, false
	}

	var upgrades []int64
	if f := lookup(input, "upgrade_ids"); f.present {
		list, isArray := objectItems(f.value)
		if !isArray {
			errs.Add("upgrade_ids", "array", nil)
		}
		for _, item := range list {
			path := "upgrade_ids." + item.Key
			checkInteger(errs, path, item.Value, noLimit, noLimit)
			id, valid := integerValue(item.Value)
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
			}
			if valid && self != 0 && id == self {
				errs.AddWildcard(path, "not_in", nil)
			}
			if valid && exists && !slices.Contains(upgrades, id) {
				upgrades = append(upgrades, id)
			}
		}
	}
	server, okServer := h.serverIDRule(w, r, errs, lookup(input, "server_id"), false)
	if !okServer {
		return nil, false
	}
	var submitted phpstr.OrderedObject
	if f := lookup(input, "settings"); f.present {
		if items, isArray := entries(f.value); isArray {
			submitted = items
		} else {
			errs.Add("settings", "array", nil)
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}
	if !assertPlanPrices(w, plans, "plans") {
		return nil, false
	}
	hiddenValue, _ := laravelBool(hidden)
	return &productInput{
		values: map[string]any{
			"name": name.text(), "slug": slug.text(), "category_id": phpValue(category.value), "description": description.value,
			"stock": phpValue(stock.value), "per_user_limit": phpValue(limit.value), "allow_quantity": quantity.text(),
			"email_template": template.value, "hidden": hiddenValue, "server_id": serverValue(server),
		},
		plans:    plans,
		upgrades: upgrades,
		server:   server,
		settings: submitted,
	}, true
}

var productAudited = []string{"category_id", "name", "description"}

func (c *catalogTx) syncUpgrades(id int64, upgrades []int64) error {
	ctx := c.r.Context()
	rows, err := c.tx.QueryContext(ctx, `SELECT upgrade_id FROM product_upgrades WHERE product_id = ?`, id)
	if err != nil {
		return err
	}
	var current []int64
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return err
		}
		current = append(current, uid)
	}
	rows.Close()
	for _, uid := range current {
		if !slices.Contains(upgrades, uid) {
			if _, err := c.tx.ExecContext(ctx, `DELETE FROM product_upgrades WHERE product_id = ? AND upgrade_id = ?`, id, uid); err != nil {
				return err
			}
		}
	}
	for _, uid := range upgrades {
		if !slices.Contains(current, uid) {
			if _, err := c.tx.ExecContext(ctx, `INSERT INTO product_upgrades (product_id, upgrade_id) VALUES (?, ?)`, id, uid); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *Handlers) saveProduct(w http.ResponseWriter, r *http.Request, self int64) (int64, bool) {
	in, ok := h.readProduct(w, r, self)
	if !ok {
		return 0, false
	}
	ctx := r.Context()
	plans := map[int64]*storedPlan{}
	var order []int64
	if self != 0 {
		var err error
		if plans, order, err = h.loadPlans(ctx, h.db, productMorph, self); err != nil {
			h.fail(w, err)
			return 0, false
		}
	}
	removed, ok := h.removedPlans(ctx, w, plans, order, in.plans, "plans")
	if !ok {
		return 0, false
	}
	defs, serverValues, ok := h.productServerSettings(w, r, in, self)
	if !ok {
		return 0, false
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return 0, false
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}
	now := nowIn(h.location)
	fillOrder := []string{"name", "slug", "category_id", "description", "stock", "per_user_limit", "allow_quantity", "email_template", "hidden", "server_id"}
	id := self
	if self == 0 {
		columns := append(slices.Clone(fillOrder), "updated_at", "created_at")
		args := make([]any, 0, len(columns))
		for _, column := range fillOrder {
			args = append(args, in.values[column])
		}
		args = append(args, now, now)
		res, err := tx.ExecContext(ctx, "INSERT INTO products ("+joinColumns(columns)+") VALUES ("+placeholders(len(columns))+")", args...)
		if err != nil {
			h.fail(w, err)
			return 0, false
		}
		if id, err = res.LastInsertId(); err != nil {
			h.fail(w, err)
			return 0, false
		}
		if err := c.audit(audit.Entry{Event: "created", AuditableType: productMorph, AuditableID: id, New: phpstr.OrderedObject{
			{Key: "name", Value: in.values["name"]}, {Key: "category_id", Value: in.values["category_id"]}, {Key: "description", Value: in.values["description"]},
		}}); err != nil {
			h.fail(w, err)
			return 0, false
		}
	} else {
		var name, quantity string
		var slug, description, template sql.NullString
		var category, stock, limit, server, hidden sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT name, slug, category_id, description, stock, per_user_limit, allow_quantity, email_template, hidden, server_id FROM products WHERE id = ?`, id).
			Scan(&name, &slug, &category, &description, &stock, &limit, &quantity, &template, &hidden, &server); err != nil {
			h.fail(w, err)
			return 0, false
		}
		current := map[string]any{
			"name": name, "slug": nullStringAny(slug), "category_id": nullInt(category), "description": nullStringAny(description),
			"stock": nullInt(stock), "per_user_limit": nullInt(limit), "allow_quantity": quantity, "email_template": nullStringAny(template),
			"hidden": nullInt(hidden), "server_id": nullInt(server),
		}
		oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
		var sets []string
		var args []any
		for _, column := range []string{"category_id", "name", "slug", "description", "stock", "per_user_limit", "allow_quantity", "server_id", "email_template", "hidden"} {
			if sameRaw(in.values[column], current[column]) {
				continue
			}
			if slices.Contains(productAudited, column) {
				oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: current[column]})
				newValues = append(newValues, phpstr.KeyValue{Key: column, Value: in.values[column]})
			}
			sets = append(sets, "`"+column+"` = ?")
			args = append(args, in.values[column])
		}
		if len(sets) > 0 {
			sets = append(sets, "updated_at = ?")
			args = append(args, now, id)
			if _, err := tx.ExecContext(ctx, "UPDATE products SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
				h.fail(w, err)
				return 0, false
			}
			if len(newValues) > 0 {
				if err := c.audit(audit.Entry{Event: "updated", AuditableType: productMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
					h.fail(w, err)
					return 0, false
				}
			}
		}
	}
	if err := c.syncPlans(ctx, productMorph, id, plans, in.plans, removed); err != nil {
		h.fail(w, err)
		return 0, false
	}
	if err := c.syncUpgrades(id, in.upgrades); err != nil {
		h.fail(w, err)
		return 0, false
	}
	if err := h.persistSettings(c, productMorph, id, defs, serverValues, "placeholder", "file"); err != nil {
		h.fail(w, err)
		return 0, false
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return 0, false
	}
	return id, true
}

func (h *Handlers) StoreProduct(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.create") {
		return
	}
	id, ok := h.saveProduct(w, r, 0)
	if !ok {
		return
	}
	h.writeProduct(w, r, id, http.StatusCreated)
}

func (h *Handlers) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.update") {
		return
	}
	id, ok := h.findID(w, r, "product", "products", productMorph)
	if !ok {
		return
	}
	if _, ok := h.saveProduct(w, r, id); !ok {
		return
	}
	h.writeProduct(w, r, id, http.StatusOK)
}

func (h *Handlers) DestroyProduct(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.delete") {
		return
	}
	id, ok := h.findID(w, r, "product", "products", productMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var used bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE product_id = ?)`, id).Scan(&used); err != nil {
		h.fail(w, err)
		return
	}
	if used {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Products with services cannot be deleted. Hide it instead.", "")
		return
	}
	var name string
	var description sql.NullString
	var category sql.NullInt64
	if err := h.db.QueryRowContext(ctx, `SELECT name, description, category_id FROM products WHERE id = ?`, id).Scan(&name, &description, &category); err != nil {
		h.fail(w, err)
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}
	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE settingable_type = ? AND settingable_id = ?`, productMorph, id); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM product_upgrades WHERE product_id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if err := c.deleteOwnerPlans(ctx, productMorph, id); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM products WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if err := c.audit(audit.Entry{Event: "deleted", AuditableType: productMorph, AuditableID: id, Old: phpstr.OrderedObject{
		{Key: "category_id", Value: nullInt(category)}, {Key: "name", Value: name}, {Key: "description", Value: nullStringAny(description)},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}

func (h *Handlers) PatchProduct(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.update") {
		return
	}
	id, ok := h.findID(w, r, "product", "products", productMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	hidden := lookup(input, "hidden")
	if hidden.present {
		if _, valid := laravelBool(hidden.value); !valid {
			errs.Add("hidden", "boolean", nil)
		}
	}
	stock := lookup(input, "stock")
	if stock.present {
		switch stock.value.(type) {
		case nil, string, interface{ String() string }:
		default:
			reqctx.ToLaravel(w, r)
			return
		}
		if n, isNumber := stock.value.(interface{ String() string }); isNumber && !phpInteger.MatchString(n.String()) {
			reqctx.ToLaravel(w, r)
			return
		}
		checkInteger(errs, "stock", stock.value, 0, noLimit)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	var curHidden sql.NullInt64
	var curStock sql.NullInt64
	if err := h.db.QueryRowContext(ctx, `SELECT hidden, stock FROM products WHERE id = ?`, id).Scan(&curHidden, &curStock); err != nil {
		h.fail(w, err)
		return
	}
	hiddenOut, _ := laravelBool(nullInt(curHidden))
	stockOut := nullInt(curStock)
	var sets []string
	var args []any
	if hidden.present {
		value := phpValue(hidden.value)
		hiddenOut, _ = laravelBool(value)
		if !sameRaw(value, nullInt(curHidden)) {
			sets = append(sets, "hidden = ?")
			args = append(args, hiddenOut)
		}
	}
	if stock.present {
		value := phpValue(stock.value)
		stockOut = value
		if !sameRaw(value, nullInt(curStock)) {
			sets = append(sets, "stock = ?")
			args = append(args, value)
		}
	}
	if len(sets) > 0 {
		sets = append(sets, "updated_at = ?")
		args = append(args, nowIn(h.location), id)
		if _, err := h.db.ExecContext(ctx, "UPDATE products SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": id, "hidden": hiddenOut, "stock": stockOut}})
}

func serverValue(s *productServer) any {
	if s == nil {
		return nil
	}
	return s.id
}
