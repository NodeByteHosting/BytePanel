package admin

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const couponMorph = `App\Models\Coupon`

var (
	phpNumeric  = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)
	phpInteger  = regexp.MustCompile(`^[+-]?(0|[1-9]\d*)$`)
	plainDate   = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	dateAndTime = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2})(?::(\d{2})(?:\.\d{1,9})?)?(Z|[+-]\d{2}:?\d{2})?$`)
)

var couponColumns = []string{"type", "applies_to", "recurring", "code", "value", "max_uses", "max_uses_per_user", "starts_at", "expires_at"}

type couponInput struct {
	values     phpstr.OrderedObject
	productIDs []int64
}

func phpValue(value any) any {
	if n, ok := value.(json.Number); ok {
		if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
			return i
		}
		f, _ := n.Float64()
		return f
	}
	return value
}

func phpFloat(value any) (float64, bool) {
	switch v := value.(type) {
	case nil:
		return 0, false
	case int64:
		return float64(v), true
	case float64:
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	}
	return 0, false
}

func phpIntCast(value any) (int64, bool) {
	switch v := value.(type) {
	case nil:
		return 0, false
	case int64:
		return v, true
	case float64:
		return int64(v), true
	case string:
		f, ok := phpFloat(v)
		return int64(f), ok
	}
	return 0, false
}

func parseInputDate(value string, loc *time.Location) (time.Time, string, bool) {
	if m := plainDate.FindStringSubmatch(value); m != nil {
		t, err := time.ParseInLocation("2006-01-02", value, loc)
		if err != nil || t.Format("2006-01-02") != value {
			return time.Time{}, "", false
		}
		return t, value + " 00:00:00", true
	}
	m := dateAndTime.FindStringSubmatch(value)
	if m == nil {
		return time.Time{}, "", false
	}
	seconds := m[6]
	if seconds == "" {
		seconds = "00"
	}
	wall := m[1] + "-" + m[2] + "-" + m[3] + " " + m[4] + ":" + m[5] + ":" + seconds
	zone := loc
	switch offset := m[7]; {
	case offset == "Z":
		zone = time.UTC
	case offset != "":
		digits := strings.ReplaceAll(offset[1:], ":", "")
		hours, _ := strconv.Atoi(digits[:2])
		minutes, _ := strconv.Atoi(digits[2:])
		seconds := hours*3600 + minutes*60
		if offset[0] == '-' {
			seconds = -seconds
		}
		zone = time.FixedZone("", seconds)
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", wall, zone)
	if err != nil || t.Format("2006-01-02 15:04:05") != wall {
		return time.Time{}, "", false
	}
	return t, wall, true
}

func (h *Handlers) readCoupon(w http.ResponseWriter, r *http.Request, ignore int64) (*couponInput, bool) {
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)

	code := lookup(input, "code")
	switch v := code.value.(type) {
	case nil:
		errs.Add("code", "required", nil)
	case string:
		if len([]rune(v)) > 255 {
			errs.Add("code", "max.string", map[string]string{"max": "255"})
		}
		var taken bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM coupons WHERE code = ? AND id != ?)`, v, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return nil, false
		}
		if taken {
			errs.Add("code", "unique", nil)
		}
	default:
		errs.Add("code", "string", nil)
	}
	kind := requiredIn(errs, input, "type", []string{"percentage", "fixed"})

	value := lookup(input, "value")
	amount, numeric := 0.0, false
	switch v := value.value.(type) {
	case nil:
		errs.Add("value", "required", nil)
	case json.Number:
		amount, _ = v.Float64()
		numeric = true
	case string:
		if phpNumeric.MatchString(v) {
			amount, _ = strconv.ParseFloat(v, 64)
			numeric = true
		} else {
			errs.Add("value", "numeric", nil)
		}
	default:
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	if numeric && amount < 0 {
		errs.Add("value", "min.numeric", map[string]string{"min": "0"})
	}
	if numeric && kind.value == "percentage" && amount > 100 {
		errs.Add("value", "max.numeric", map[string]string{"max": "100"})
	}
	requiredIn(errs, input, "applies_to", []string{"all", "price", "setup_fee"})

	for _, key := range []string{"recurring", "max_uses", "max_uses_per_user"} {
		f := lookup(input, key)
		switch v := f.value.(type) {
		case nil:
		case json.Number:
			n, err := strconv.ParseInt(v.String(), 10, 64)
			if err != nil {
				reqctx.ToLaravel(w, r)
				return nil, false
			}
			if n < 0 {
				errs.Add(key, "min.numeric", map[string]string{"min": "0"})
			}
		case string:
			if !phpInteger.MatchString(v) {
				errs.Add(key, "integer", nil)
				if !phpNumeric.MatchString(v) {
					continue
				}
			}
			if n, _ := strconv.ParseFloat(v, 64); n < 0 {
				errs.Add(key, "min.numeric", map[string]string{"min": "0"})
			}
		default:
			reqctx.ToLaravel(w, r)
			return nil, false
		}
	}

	dates := map[string]string{}
	var startsAt time.Time
	hasStart := false
	for _, key := range []string{"starts_at", "expires_at"} {
		f := lookup(input, key)
		if f.value == nil {
			continue
		}
		s, isString := f.value.(string)
		if !isString {
			reqctx.ToLaravel(w, r)
			return nil, false
		}
		t, stored, ok := parseInputDate(s, h.location)
		if !ok {
			reqctx.ToLaravel(w, r)
			return nil, false
		}
		dates[key] = stored
		if key == "starts_at" {
			startsAt, hasStart = t, true
		} else if hasStart && t.Before(startsAt) {
			date := lang.T(ctx, "validation.attributes.starts_at", nil)
			if date == "validation.attributes.starts_at" {
				date = "starts at"
			}
			errs.Add(key, "after_or_equal", map[string]string{"date": date})
		}
	}

	var productIDs []int64
	products := lookup(input, "product_ids")
	if products.present {
		var items []phpstr.KeyValue
		switch v := products.value.(type) {
		case []any:
			for i, item := range v {
				items = append(items, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
			}
		case phpstr.OrderedObject:
			items = v
		default:
			errs.Add("product_ids", "array", nil)
		}
		for _, item := range items {
			name := "product_ids." + item.Key
			var id int64
			valid := false
			switch v := item.Value.(type) {
			case json.Number:
				n, err := strconv.ParseInt(v.String(), 10, 64)
				id, valid = n, err == nil
			case string:
				if phpInteger.MatchString(v) {
					id, _ = strconv.ParseInt(v, 10, 64)
					valid = true
				}
			case nil:
			default:
				reqctx.ToLaravel(w, r)
				return nil, false
			}
			if !valid {
				errs.AddWildcard(name, "integer", nil)
			}
			var exists bool
			if valid {
				if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = ?)`, id).Scan(&exists); err != nil {
					h.fail(w, err)
					return nil, false
				}
			}
			if !exists {
				errs.AddWildcard(name, "exists", nil)
				continue
			}
			if !slices.Contains(productIDs, id) {
				productIDs = append(productIDs, id)
			}
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}

	values := phpstr.OrderedObject{}
	for _, key := range []string{"code", "type", "value", "recurring", "max_uses", "max_uses_per_user", "starts_at", "expires_at"} {
		f := lookup(input, key)
		if !f.present {
			continue
		}
		v := phpValue(f.value)
		if stored, ok := dates[key]; ok {
			v = stored
		}
		values = append(values, phpstr.KeyValue{Key: key, Value: v})
	}
	appliesTo, _ := lookup(input, "applies_to").value.(string)
	values = append(values, phpstr.KeyValue{Key: "applies_to", Value: appliesTo})
	return &couponInput{values: values, productIDs: productIDs}, true
}

func couponEquivalent(key string, next, original any) bool {
	if next == original {
		return true
	}
	if next == nil {
		return false
	}
	switch key {
	case "value":
		a, _ := phpFloat(next)
		b, _ := phpFloat(original)
		return a == b
	case "max_uses", "max_uses_per_user":
		a, aok := phpIntCast(next)
		b, bok := phpIntCast(original)
		return aok && bok && a == b
	case "starts_at", "expires_at":
		return false
	}
	a, b := numericString(next), numericString(original)
	return a != "" && b != "" && phpNumeric.MatchString(a) && phpNumeric.MatchString(b) && a == b
}

func numericString(value any) string {
	switch v := value.(type) {
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		return v
	}
	return ""
}

func (h *Handlers) loadCouponAttributes(r *http.Request, id int64) (map[string]any, error) {
	var kind, code string
	var appliesTo sql.NullString
	var recurring, maxUses, maxUsesPerUser sql.NullInt64
	var value sql.NullString
	var startsAt, expiresAt sql.NullString
	err := h.db.QueryRowContext(r.Context(), `SELECT type, applies_to, recurring, code, value, max_uses, max_uses_per_user, DATE_FORMAT(starts_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(expires_at, '%Y-%m-%d %H:%i:%s') FROM coupons WHERE id = ?`, id).
		Scan(&kind, &appliesTo, &recurring, &code, &value, &maxUses, &maxUsesPerUser, &startsAt, &expiresAt)
	if err != nil {
		return nil, err
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	num := func(v sql.NullInt64) any {
		if v.Valid {
			return v.Int64
		}
		return nil
	}
	return map[string]any{
		"type": kind, "applies_to": str(appliesTo), "recurring": num(recurring), "code": code, "value": str(value),
		"max_uses": num(maxUses), "max_uses_per_user": num(maxUsesPerUser), "starts_at": str(startsAt), "expires_at": str(expiresAt),
	}, nil
}

func (h *Handlers) presentCouponAttributes(r *http.Request, id int64, attrs map[string]any) (map[string]any, error) {
	ctx := r.Context()
	var uses, products int64
	if err := h.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM services WHERE coupon_id = ?), (SELECT COUNT(*) FROM coupon_products WHERE coupon_id = ?)`, id, id).Scan(&uses, &products); err != nil {
		return nil, err
	}
	c := couponRow{id: id, uses: uses, productsCount: products}
	c.code, _ = attrs["code"].(string)
	c.kind, _ = attrs["type"].(string)
	if f, ok := phpFloat(attrs["value"]); ok {
		c.value = sql.NullFloat64{Float64: f, Valid: true}
	}
	if s, ok := attrs["applies_to"].(string); ok {
		c.appliesTo = sql.NullString{String: s, Valid: true}
	}
	for key, target := range map[string]*sql.NullInt64{"max_uses": &c.maxUses, "max_uses_per_user": &c.maxUsesPerUser} {
		if n, ok := phpIntCast(attrs[key]); ok {
			*target = sql.NullInt64{Int64: n, Valid: true}
		}
	}
	for key, target := range map[string]*sql.NullTime{"starts_at": &c.startsAt, "expires_at": &c.expiresAt} {
		if s, ok := attrs[key].(string); ok {
			if t, err := time.ParseInLocation("2006-01-02 15:04:05", s, h.location); err == nil {
				*target = sql.NullTime{Time: t, Valid: true}
			}
		}
	}
	out := h.presentCoupon(c)
	out["recurring"] = attrs["recurring"]
	return out, nil
}

func (h *Handlers) syncCouponProducts(r *http.Request, tx *sql.Tx, id int64, products []int64) error {
	ctx := r.Context()
	var current []int64
	rows, err := tx.QueryContext(ctx, `SELECT product_id FROM coupon_products WHERE coupon_id = ?`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			rows.Close()
			return err
		}
		current = append(current, pid)
	}
	rows.Close()
	var detach []any
	for _, pid := range current {
		if !slices.Contains(products, pid) {
			detach = append(detach, pid)
		}
	}
	if len(detach) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM coupon_products WHERE coupon_id = ? AND product_id IN (`+placeholders(len(detach))+`)`, append([]any{id}, detach...)...); err != nil {
			return err
		}
	}
	for _, pid := range products {
		if slices.Contains(current, pid) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO coupon_products (coupon_id, product_id) VALUES (?, ?)`, id, pid); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handlers) StoreCoupon(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.coupons.create") {
		return
	}
	in, ok := h.readCoupon(w, r, 0)
	if !ok {
		return
	}
	ctx := r.Context()
	now := time.Now().In(h.location).Truncate(time.Second)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	columns := make([]string, 0, len(in.values)+2)
	args := make([]any, 0, len(in.values)+2)
	for _, kv := range in.values {
		columns = append(columns, kv.Key)
		args = append(args, kv.Value)
	}
	columns = append(columns, "updated_at", "created_at")
	args = append(args, now, now)
	res, err := tx.ExecContext(ctx, "INSERT INTO coupons ("+joinColumns(columns)+") VALUES ("+placeholders(len(columns))+")", args...)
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
		Event: "created", AuditableType: couponMorph, AuditableID: id,
		New: append(slices.Clone(in.values), phpstr.KeyValue{Key: "id", Value: id}),
	})
	if _, err := tx.ExecContext(ctx, query, auditArgs...); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.syncCouponProducts(r, tx, id, in.productIDs); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	attrs := map[string]any{}
	for _, kv := range in.values {
		attrs[kv.Key] = kv.Value
	}
	body, err := h.presentCouponAttributes(r, id, attrs)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusCreated, map[string]any{"data": body})
}

