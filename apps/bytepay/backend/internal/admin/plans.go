package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	planMorph  = `App\Models\Plan`
	priceMorph = `App\Models\Price`
)

type priceInput struct {
	path     string
	currency any
	price    any
	setup    any
}

type planInput struct {
	path   string
	id     any
	name   any
	kind   any
	period any
	unit   any
	prices []*priceInput
	raw    phpstr.OrderedObject
}

type unsupported struct{}

func objectItems(value any) ([]phpstr.KeyValue, bool) {
	switch v := value.(type) {
	case []any:
		out := make([]phpstr.KeyValue, len(v))
		for i, item := range v {
			out[i] = phpstr.KeyValue{Key: strconv.Itoa(i), Value: item}
		}
		return out, true
	case phpstr.OrderedObject:
		return v, true
	}
	return nil, false
}

func asObject(value any) phpstr.OrderedObject {
	obj, _ := value.(phpstr.OrderedObject)
	return obj
}

func field2(obj phpstr.OrderedObject, key string) any {
	v, _ := laravel.Field(obj, key)
	return v
}

func collectPlans(prefix string, value any) []*planInput {
	items, _ := objectItems(value)
	var plans []*planInput
	for _, item := range items {
		obj := asObject(item.Value)
		p := &planInput{path: prefix + "." + item.Key, raw: obj,
			id: field2(obj, "id"), name: field2(obj, "name"), kind: field2(obj, "type"), period: field2(obj, "billing_period"), unit: field2(obj, "billing_unit")}
		if prices, ok := objectItems(field2(obj, "prices")); ok {
			for _, price := range prices {
				po := asObject(price.Value)
				p.prices = append(p.prices, &priceInput{path: p.path + ".prices." + price.Key,
					currency: field2(po, "currency_code"), price: field2(po, "price"), setup: field2(po, "setup_fee")})
			}
		}
		plans = append(plans, p)
	}
	return plans
}

func checkInteger(errs *validate.Errors, path string, value any, min, max int64) {
	var n float64
	switch v := value.(type) {
	case nil:
		return
	case json.Number:
		i, err := strconv.ParseInt(v.String(), 10, 64)
		if err != nil {
			panic(unsupported{})
		}
		n = float64(i)
	case string:
		if !phpInteger.MatchString(v) {
			addErr(errs, path, "integer", nil)
			if !phpNumeric.MatchString(v) {
				return
			}
		}
		n, _ = strconv.ParseFloat(v, 64)
	default:
		panic(unsupported{})
	}
	if min != noLimit && n < float64(min) {
		addErr(errs, path, "min.numeric", map[string]string{"min": strconv.FormatInt(min, 10)})
	}
	if max != noLimit && n > float64(max) {
		addErr(errs, path, "max.numeric", map[string]string{"max": strconv.FormatInt(max, 10)})
	}
}

func checkNumeric(errs *validate.Errors, path string, value any, required bool) {
	var n float64
	switch v := value.(type) {
	case nil:
		if required {
			addErr(errs, path, "required", nil)
		}
		return
	case json.Number:
		n, _ = v.Float64()
	case string:
		if !phpNumeric.MatchString(v) {
			addErr(errs, path, "numeric", nil)
			return
		}
		n, _ = strconv.ParseFloat(v, 64)
	default:
		panic(unsupported{})
	}
	if n < 0 {
		addErr(errs, path, "min.numeric", map[string]string{"min": "0"})
	}
	if n > 99999999 {
		addErr(errs, path, "max.numeric", map[string]string{"max": "99999999"})
	}
}

func checkString(errs *validate.Errors, path string, value any, required bool, max int) {
	switch v := value.(type) {
	case nil:
		if required {
			addErr(errs, path, "required", nil)
		}
	case string:
		if utf8.RuneCountInString(v) > max {
			addErr(errs, path, "max.string", map[string]string{"max": strconv.Itoa(max)})
		}
	case json.Number, bool:
		addErr(errs, path, "string", nil)
	default:
		panic(unsupported{})
	}
}

