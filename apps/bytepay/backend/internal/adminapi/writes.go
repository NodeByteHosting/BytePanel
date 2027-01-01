package adminapi

import (
	"context"
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/invoicing"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
)

var modelTables = map[string]string{
	`App\Models\Service`: "services", `App\Models\Credit`: "credits", `App\Models\ServiceUpgrade`: "service_upgrades",
	`App\Models\Invoice`: "invoices", `App\Models\InvoiceItem`: "invoice_items", `App\Models\Order`: "orders", `App\Models\User`: "users",
	`App\Models\Product`: "products", `App\Models\Plan`: "plans", `App\Models\Price`: "prices", `App\Models\Coupon`: "coupons",
	`App\Models\Ticket`: "tickets", `App\Models\TicketMessage`: "ticket_messages", `App\Models\Category`: "categories",
	`App\Models\Property`: "properties", `App\Models\Role`: "roles", `App\Models\InvoiceTransaction`: "invoice_transactions",
}

func referenceCheck(ctx context.Context, f *field) (string, error) {
	kind, _ := laravel.Field(f.input, "reference_type")
	typeName := phpString(kind)
	truthy := typeName != "" && typeName != "0"
	if !truthy {
		return "", nil
	}
	id := phpString(f.value)
	if id == "" || id == "0" {
		return "The reference_id field is required when reference_type is provided.", nil
	}
	table, known := modelTables[typeName]
	if !known {
		return "", errDefer
	}
	var found bool
	if err := f.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM `"+table+"` WHERE `id` = ?)", id).Scan(&found); err != nil {
		return "", err
	}
	if !found {
		return "The selected reference_id is invalid for the given reference_type.", nil
	}
	return "", nil
}

func planCheck(ctx context.Context, f *field) (string, error) {
	product, _ := laravel.Field(f.input, "product_id")
	productID := phpString(normalize(product))
	if productID == "" || productID == "0" {
		return "", nil
	}
	var found bool
	if err := f.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM `plans` WHERE `id` = ? AND `priceable_type` = ? AND `priceable_id` = ?)", phpString(f.value), `App\Models\Product`, productID).Scan(&found); err != nil {
		return "", err
	}
	if !found {
		return "The selected plan does not belong to the specified product.", nil
	}
	return "", nil
}

func uniqueCredit(ignore *int64, owner *int64) func(context.Context, *field) (string, error) {
	return func(ctx context.Context, f *field) (string, error) {
		user := ""
		if owner != nil {
			user = strconv.FormatInt(*owner, 10)
		} else if v, ok := laravel.Field(f.input, "user_id"); ok {
			user = phpString(normalize(v))
		}
		query, args := "SELECT COUNT(*) FROM `credits` WHERE `currency_code` = ? AND `user_id` = ?", []any{phpString(f.value), user}
		if ignore != nil {
			query, args = query+" AND `id` <> ?", append(args, *ignore)
		}
		var n int64
		if err := f.db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			return "", err
		}
		if n > 0 {
			return "validation.unique", nil
		}
		return "", nil
	}
}

func uniqueEmail(ignore *int64) func(context.Context, *field) (string, error) {
	return func(ctx context.Context, f *field) (string, error) {
		query, args := "SELECT COUNT(*) FROM `users` WHERE `email` = ?", []any{phpString(f.value)}
		if ignore != nil {
			query, args = query+" AND `id` <> ?", append(args, *ignore)
		}
		var n int64
		if err := f.db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			return "", err
		}
		if n > 0 {
			return "validation.unique", nil
		}
		return "", nil
	}
}

func s(name string, rules ...string) spec { return spec{name: name, rules: rules} }

func sometimes(update bool, rules ...string) []string {
	if update {
		return append([]string{"sometimes"}, rules...)
	}
	return rules
}

func (h *Handlers) departments(ctx context.Context) string {
	v, _ := h.settings.Get(ctx, "ticket_departments")
	var names []string
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			names = append(names, phpString(item))
		}
	case map[string]any:
		for _, item := range t {
			names = append(names, phpString(item))
		}
	case nil:
	default:
		names = append(names, phpString(t))
	}
	return strings.Join(names, ",")
}