func (h *Handlers) couponID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.PathValue("coupon")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Coupon] `+raw, "")
		return 0, false
	}
	var exists bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM coupons WHERE id = ?)`, id).Scan(&exists); err != nil {
		h.fail(w, err)
		return 0, false
	}
	if !exists {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Coupon] `+strconv.FormatInt(id, 10), "")
		return 0, false
	}
	return id, true
}

func (h *Handlers) UpdateCoupon(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.coupons.update") {
		return
	}
	id, ok := h.couponID(w, r)
	if !ok {
		return
	}
	in, ok := h.readCoupon(w, r, id)
	if !ok {
		return
	}
	ctx := r.Context()
	attrs, err := h.loadCouponAttributes(r, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	next := map[string]any{}
	for _, kv := range in.values {
		next[kv.Key] = kv.Value
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	var sets []string
	var args []any
	for _, key := range couponColumns {
		value, given := next[key]
		if !given {
			continue
		}
		original := attrs[key]
		attrs[key] = value
		if couponEquivalent(key, value, original) {
			continue
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: key, Value: original})
		newValues = append(newValues, phpstr.KeyValue{Key: key, Value: value})
		sets = append(sets, "`"+key+"` = ?")
		args = append(args, value)
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if len(sets) > 0 {
		now := time.Now().In(h.location).Truncate(time.Second)
		sets = append(sets, "updated_at = ?")
		args = append(args, now, id)
		if _, err := tx.ExecContext(ctx, "UPDATE coupons SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		query, auditArgs := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
			Event: "updated", AuditableType: couponMorph, AuditableID: id, Old: oldValues, New: newValues,
		})
		if _, err := tx.ExecContext(ctx, query, auditArgs...); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := h.syncCouponProducts(r, tx, id, in.productIDs); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	body, err := h.presentCouponAttributes(r, id, attrs)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": body})
}

func (h *Handlers) DestroyCoupon(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.coupons.delete") {
		return
	}
	id, ok := h.couponID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	attrs, err := h.loadCouponAttributes(r, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	old := phpstr.OrderedObject{{Key: "id", Value: id}}
	for _, key := range couponColumns {
		old = append(old, phpstr.KeyValue{Key: key, Value: attrs[key]})
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM coupons WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	query, auditArgs := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "deleted", AuditableType: couponMorph, AuditableID: id, Old: old,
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
