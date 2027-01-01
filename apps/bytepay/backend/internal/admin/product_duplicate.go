package admin

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

func scanRow(rows *sql.Rows) (phpstr.OrderedObject, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	values := make([]sql.RawBytes, len(columns))
	ptrs := make([]any, len(columns))
	for i := range values {
		ptrs[i] = &values[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	out := make(phpstr.OrderedObject, len(columns))
	for i, col := range columns {
		if values[i] == nil {
			out[i] = phpstr.KeyValue{Key: col, Value: nil}
			continue
		}
		raw := string(values[i])
		switch types[i].DatabaseTypeName() {
		case "INT", "BIGINT", "TINYINT", "SMALLINT", "MEDIUMINT", "UNSIGNED INT", "UNSIGNED BIGINT", "UNSIGNED TINYINT", "UNSIGNED SMALLINT":
			n, err := strconv.ParseInt(raw, 10, 64)
			if err == nil {
				out[i] = phpstr.KeyValue{Key: col, Value: n}
				continue
			}
		}
		out[i] = phpstr.KeyValue{Key: col, Value: raw}
	}
	return out, nil
}

func (c *catalogTx) rows(query string, args ...any) ([]phpstr.OrderedObject, error) {
	rows, err := c.tx.QueryContext(c.r.Context(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []phpstr.OrderedObject
	for rows.Next() {
		row, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func without(row phpstr.OrderedObject, drop ...string) phpstr.OrderedObject {
	out := phpstr.OrderedObject{}
	for _, kv := range row {
		skip := false
		for _, d := range drop {
			if kv.Key == d {
				skip = true
			}
		}
		if !skip {
			out = append(out, kv)
		}
	}
	return out
}

func set(row phpstr.OrderedObject, key string, value any) phpstr.OrderedObject {
	for i := range row {
		if row[i].Key == key {
			row[i].Value = value
			return row
		}
	}
	return append(row, phpstr.KeyValue{Key: key, Value: value})
}

func (c *catalogTx) insertRow(table string, row phpstr.OrderedObject, timestamps bool) (int64, error) {
	columns := make([]string, 0, len(row)+2)
	args := make([]any, 0, len(row)+2)
	for _, kv := range row {
		columns = append(columns, "`"+kv.Key+"`")
		v := kv.Value
		if b, ok := v.(bool); ok {
			v = boolInt(b)
		}
		args = append(args, v)
	}
	if timestamps {
		now := nowIn(c.h.location)
		columns = append(columns, "`updated_at`", "`created_at`")
		args = append(args, now, now)
	}
	res, err := c.tx.ExecContext(c.r.Context(), "INSERT INTO `"+table+"` ("+strings.Join(columns, ", ")+") VALUES ("+placeholders(len(args))+")", args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (c *catalogTx) replicateSetting(row phpstr.OrderedObject, owner int64) error {
	field := func(key string) any { v, _ := laravel.Field(row, key); return v }
	encrypted := settingTruthy(field("encrypted"))
	kind, _ := field("type").(string)
	var value any = field("value")
	if s, ok := value.(string); ok && encrypted && s != "" {
		plain, err := c.h.settings.Decrypt(s)
		if err != nil {
			value = nil
		} else {
			value = plain
		}
	}
	stored, auditable := settingRoundTrip(value, kind)
	if encrypted {
		cipher, err := c.h.settings.Encrypt(phpLooseString(stored))
		if err != nil {
			return err
		}
		stored, auditable = cipher, redactRight(phpLooseString(stored))
	}
	copyRow := set(without(row, "id", "created_at", "updated_at"), "settingable_id", owner)
	copyRow = set(copyRow, "value", stored)
	id, err := c.insertRow("settings", copyRow, true)
	if err != nil {
		return err
	}
	entry := set(append(phpstr.OrderedObject{}, copyRow...), "value", auditable)
	return c.audit(audit.Entry{Event: "created", AuditableType: settingMorph, AuditableID: id, New: append(entry, phpstr.KeyValue{Key: "id", Value: id})})
}

func settingTruthy(v any) bool {
	switch t := v.(type) {
	case int64:
		return t != 0
	case string:
		return t != "" && t != "0"
	case bool:
		return t
	}
	return false
}

func settingRoundTrip(value any, kind string) (stored any, auditable any) {
	s, _ := value.(string)
	switch kind {
	case "boolean":
		b := s != "" && s != "0"
		return boolInt(b), b
	case "integer":
		n := settingIntCast(s)
		return n, n
	case "float":
		f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return phpLooseString(f), phpstr.Float(f)
	case "array":
		decoded, ok := phpstr.DecodeJSON(s)
		if !ok {
			decoded = nil
		}
		if obj, isObj := decoded.(phpstr.OrderedObject); isObj && len(obj) == 0 {
			decoded = []any{}
		}
		encoded := phpstr.JSONEncode(decoded)
		return encoded, encoded
	}
	return value, value
}

func (h *Handlers) DuplicateProduct(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.create") {
		return
	}
	ctx := r.Context()
	raw := r.PathValue("product")
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}
	products, err := c.rows("SELECT * FROM products WHERE id = ?", raw)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(products) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Product] `+raw, "")
		return
	}
	source := products[0]
	sourceID, _ := laravel.Field(source, "id")
	name, _ := laravel.Field(source, "name")
	copyName := "Copy of " + phpLooseString(name)
	base := phpstr.Slug(copyName)
	slug := base
	for i := 2; ; i++ {
		var taken bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM products WHERE slug = ?)", slug).Scan(&taken); err != nil {
			h.fail(w, err)
			return
		}
		if !taken {
			break
		}
		slug = base + "-" + strconv.Itoa(i)
	}
	copyRow := without(source, "id", "created_at", "updated_at")
	copyRow = set(copyRow, "name", copyName)
	copyRow = set(copyRow, "slug", slug)
	copyRow = set(copyRow, "hidden", true)
	copyID, err := c.insertRow("products", copyRow, true)
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := c.audit(audit.Entry{Event: "created", AuditableType: productMorph, AuditableID: copyID, New: append(append(phpstr.OrderedObject{}, copyRow...), phpstr.KeyValue{Key: "id", Value: copyID})}); err != nil {
		h.fail(w, err)
		return
	}
	settingRows, err := c.rows("SELECT * FROM settings WHERE settingable_type = ? AND settingable_id = ? ORDER BY id", productMorph, sourceID)
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, row := range settingRows {
		if err := c.replicateSetting(row, copyID); err != nil {
			h.fail(w, err)
			return
		}
	}
	var upgrades []int64
	upgradeRows, err := c.rows("SELECT upgrade_id FROM product_upgrades WHERE product_id = ? ORDER BY id", sourceID)
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, row := range upgradeRows {
		if v, ok := row[0].Value.(int64); ok {
			upgrades = append(upgrades, v)
		}
	}
	for _, uid := range upgrades {
		if _, err := tx.ExecContext(ctx, "INSERT INTO product_upgrades (product_id, upgrade_id) VALUES (?, ?)", copyID, uid); err != nil {
			h.fail(w, err)
			return
		}
	}
	plans, err := c.rows("SELECT * FROM plans WHERE priceable_type = ? AND priceable_id = ? ORDER BY id", productMorph, sourceID)
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, plan := range plans {
		planID, _ := laravel.Field(plan, "id")
		planRow := set(without(plan, "id"), "priceable_id", copyID)
		newPlan, err := c.insertRow("plans", planRow, false)
		if err != nil {
			h.fail(w, err)
			return
		}
		if err := c.audit(audit.Entry{Event: "created", AuditableType: planMorph, AuditableID: newPlan, New: append(append(phpstr.OrderedObject{}, planRow...), phpstr.KeyValue{Key: "id", Value: newPlan})}); err != nil {
			h.fail(w, err)
			return
		}
		prices, err := c.rows("SELECT * FROM prices WHERE plan_id = ? ORDER BY id", planID)
		if err != nil {
			h.fail(w, err)
			return
		}
		for _, price := range prices {
			priceRow := set(without(price, "id"), "plan_id", newPlan)
			newPrice, err := c.insertRow("prices", priceRow, false)
			if err != nil {
				h.fail(w, err)
				return
			}
			if err := c.audit(audit.Entry{Event: "created", AuditableType: priceMorph, AuditableID: newPrice, New: append(append(phpstr.OrderedObject{}, priceRow...), phpstr.KeyValue{Key: "id", Value: newPrice})}); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.writeProduct(w, r, copyID, http.StatusCreated)
}