func (h *Handlers) specs(ctx context.Context, e endpoint, update bool, current map[string]any) ([]spec, phpstr.OrderedObject) {
	var id, owner *int64
	if current != nil {
		if n, ok := current["id"].(int64); ok {
			id = &n
		}
		if n, ok := current["user_id"].(int64); ok {
			owner = &n
		}
	}
	u := func(rules ...string) []string { return sometimes(update, rules...) }
	switch e.res {
	case "credits":
		if update {
			return []spec{
				{name: "currency_code", rules: []string{"sometimes", "required", "string", "exists:currencies,code", "custom"}, custom: uniqueCredit(id, owner)},
				s("amount", "sometimes", "required", "numeric", "min:0"),
			}, nil
		}
		return []spec{
			s("user_id", "required", "exists:users,id"),
			{name: "currency_code", rules: []string{"required", "string", "exists:currencies,code", "custom"}, custom: uniqueCredit(nil, nil)},
			s("amount", "required", "numeric", "min:0"),
		}, nil
	case "invoiceItems":
		if update {
			return []spec{
				s("description", "sometimes", "string", "max:255"),
				s("quantity", "sometimes", "integer", "min:1"),
				s("price", "sometimes", "numeric", "min:0"),
				s("reference_type", "sometimes", "string", "max:100"),
				{name: "reference_id", rules: []string{"sometimes", "integer", "custom"}, custom: referenceCheck},
			}, nil
		}
		return []spec{
			s("invoice_id", "required", "exists:invoices,id"),
			s("description", "required", "string", "max:255"),
			s("price", "required", "numeric", "min:0"),
			s("quantity", "required", "integer", "min:1"),
			s("reference_type", "nullable", "string", "max:255"),
			{name: "reference_id", rules: []string{"nullable", "integer", "custom"}, custom: referenceCheck},
		}, nil
	case "invoices":
		defaults := phpstr.OrderedObject{{Key: "status", Value: "pending"}}
		if update {
			defaults = nil
		}
		return []spec{
			s("user_id", u("required", "exists:users,id")...),
			s("currency_code", u("required", "string", "exists:currencies,code")...),
			s("due_at", u("nullable", "date")...),
			s("status", u("required", "string", "in:pending,paid,cancelled")...),
		}, defaults
	case "orders":
		return []spec{
			s("user_id", u("required", "exists:users,id")...),
			s("currency_code", u("required", "string", "exists:currencies,code")...),
		}, nil
	case "services":
		defaults := phpstr.OrderedObject{{Key: "quantity", Value: int64(1)}, {Key: "status", Value: "pending"}}
		if update {
			defaults = nil
		}
		return []spec{
			s("product_id", u("required", "exists:products,id")...),
			{name: "plan_id", rules: u("required", "exists:plans,id", "custom"), custom: planCheck},
			s("user_id", u("required", "exists:users,id")...),
			s("quantity", u("required", "integer", "min:1")...),
			s("status", u("required", "in:pending,active,cancelled,suspended")...),
			s("expires_at", u("nullable", "date", "after_or_equal:today")...),
			s("currency_code", u("required", "string", "exists:currencies,code")...),
			s("price", u("required", "numeric", "min:0")...),
			s("coupon_id", u("nullable", "exists:coupons,id")...),
			s("subscription_id", u("nullable", "string", "max:255")...),
			s("order_id", u("nullable", "exists:orders,id")...),
		}, defaults
	case "tickets":
		defaults := phpstr.OrderedObject{{Key: "priority", Value: "medium"}, {Key: "status", Value: "open"}}
		if update {
			defaults = nil
		}
		return []spec{
			s("subject", u("required", "string", "max:255")...),
			s("user_id", u("required", "exists:users,id")...),
			s("department", u("nullable", "string", "in:"+h.departments(ctx))...),
			s("priority", u("required", "string", "in:low,medium,high")...),
			s("status", u("required", "string", "in:open,closed,replied")...),
		}, defaults
	case "ticketMessages":
		return []spec{
			s("message", "required", "string", "max:5000"),
			s("user_id", "required", "exists:users,id"),
			s("ticket_id", "required", "exists:tickets,id"),
		}, nil
	case "users":
		if update {
			return []spec{
				s("first_name", "sometimes", "nullable", "string", "max:255"),
				s("last_name", "sometimes", "nullable", "string", "max:255"),
				{name: "email", rules: []string{"sometimes", "required", "email", "max:255", "custom"}, custom: uniqueEmail(id)},
				s("password", "sometimes", "string", "min:8"),
				s("email_verified_at", "sometimes", "nullable", "date"),
				s("role_id", "sometimes", "nullable", "exists:roles,id"),
			}, nil
		}
		return []spec{
			s("first_name", "nullable", "string", "max:255"),
			s("last_name", "nullable", "string", "max:255"),
			{name: "email", rules: []string{"required", "email", "max:255", "custom"}, custom: uniqueEmail(nil)},
			s("password", "required", "string", "min:8"),
			s("email_verified_at", "nullable", "date"),
			s("role_id", "nullable", "exists:roles,id"),
		}, nil
	}
	return nil, nil
}