func checkIn(errs *validate.Errors, path string, value any, required bool, allowed []string) {
	switch v := value.(type) {
	case nil:
		if required {
			addErr(errs, path, "required", nil)
		}
	case string:
		if !slices.Contains(allowed, v) {
			addErr(errs, path, "in", nil)
		}
	default:
		panic(unsupported{})
	}
}

func (h *Handlers) validatePlans(ctx context.Context, errs *validate.Errors, plans []*planInput) error {
	for _, p := range plans {
		checkInteger(errs, p.path+".id", p.id, noLimit, noLimit)
	}
	for _, p := range plans {
		checkString(errs, p.path+".name", p.name, true, 255)
	}
	for _, p := range plans {
		checkIn(errs, p.path+".type", p.kind, true, []string{"free", "one-time", "recurring"})
	}
	for _, p := range plans {
		if p.period == nil {
			if p.kind == "recurring" {
				errs.AddWildcard(p.path+".billing_period", "required_if", map[string]string{"other": p.path + ".type", "value": "recurring"})
			}
			continue
		}
		checkInteger(errs, p.path+".billing_period", p.period, 1, 1000)
	}
	for _, p := range plans {
		if p.unit == nil {
			if p.kind == "recurring" {
				errs.AddWildcard(p.path+".billing_unit", "required_if", map[string]string{"other": p.path + ".type", "value": "recurring"})
			}
			continue
		}
		checkIn(errs, p.path+".billing_unit", p.unit, false, []string{"day", "week", "month", "year"})
	}
	for _, p := range plans {
		if v, present := laravel.Field(p.raw, "prices"); present {
			if _, ok := objectItems(v); !ok {
				errs.AddWildcard(p.path+".prices", "array", nil)
			}
		}
	}
	var prices []*priceInput
	for _, p := range plans {
		prices = append(prices, p.prices...)
	}
	for _, price := range prices {
		switch v := price.currency.(type) {
		case nil:
			errs.AddWildcard(price.path+".currency_code", "required", nil)
		case string:
			var exists bool
			if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM currencies WHERE code = ?)`, v).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				errs.AddWildcard(price.path+".currency_code", "exists", nil)
			}
		default:
			panic(unsupported{})
		}
	}
	for _, price := range prices {
		checkNumeric(errs, price.path+".price", price.price, true)
	}
	for _, price := range prices {
		checkNumeric(errs, price.path+".setup_fee", price.setup, false)
	}
	return nil
}

func assertPlanPrices(w http.ResponseWriter, plans []*planInput, prefix string) bool {
	for i, p := range plans {
		if p.kind != "free" && len(p.prices) == 0 {
			laravel.WriteValidation(w, prefix+"."+strconv.Itoa(i)+".prices", "Add at least one price, or make the plan free.")
			return false
		}
		seen := map[string]bool{}
		for j, price := range p.prices {
			code, _ := price.currency.(string)
			if seen[code] {
				laravel.WriteValidation(w, prefix+"."+strconv.Itoa(i)+".prices."+strconv.Itoa(j)+".currency_code", "Each currency can only be priced once per plan.")
				return false
			}
			seen[code] = true
		}
	}
	return true
}

type storedPlan struct {
	id      int64
	name    string
	kind    string
	period  sql.NullInt64
	unit    sql.NullString
	sort    sql.NullInt64
	ownerID int64
	morph   string
}

func (h *Handlers) loadPlans(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, morph string, owner int64) (map[int64]*storedPlan, []int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, type, billing_period, billing_unit, sort FROM plans WHERE priceable_type = ? AND priceable_id = ? ORDER BY sort, id`, morph, owner)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := map[int64]*storedPlan{}
	var order []int64
	for rows.Next() {
		p := &storedPlan{ownerID: owner, morph: morph}
		if err := rows.Scan(&p.id, &p.name, &p.kind, &p.period, &p.unit, &p.sort); err != nil {
			return nil, nil, err
		}
		out[p.id] = p
		order = append(order, p.id)
	}
	return out, order, rows.Err()
}

func (h *Handlers) removedPlans(ctx context.Context, w http.ResponseWriter, existing map[int64]*storedPlan, order []int64, plans []*planInput, prefix string) ([]int64, bool) {
	var kept []int64
	for _, p := range plans {
		if id, ok := integerValue(p.id); ok && id != 0 {
			if _, found := existing[id]; !found {
				laravel.WriteValidation(w, prefix, "A plan does not belong to this item.")
				return nil, false
			}
			kept = append(kept, id)
		}
	}
	var removed []int64
	for _, id := range order {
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
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE plan_id IN (`+placeholders(len(args))+`))`, args...).Scan(&used); err != nil {
			h.fail(w, err)
			return nil, false
		}
		if used {
			laravel.WriteValidation(w, prefix, "Plans that services use cannot be removed.")
			return nil, false
		}
	}
	return removed, true
}

type catalogTx struct {
	h  *Handlers
	r  *http.Request
	tx *sql.Tx
}

func (c *catalogTx) audit(e audit.Entry) error {
	query, args := audit.Row(c.r, c.h.settings.Strings(c.r.Context(), "trusted_proxies"), c.h.location, e)
	_, err := c.tx.ExecContext(c.r.Context(), query, args...)
	return err
}

func (c *catalogTx) deletePlanWithPrices(ctx context.Context, p *storedPlan) error {
	if _, err := c.tx.ExecContext(ctx, `DELETE FROM prices WHERE plan_id = ?`, p.id); err != nil {
		return err
	}
	if _, err := c.tx.ExecContext(ctx, `DELETE FROM plans WHERE id = ?`, p.id); err != nil {
		return err
	}
	return c.audit(audit.Entry{Event: "deleted", AuditableType: planMorph, AuditableID: p.id, Old: phpstr.OrderedObject{
		{Key: "id", Value: p.id}, {Key: "name", Value: p.name}, {Key: "priceable_type", Value: p.morph}, {Key: "priceable_id", Value: p.ownerID},
		{Key: "type", Value: p.kind}, {Key: "billing_period", Value: nullInt(p.period)}, {Key: "billing_unit", Value: nullStringAny(p.unit)}, {Key: "sort", Value: nullInt(p.sort)},
	}})
}

func nullStringAny(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func (c *catalogTx) deleteOwnerPlans(ctx context.Context, morph string, owner int64) error {
	plans, order, err := c.h.loadPlans(ctx, c.tx, morph, owner)
	if err != nil {
		return err
	}
	for _, id := range order {
		if err := c.deletePlanWithPrices(ctx, plans[id]); err != nil {
			return err
		}
	}
	return nil
}

func (c *catalogTx) syncPlans(ctx context.Context, morph string, owner int64, existing map[int64]*storedPlan, plans []*planInput, removed []int64) error {
	for _, id := range removed {
		if err := c.deletePlanWithPrices(ctx, existing[id]); err != nil {
			return err
		}
	}
	for sort, in := range plans {
		kind, _ := in.kind.(string)
		name, _ := in.name.(string)
		var period, unit any
		if kind == "recurring" {
			n, _ := integerValue(in.period)
			period, unit = n, in.unit
		}
		var planID int64
		if id, ok := integerValue(in.id); ok && id != 0 {
			planID = id
			cur := existing[id]
			current := map[string]any{"name": cur.name, "type": cur.kind, "billing_period": nullInt(cur.period), "billing_unit": nullStringAny(cur.unit), "sort": nullInt(cur.sort)}
			next := map[string]any{"name": name, "type": kind, "billing_period": period, "billing_unit": unit, "sort": int64(sort)}
			oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
			var sets []string
			var args []any
			for _, column := range []string{"name", "type", "billing_period", "billing_unit", "sort"} {
				if sameRaw(next[column], current[column]) {
					continue
				}
				oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: current[column]})
				newValues = append(newValues, phpstr.KeyValue{Key: column, Value: next[column]})
				sets = append(sets, "`"+column+"` = ?")
				args = append(args, next[column])
			}
			if len(sets) > 0 {
				if _, err := c.tx.ExecContext(ctx, "UPDATE plans SET "+strings.Join(sets, ", ")+" WHERE id = ?", append(args, id)...); err != nil {
					return err
				}
				if err := c.audit(audit.Entry{Event: "updated", AuditableType: planMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
					return err
				}
			}
		} else {
			res, err := c.tx.ExecContext(ctx, `INSERT INTO plans (name, type, billing_period, billing_unit, sort, priceable_id, priceable_type) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				name, kind, period, unit, sort, owner, morph)
			if err != nil {
				return err
			}
			if planID, err = res.LastInsertId(); err != nil {
				return err
			}
			if err := c.audit(audit.Entry{Event: "created", AuditableType: planMorph, AuditableID: planID, New: phpstr.OrderedObject{
				{Key: "name", Value: name}, {Key: "type", Value: kind}, {Key: "billing_period", Value: period}, {Key: "billing_unit", Value: unit},
				{Key: "sort", Value: int64(sort)}, {Key: "priceable_id", Value: owner}, {Key: "priceable_type", Value: morph}, {Key: "id", Value: planID},
			}}); err != nil {
				return err
			}
		}

		var prices []*priceInput
		if kind != "free" {
			prices = in.prices
		}
		codes := make([]any, 0, len(prices))
		for _, p := range prices {
			codes = append(codes, p.currency)
		}
		query := `DELETE FROM prices WHERE plan_id = ?`
		args := []any{planID}
		if len(codes) > 0 {
			query += ` AND currency_code NOT IN (` + placeholders(len(codes)) + `)`
			args = append(args, codes...)
		}
		if _, err := c.tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		for _, p := range prices {
			code, _ := p.currency.(string)
			price, setup := phpValue(p.price), phpValue(p.setup)
			var priceID int64
			var curPrice string
			var curSetup sql.NullString
			err := c.tx.QueryRowContext(ctx, `SELECT id, price, setup_fee FROM prices WHERE plan_id = ? AND currency_code = ? ORDER BY id LIMIT 1`, planID, code).Scan(&priceID, &curPrice, &curSetup)
			switch {
			case err == sql.ErrNoRows:
				res, err := c.tx.ExecContext(ctx, `INSERT INTO prices (currency_code, price, setup_fee, plan_id) VALUES (?, ?, ?, ?)`, code, price, setup, planID)
				if err != nil {
					return err
				}
				if priceID, err = res.LastInsertId(); err != nil {
					return err
				}
				if err := c.audit(audit.Entry{Event: "created", AuditableType: priceMorph, AuditableID: priceID, New: phpstr.OrderedObject{
					{Key: "currency_code", Value: code}, {Key: "price", Value: price}, {Key: "setup_fee", Value: setup}, {Key: "plan_id", Value: planID}, {Key: "id", Value: priceID},
				}}); err != nil {
					return err
				}
			case err != nil:
				return err
			default:
				current := map[string]any{"price": curPrice, "setup_fee": nullStringAny(curSetup)}
				next := map[string]any{"price": price, "setup_fee": setup}
				oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
				var sets []string
				var updateArgs []any
				for _, column := range []string{"price", "setup_fee"} {
					if sameRaw(next[column], current[column]) {
						continue
					}
					oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: current[column]})
					newValues = append(newValues, phpstr.KeyValue{Key: column, Value: next[column]})
					sets = append(sets, "`"+column+"` = ?")
					updateArgs = append(updateArgs, next[column])
				}
				if len(sets) > 0 {
					if _, err := c.tx.ExecContext(ctx, "UPDATE prices SET "+strings.Join(sets, ", ")+" WHERE id = ?", append(updateArgs, priceID)...); err != nil {
						return err
					}
					if err := c.audit(audit.Entry{Event: "updated", AuditableType: priceMorph, AuditableID: priceID, Old: oldValues, New: newValues}); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func addErr(errs *validate.Errors, path, rule string, params map[string]string) {
	if strings.Contains(path, ".") {
		errs.AddWildcard(path, rule, params)
		return
	}
	errs.Add(path, rule, params)
}