var dateColumns = map[string]map[string]bool{
	"invoices": {"due_at": true}, "services": {"expires_at": true}, "users": {"email_verified_at": true},
}

func (h *Handlers) stored(res *resource, key string, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	if dateColumns[res.jsonType][key] {
		t, ok, err := parseDate(value, h.location)
		if err != nil || !ok {
			return nil, errDefer
		}
		return t.Format("2006-01-02 15:04:05"), nil
	}
	if res.jsonType == "users" && key == "password" {
		plain := phpString(value)
		if strings.HasPrefix(plain, "$2y$") && len(plain) == 60 {
			return plain, nil
		}
		return laravel.HashPassword(plain)
	}
	return value, nil
}

func jsonBody(r *http.Request) bool {
	if r.ContentLength == 0 {
		return true
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return kind == "application/json" || strings.HasSuffix(kind, "+json")
}

func (h *Handlers) record(r *http.Request, tx *sql.Tx, e audit.Entry) error {
	query, args := audit.Row(r, h.settings.Strings(r.Context(), "trusted_proxies"), h.location, e)
	_, err := tx.ExecContext(r.Context(), query, args...)
	return err
}

func (h *Handlers) fire(r *http.Request, event bridge.Event) {
	link, ip, agent, method := audit.Origin(r, h.settings.Strings(r.Context(), "trusted_proxies"))
	h.events.Fire(r.Context(), bridge.Context{URL: link, IP: ip, UserAgent: agent, Method: method}, event)
}

func (h *Handlers) prepare(w http.ResponseWriter, r *http.Request, e endpoint, perm string, update bool, current map[string]any) (*apiKey, phpstr.OrderedObject, bool) {
	key, ok := h.authenticate(w, r)
	if !ok {
		return nil, nil, false
	}
	if missingMethod(e, update, current == nil && !update) {
		h.fail(w, errServer)
		return nil, nil, false
	}
	if !jsonBody(r) {
		reqctx.ToLaravel(w, r)
		return nil, nil, false
	}
	input := laravel.ReadInput(r)
	allowed := key.can("admin." + e.perm + "." + perm)
	if e.res == "users" && perm != "delete" {
		if _, has := laravel.Field(input, "role_id"); has && !key.can("admin.roles.update") {
			allowed = false
		}
	}
	if !allowed {
		message(w, http.StatusForbidden, "This action is unauthorized.")
		return nil, nil, false
	}
	return key, input, true
}

func missingMethod(e endpoint, update, store bool) bool {
	switch e.res {
	case "categories", "products":
		return true
	case "ticketMessages":
		return update
	}
	return false
}

func (h *Handlers) current(ctx context.Context, res *resource, id int64) (phpstr.OrderedObject, map[string]any, error) {
	rows, err := h.db.QueryContext(ctx, "SELECT * FROM `"+res.table+"` WHERE `id` = ?", id)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, nil, err
	}
	if !rows.Next() {
		return nil, nil, sql.ErrNoRows
	}
	values := make([]any, len(columns))
	ptrs := make([]any, len(columns))
	for i := range values {
		ptrs[i] = &values[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, nil, err
	}
	ordered := phpstr.OrderedObject{}
	m := map[string]any{}
	for i, col := range columns {
		v := convert(values[i], types[i].DatabaseTypeName())
		if t, ok := v.(time.Time); ok {
			if types[i].DatabaseTypeName() == "DATE" {
				v = t.Format("2006-01-02")
			} else {
				v = t.Format("2006-01-02 15:04:05")
			}
		}
		ordered = append(ordered, phpstr.KeyValue{Key: col, Value: v})
		m[col] = v
	}
	return ordered, m, rows.Err()
}

func equivalent(res *resource, key string, next, original any) bool {
	if next == original {
		return true
	}
	if next == nil {
		return false
	}
	if dateColumns[res.jsonType][key] {
		return phpString(next) == phpString(original)
	}
	if res.jsonType == "users" && key == "password" {
		return false
	}
	if isNumeric(next) && isNumeric(original) {
		return phpString(next) == phpString(original)
	}
	if ns, ok := next.(string); ok {
		if os, ok := original.(string); ok {
			return ns == os
		}
	}
	return false
}

func (h *Handlers) Store(e endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, input, ok := h.prepare(w, r, e, "create", false, nil)
		if !ok {
			return
		}
		ctx := r.Context()
		specs, defaults := h.specs(ctx, e, false, nil)
		for _, kv := range defaults {
			if _, has := laravel.Field(input, kv.Key); !has {
				input = append(input, kv)
			}
		}
		validated, errs, err := run(ctx, h.db, h.location, input, specs)
		if errors.Is(err, errDefer) {
			reqctx.ToLaravel(w, r)
			return
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		if errs.Failed() {
			errs.Write(w)
			return
		}
		res := resources[e.res]
		values := phpstr.OrderedObject{}
		for _, kv := range validated {
			v, err := h.stored(res, kv.Key, kv.Value)
			if errors.Is(err, errDefer) {
				reqctx.ToLaravel(w, r)
				return
			}
			if err != nil {
				h.fail(w, err)
				return
			}
			values = append(values, phpstr.KeyValue{Key: kv.Key, Value: v})
		}
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		if res.jsonType == "invoices" {
			if proforma, _ := h.settings.Get(ctx, "invoice_proforma"); !settings.Truthy(proforma) {
				number, err := invoicing.NextNumber(ctx, tx, func(k string) any { v, _ := h.settings.Get(ctx, k); return v }, h.location, func(entry audit.Entry) error { return h.record(r, tx, entry) })
				if err != nil {
					h.fail(w, err)
					return
				}
				values = append(values, phpstr.KeyValue{Key: "number", Value: number})
			}
		}
		now := time.Now().In(h.location).Truncate(time.Second)
		columns := make([]string, 0, len(values)+2)
		args := make([]any, 0, len(values)+2)
		for _, kv := range values {
			columns = append(columns, "`"+kv.Key+"`")
			args = append(args, kv.Value)
		}
		columns = append(columns, "`updated_at`", "`created_at`")
		args = append(args, now, now)
		result, err := tx.ExecContext(ctx, "INSERT INTO `"+res.table+"` ("+strings.Join(columns, ", ")+") VALUES ("+placeholders(len(args))+")", args...)
		if err != nil {
			h.fail(w, err)
			return
		}
		id, err := result.LastInsertId()
		if err != nil {
			h.fail(w, err)
			return
		}
		var before []bridge.Event
		if res.jsonType == "ticketMessages" {
			event, err := h.replyStatus(r, tx, values, now)
			if err != nil {
				h.fail(w, err)
				return
			}
			if event != nil {
				before = append(before, *event)
			}
		}
		if err := h.record(r, tx, audit.Entry{Event: "created", AuditableType: res.model, AuditableID: id, New: append(auditValues(values), phpstr.KeyValue{Key: "id", Value: id})}); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
		for _, event := range before {
			h.fire(r, event)
		}
		h.fire(r, bridge.Event{Model: res.model, ID: id, Event: "created"})
		h.render(w, r, e, key, id, http.StatusOK)
	}
}

func (h *Handlers) replyStatus(r *http.Request, tx *sql.Tx, values phpstr.OrderedObject, now time.Time) (*bridge.Event, error) {
	ctx := r.Context()
	ticketID, _ := laravel.Field(values, "ticket_id")
	author, _ := laravel.Field(values, "user_id")
	var id, owner int64
	var status string
	var updated sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT id, user_id, status, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM tickets WHERE id = ?", phpString(normalize(ticketID))).Scan(&id, &owner, &status, &updated); err != nil {
		return nil, err
	}
	target := "open"
	if strconv.FormatInt(owner, 10) != phpString(normalize(author)) {
		target = "replied"
	}
	if status == target {
		return nil, nil
	}
	if _, err := tx.ExecContext(ctx, "UPDATE tickets SET status = ?, updated_at = ? WHERE id = ?", target, now, id); err != nil {
		return nil, err
	}
	if err := h.record(r, tx, audit.Entry{Event: "updated", AuditableType: `App\Models\Ticket`, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "status", Value: status}}, New: phpstr.OrderedObject{{Key: "status", Value: target}}}); err != nil {
		return nil, err
	}
	old := map[string]any{"status": status}
	if updated.Valid {
		old["updated_at"] = updated.String
	}
	return &bridge.Event{Model: `App\Models\Ticket`, ID: id, Event: "updated", Old: old}, nil
}

func auditValues(values phpstr.OrderedObject) phpstr.OrderedObject {
	out := make(phpstr.OrderedObject, len(values))
	for i, kv := range values {
		v := kv.Value
		if f, ok := v.(float64); ok {
			v = phpstr.Float(f)
		}
		out[i] = phpstr.KeyValue{Key: kv.Key, Value: v}
	}
	return out
}

func (h *Handlers) Update(e endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if missingMethod(e, true, false) {
			if _, ok := h.authenticate(w, r); ok {
				h.fail(w, errServer)
			}
			return
		}
		id, ok := h.bind(w, r, e)
		if !ok {
			return
		}
		key, input, ok := h.prepare(w, r, e, "update", true, map[string]any{})
		if !ok {
			return
		}
		ctx := r.Context()
		res := resources[e.res]
		columns, current, err := h.current(ctx, res, id)
		if err != nil {
			h.fail(w, err)
			return
		}
		specs, _ := h.specs(ctx, e, true, current)
		validated, errs, err := run(ctx, h.db, h.location, input, specs)
		if errors.Is(err, errDefer) {
			reqctx.ToLaravel(w, r)
			return
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		if errs.Failed() {
			errs.Write(w)
			return
		}
		markedPaid := false
		if res.jsonType == "invoices" {
			if status, has := laravel.Field(validated, "status"); has && status == "paid" && current["status"] != "paid" {
				if h.paid == nil {
					reqctx.ToLaravel(w, r)
					return
				}
				markedPaid = true
			}
		}
		oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
		previous := map[string]any{}
		for _, kv := range validated {
			v, err := h.stored(res, kv.Key, kv.Value)
			if errors.Is(err, errDefer) {
				reqctx.ToLaravel(w, r)
				return
			}
			if err != nil {
				h.fail(w, err)
				return
			}
			if equivalent(res, kv.Key, v, current[kv.Key]) {
				continue
			}
			oldValues = setKey(oldValues, kv.Key, current[kv.Key])
			newValues = setKey(newValues, kv.Key, v)
			previous[kv.Key] = current[kv.Key]
		}
		oldValues, newValues = byColumn(oldValues, columns), byColumn(newValues, columns)
		if len(newValues) > 0 {
			tx, err := h.db.BeginTx(ctx, nil)
			if err != nil {
				h.fail(w, err)
				return
			}
			defer tx.Rollback()
			now := time.Now().In(h.location).Truncate(time.Second)
			sets := make([]string, 0, len(newValues)+1)
			args := make([]any, 0, len(newValues)+2)
			for _, kv := range newValues {
				sets = append(sets, "`"+kv.Key+"` = ?")
				args = append(args, kv.Value)
			}
			sets = append(sets, "`updated_at` = ?")
			args = append(args, now, id)
			if _, err := tx.ExecContext(ctx, "UPDATE `"+res.table+"` SET "+strings.Join(sets, ", ")+" WHERE `id` = ?", args...); err != nil {
				h.fail(w, err)
				return
			}
			entry := audit.Entry{Event: "updated", AuditableType: res.model, AuditableID: id, Old: auditValues(oldValues), New: auditValues(newValues)}
			if !markedPaid {
				if err := h.record(r, tx, entry); err != nil {
					h.fail(w, err)
					return
				}
			}
			if err := tx.Commit(); err != nil {
				h.fail(w, err)
				return
			}
			if updated, ok := current["updated_at"]; ok {
				previous["updated_at"] = updated
			}
			event := bridge.Event{Model: res.model, ID: id, Event: "updated", Old: previous}
			if markedPaid {
				events, dispatches := h.paid.AfterPaid(ctx, r, id, []bridge.Event{event})
				query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, entry)
				if _, err := h.db.ExecContext(ctx, query, args...); err != nil {
					h.fail(w, err)
					return
				}
				link, ip, agent, method := audit.Origin(r, h.settings.Strings(ctx, "trusted_proxies"))
				h.events.Send(ctx, bridge.Context{URL: link, IP: ip, UserAgent: agent, Method: method}, events, dispatches)
			} else {
				h.fire(r, event)
			}
		}
		h.render(w, r, e, key, id, http.StatusOK)
	}
}

func byColumn(values, columns phpstr.OrderedObject) phpstr.OrderedObject {
	position := map[string]int{}
	for i, c := range columns {
		position[c.Key] = i
	}
	out := slices.Clone(values)
	slices.SortStableFunc(out, func(a, b phpstr.KeyValue) int {
		pa, okA := position[a.Key]
		pb, okB := position[b.Key]
		if !okA {
			pa = len(columns)
		}
		if !okB {
			pb = len(columns)
		}
		return pa - pb
	})
	return out
}

func (h *Handlers) Destroy(e endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if missingMethod(e, false, false) {
			if _, ok := h.authenticate(w, r); ok {
				h.fail(w, errServer)
			}
			return
		}
		id, ok := h.bind(w, r, e)
		if !ok {
			return
		}
		key, ok := h.authenticate(w, r)
		if !ok {
			return
		}
		if !key.can("admin." + e.perm + ".delete") {
			message(w, http.StatusForbidden, "This action is unauthorized.")
			return
		}
		ctx := r.Context()
		res := resources[e.res]
		ordered, _, err := h.current(ctx, res, id)
		if err != nil {
			h.fail(w, err)
			return
		}
		old := phpstr.OrderedObject{}
		previous := map[string]any{}
		for _, kv := range ordered {
			previous[kv.Key] = kv.Value
			if kv.Key == "created_at" || kv.Key == "updated_at" {
				continue
			}
			old = append(old, kv)
		}
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, "DELETE FROM `"+res.table+"` WHERE `id` = ?", id); err != nil {
			h.fail(w, err)
			return
		}
		if err := h.record(r, tx, audit.Entry{Event: "deleted", AuditableType: res.model, AuditableID: id, Old: old}); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
		h.fire(r, bridge.Event{Model: res.model, ID: id, Event: "deleted", Old: previous})
		w.WriteHeader(http.StatusNoContent)
	}
}
