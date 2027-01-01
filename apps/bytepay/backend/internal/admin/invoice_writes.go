package admin

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/invoicing"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	invoiceMorph     = `App\Models\Invoice`
	invoiceItemMorph = `App\Models\InvoiceItem`
	settingMorph     = `App\Models\Setting`
)

type itemInput struct {
	path                        string
	id, description, price, qty any
	service                     any
}

func collectItems(value any) []*itemInput {
	entries, _ := objectItems(value)
	var out []*itemInput
	for _, e := range entries {
		obj := asObject(e.Value)
		out = append(out, &itemInput{path: "items." + e.Key, id: field2(obj, "id"), description: field2(obj, "description"),
			price: field2(obj, "price"), qty: field2(obj, "quantity"), service: field2(obj, "service_id")})
	}
	return out
}

func validateItems(errs *validate.Errors, items []*itemInput) {
	for _, it := range items {
		checkInteger(errs, it.path+".id", it.id, noLimit, noLimit)
	}
	for _, it := range items {
		checkString(errs, it.path+".description", it.description, true, 1000)
	}
	for _, it := range items {
		checkSignedNumeric(errs, it.path+".price", it.price)
	}
	for _, it := range items {
		if it.qty == nil {
			errs.AddWildcard(it.path+".quantity", "required", nil)
			continue
		}
		checkInteger(errs, it.path+".quantity", it.qty, 1, 10000)
	}
	for _, it := range items {
		checkInteger(errs, it.path+".service_id", it.service, noLimit, noLimit)
	}
}

func checkSignedNumeric(errs *validate.Errors, path string, value any) {
	var n float64
	switch v := value.(type) {
	case nil:
		errs.AddWildcard(path, "required", nil)
		return
	case interface{ String() string }:
		f, err := strconv.ParseFloat(v.String(), 64)
		if err != nil {
			panic(unsupported{})
		}
		n = f
	case string:
		if !phpNumeric.MatchString(v) {
			errs.AddWildcard(path, "numeric", nil)
			return
		}
		n, _ = strconv.ParseFloat(v, 64)
	default:
		panic(unsupported{})
	}
	if n < -99999999 {
		errs.AddWildcard(path, "min.numeric", map[string]string{"min": "-99999999"})
	}
	if n > 99999999 {
		errs.AddWildcard(path, "max.numeric", map[string]string{"max": "99999999"})
	}
}

func (h *Handlers) ownedItems(w http.ResponseWriter, r *http.Request, items []*itemInput, user int64) bool {
	for i, it := range items {
		id, ok := integerValue(it.service)
		if !ok || id == 0 {
			continue
		}
		var owned bool
		if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM services WHERE id = ? AND user_id = ?)`, id, user).Scan(&owned); err != nil {
			h.fail(w, err)
			return false
		}
		if !owned {
			laravel.WriteValidation(w, "items."+strconv.Itoa(i)+".service_id", "That service does not belong to this customer.")
			return false
		}
	}
	return true
}

func (it *itemInput) values() phpstr.OrderedObject {
	var refType, refID any
	if id, ok := integerValue(it.service); ok && id != 0 {
		refType, refID = serviceMorph, phpValue(it.service)
	} else if it.service != nil {
		refID = phpValue(it.service)
	}
	return phpstr.OrderedObject{
		{Key: "description", Value: it.description}, {Key: "price", Value: phpValue(it.price)}, {Key: "quantity", Value: phpValue(it.qty)},
		{Key: "reference_type", Value: refType}, {Key: "reference_id", Value: refID},
	}
}

func decimal2(value any) (string, bool) {
	f, ok := phpFloat(value)
	if !ok {
		return "", false
	}
	return strconv.FormatFloat(f, 'f', 2, 64), true
}

type invoiceTx struct {
	catalogTx
	events []bridge.Event
	actor  int64
}

func (h *Handlers) beginInvoiceTx(r *http.Request) (*invoiceTx, error) {
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		return nil, err
	}
	actor, _ := reqctx.UserID(r.Context())
	return &invoiceTx{catalogTx: catalogTx{h: h, r: r, tx: tx}, actor: actor}, nil
}

func (t *invoiceTx) event(model string, id int64, kind string, old map[string]any, props map[string]bool) {
	t.events = append(t.events, bridge.Event{Model: model, ID: id, Event: kind, Old: old, UserID: &t.actor, Properties: props})
}

func (t *invoiceTx) commit() error {
	if err := t.tx.Commit(); err != nil {
		return err
	}
	t.h.events.Fire(t.r.Context(), t.h.origin(t.r), t.events...)
	return nil
}

func (t *invoiceTx) nextInvoiceNumber() (string, error) {
	ctx := t.r.Context()
	return invoicing.NextNumber(ctx, t.tx, func(key string) any { return t.h.setting(ctx, key) }, t.h.location, t.audit)
}

func (t *invoiceTx) createItem(invoice int64, values phpstr.OrderedObject) (int64, error) {
	ctx := t.r.Context()
	now := nowIn(t.h.location)
	columns := []string{"description", "price", "quantity", "reference_type", "reference_id", "invoice_id", "updated_at", "created_at"}
	args := []any{values[0].Value, values[1].Value, values[2].Value, values[3].Value, values[4].Value, invoice, now, now}
	res, err := t.tx.ExecContext(ctx, "INSERT INTO invoice_items ("+joinColumns(columns)+") VALUES ("+placeholders(len(columns))+")", args...)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := t.audit(audit.Entry{Event: "created", AuditableType: invoiceItemMorph, AuditableID: id,
		New: append(append(phpstr.OrderedObject{}, values...), phpstr.KeyValue{Key: "invoice_id", Value: invoice}, phpstr.KeyValue{Key: "id", Value: id})}); err != nil {
		return 0, err
	}
	t.event(invoiceItemMorph, id, "created", nil, nil)
	return id, nil
}

func (h *Handlers) dueDate(w http.ResponseWriter, r *http.Request, errs *validate.Errors, f field) (string, bool) {
	switch v := f.value.(type) {
	case nil:
		errs.Add("due_at", "required", nil)
	case string:
		_, stored, ok := parseInputDate(v, h.location)
		if !ok {
			reqctx.ToLaravel(w, r)
			return "", false
		}
		return stored, true
	default:
		reqctx.ToLaravel(w, r)
		return "", false
	}
	return "", true
}

func (h *Handlers) uniqueNumber(w http.ResponseWriter, r *http.Request, errs *validate.Errors, f field, ignore int64) bool {
	switch v := f.value.(type) {
	case nil:
	case string:
		if len([]rune(v)) > 255 {
			errs.Add("number", "max.string", map[string]string{"max": "255"})
		}
		var taken bool
		if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM invoices WHERE number = ? AND id != ?)`, v, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return false
		}
		if taken {
			errs.Add("number", "unique", nil)
		}
	default:
		errs.Add("number", "string", nil)
	}
	return true
}

func (h *Handlers) StoreInvoice(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoices.create") {
		return
	}
	defer func() {
		if rec := recover(); rec != nil {
			if _, isUnsupported := rec.(unsupported); !isUnsupported {
				panic(rec)
			}
			reqctx.ToLaravel(w, r)
		}
	}()
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	user := lookup(input, "user_id")
	if user.value == nil {
		errs.Add("user_id", "required", nil)
	} else {
		checkInteger(errs, "user_id", user.value, noLimit, noLimit)
		if !h.existingID(w, r, errs, user, "user_id", "users") {
			return
		}
	}
	currency := requiredString(errs, input, "currency_code", 0)
	if code, ok := currency.value.(string); ok {
		if len([]rune(code)) != 3 {
			errs.Add("currency_code", "size.string", map[string]string{"size": "3"})
		}
		var exists bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM currencies WHERE code = ?)`, code).Scan(&exists); err != nil {
			h.fail(w, err)
			return
		}
		if !exists {
			errs.Add("currency_code", "exists", nil)
		}
	}
	due, ok := h.dueDate(w, r, errs, lookup(input, "due_at"))
	if !ok {
		return
	}
	number := lookup(input, "number")
	if !h.uniqueNumber(w, r, errs, number, 0) {
		return
	}
	sendEmail := booleanField(errs, input, "send_email", false)
	itemsField := lookup(input, "items")
	h.requireItems(errs, itemsField)
	items := collectItems(itemsField.value)
	validateItems(errs, items)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	owner, _ := integerValue(user.value)
	if !h.ownedItems(w, r, items, owner) {
		return
	}

	t, err := h.beginInvoiceTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	values := phpstr.OrderedObject{{Key: "user_id", Value: phpValue(user.value)}, {Key: "currency_code", Value: currency.text()}, {Key: "due_at", Value: due}, {Key: "status", Value: "pending"}}
	var generated any
	if !settings.Truthy(h.setting(ctx, "invoice_proforma")) {
		n, err := t.nextInvoiceNumber()
		if err != nil {
			h.fail(w, err)
			return
		}
		generated = n
		values = append(values, phpstr.KeyValue{Key: "number", Value: n})
	}
	now := nowIn(h.location)
	res, err := t.tx.ExecContext(ctx, `INSERT INTO invoices (user_id, currency_code, due_at, status, number, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		values[0].Value, values[1].Value, due, "pending", generated, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := t.audit(audit.Entry{Event: "created", AuditableType: invoiceMorph, AuditableID: id, New: append(values, phpstr.KeyValue{Key: "id", Value: id})}); err != nil {
		h.fail(w, err)
		return
	}
	send, _ := laravelBool(sendEmail)
	t.event(invoiceMorph, id, "created", nil, map[string]bool{"send_create_email": send})
	if n := number.text(); n != "" {
		if generated != n {
			if _, err := t.tx.ExecContext(ctx, `UPDATE invoices SET number = ?, updated_at = ? WHERE id = ?`, n, now, id); err != nil {
				h.fail(w, err)
				return
			}
			if err := t.audit(audit.Entry{Event: "updated", AuditableType: invoiceMorph, AuditableID: id,
				Old: phpstr.OrderedObject{{Key: "number", Value: generated}}, New: phpstr.OrderedObject{{Key: "number", Value: n}}}); err != nil {
				h.fail(w, err)
				return
			}
			t.event(invoiceMorph, id, "updated", map[string]any{"number": generated}, nil)
		}
	}
	for _, it := range items {
		if _, err := t.createItem(id, it.values()); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.writeInvoice(w, r, id, http.StatusCreated)
}

func (h *Handlers) requireItems(errs *validate.Errors, f field) {
	list, isList := objectItems(f.value)
	switch {
	case f.value == nil || (isList && len(list) == 0):
		errs.Add("items", "required", nil)
	case !isList:
		errs.Add("items", "array", nil)
	case len(list) > 100:
		errs.Add("items", "max.array", map[string]string{"max": "100"})
	}
}

func (h *Handlers) UpdateInvoice(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoices.update") {
		return
	}
	id, ok := h.findID(w, r, "invoice", "invoices", invoiceMorph)
	if !ok {
		return
	}
	defer func() {
		if rec := recover(); rec != nil {
			if _, isUnsupported := rec.(unsupported); !isUnsupported {
				panic(rec)
			}
			reqctx.ToLaravel(w, r)
		}
	}()
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	next := map[string]any{}
	if f := lookup(input, "due_at"); f.present {
		due, ok := h.dueDate(w, r, errs, f)
		if !ok {
			return
		}
		if f.value != nil {
			next["due_at"] = due
		}
	}
	if f := lookup(input, "number"); f.present {
		if !h.uniqueNumber(w, r, errs, f, id) {
			return
		}
		next["number"] = f.value
	}
	itemsField := lookup(input, "items")
	var items []*itemInput
	if itemsField.present {
		if list, isList := objectItems(itemsField.value); isList && len(list) == 0 {
			errs.Add("items", "min.array", map[string]string{"min": "1"})
		} else if itemsField.value == nil {
			errs.Add("items", "array", nil)
		} else {
			h.requireItems(errs, itemsField)
		}
		items = collectItems(itemsField.value)
		validateItems(errs, items)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	var number, status, currency sql.NullString
	var due sql.NullString
	var owner int64
	if err := h.db.QueryRowContext(ctx, `SELECT number, status, DATE_FORMAT(due_at, '%Y-%m-%d'), currency_code, user_id FROM invoices WHERE id = ?`, id).
		Scan(&number, &status, &due, &currency, &owner); err != nil {
		h.fail(w, err)
		return
	}
	if itemsField.present && status.String != "pending" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Only unpaid invoices can have their items changed.", "")
		return
	}
	if itemsField.present && !h.ownedItems(w, r, items, owner) {
		return
	}

	t, err := h.beginInvoiceTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	now := nowIn(h.location)
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	old := map[string]any{}
	var sets []string
	var args []any
	if value, given := next["number"]; given && !sameRaw(value, nullStringAny(number)) {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "number", Value: nullStringAny(number)})
		newValues = append(newValues, phpstr.KeyValue{Key: "number", Value: value})
		old["number"] = nullStringAny(number)
		sets = append(sets, "number = ?")
		args = append(args, value)
	}
	if value, given := next["due_at"]; given && (!due.Valid || due.String+" 00:00:00" != value) {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "due_at", Value: nullStringAny(due)})
		newValues = append(newValues, phpstr.KeyValue{Key: "due_at", Value: value})
		old["due_at"] = nullStringAny(due)
		sets = append(sets, "due_at = ?")
		args = append(args, value)
	}
	if len(sets) > 0 {
		sets = append(sets, "updated_at = ?")
		args = append(args, now, id)
		if _, err := t.tx.ExecContext(ctx, "UPDATE invoices SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := t.audit(audit.Entry{Event: "updated", AuditableType: invoiceMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
			h.fail(w, err)
			return
		}
		t.event(invoiceMorph, id, "updated", old, nil)
	}
	if itemsField.present {
		type storedItem struct {
			id                          int64
			price, description, refType sql.NullString
			qty, refID                  sql.NullInt64
		}
		existing := map[int64]storedItem{}
		rows, err := t.tx.QueryContext(ctx, `SELECT id, price, quantity, description, reference_type, reference_id FROM invoice_items WHERE invoice_id = ?`, id)
		if err != nil {
			h.fail(w, err)
			return
		}
		for rows.Next() {
			var s storedItem
			if err := rows.Scan(&s.id, &s.price, &s.qty, &s.description, &s.refType, &s.refID); err != nil {
				rows.Close()
				h.fail(w, err)
				return
			}
			existing[s.id] = s
		}
		rows.Close()
		var keep []any
		for _, it := range items {
			values := it.values()
			itemID, hasID := integerValue(it.id)
			cur, found := existing[itemID]
			if !hasID || !found {
				newID, err := t.createItem(id, values)
				if err != nil {
					h.fail(w, err)
					return
				}
				keep = append(keep, newID)
				continue
			}
			keep = append(keep, cur.id)
			current := map[string]any{"price": nullStringAny(cur.price), "quantity": nullInt(cur.qty), "description": nullStringAny(cur.description),
				"reference_type": nullStringAny(cur.refType), "reference_id": nullInt(cur.refID)}
			next := map[string]any{}
			for _, kv := range values {
				next[kv.Key] = kv.Value
			}
			if cur.refType.Valid && cur.refType.String != "" && cur.refType.String != serviceMorph {
				delete(next, "reference_type")
				delete(next, "reference_id")
			}
			ov, nv := phpstr.OrderedObject{}, phpstr.OrderedObject{}
			oldItem := map[string]any{}
			var isets []string
			var iargs []any
			for _, column := range []string{"price", "quantity", "description", "reference_type", "reference_id"} {
				value, given := next[column]
				if !given {
					continue
				}
				same := sameRaw(value, current[column])
				if column == "price" {
					a, okA := decimal2(value)
					b, okB := decimal2(current[column])
					same = okA && okB && a == b
				}
				if same {
					continue
				}
				ov = append(ov, phpstr.KeyValue{Key: column, Value: current[column]})
				nv = append(nv, phpstr.KeyValue{Key: column, Value: value})
				oldItem[column] = current[column]
				isets = append(isets, "`"+column+"` = ?")
				iargs = append(iargs, value)
			}
			if len(isets) > 0 {
				isets = append(isets, "updated_at = ?")
				iargs = append(iargs, now, cur.id)
				if _, err := t.tx.ExecContext(ctx, "UPDATE invoice_items SET "+strings.Join(isets, ", ")+" WHERE id = ?", iargs...); err != nil {
					h.fail(w, err)
					return
				}
				if err := t.audit(audit.Entry{Event: "updated", AuditableType: invoiceItemMorph, AuditableID: cur.id, Old: ov, New: nv}); err != nil {
					h.fail(w, err)
					return
				}
				t.event(invoiceItemMorph, cur.id, "updated", oldItem, nil)
			}
		}
		query := `DELETE FROM invoice_items WHERE invoice_id = ?`
		dargs := []any{id}
		if len(keep) > 0 {
			query += ` AND id NOT IN (` + placeholders(len(keep)) + `)`
			dargs = append(dargs, keep...)
		}
		if _, err := t.tx.ExecContext(ctx, query, dargs...); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.writeInvoice(w, r, id, http.StatusOK)
}

func (h *Handlers) DestroyInvoice(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoices.delete") {
		return
	}
	id, ok := h.findID(w, r, "invoice", "invoices", invoiceMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var payments int64
	var number, status, due, currency, created, updated sql.NullString
	var owner int64
	if err := h.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM invoice_transactions t WHERE t.invoice_id = i.id), number, status, DATE_FORMAT(due_at, '%Y-%m-%d'), currency_code, user_id,
		DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM invoices i WHERE id = ?`, id).
		Scan(&payments, &number, &status, &due, &currency, &owner, &created, &updated); err != nil {
		h.fail(w, err)
		return
	}
	if payments > 0 {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This invoice has payments recorded against it. Cancel it instead.", "")
		return
	}
	t, err := h.beginInvoiceTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	if _, err := t.tx.ExecContext(ctx, `DELETE FROM invoice_items WHERE invoice_id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := t.tx.ExecContext(ctx, `DELETE FROM invoices WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if err := t.audit(audit.Entry{Event: "deleted", AuditableType: invoiceMorph, AuditableID: id, Old: phpstr.OrderedObject{
		{Key: "id", Value: id}, {Key: "number", Value: nullStringAny(number)}, {Key: "status", Value: nullStringAny(status)}, {Key: "due_at", Value: nullStringAny(due)},
		{Key: "currency_code", Value: nullStringAny(currency)}, {Key: "user_id", Value: owner}, {Key: "transactions_count", Value: payments},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	t.event(invoiceMorph, id, "deleted", map[string]any{
		"number": nullStringAny(number), "status": nullStringAny(status), "due_at": nullStringAny(due), "currency_code": nullStringAny(currency),
		"user_id": owner, "created_at": nullStringAny(created), "updated_at": nullStringAny(updated),
	}, nil)
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}

func (h *Handlers) CancelInvoice(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoices.update") {
		return
	}
	id, ok := h.findID(w, r, "invoice", "invoices", invoiceMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var status string
	var updated sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT status, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM invoices WHERE id = ?`, id).Scan(&status, &updated); err != nil {
		h.fail(w, err)
		return
	}
	if status != "pending" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Only unpaid invoices can be cancelled.", "")
		return
	}
	t, err := h.beginInvoiceTx(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer t.tx.Rollback()
	if _, err := t.tx.ExecContext(ctx, `UPDATE invoices SET status = 'cancelled', updated_at = ? WHERE id = ?`, nowIn(h.location), id); err != nil {
		h.fail(w, err)
		return
	}
	if err := t.audit(audit.Entry{Event: "updated", AuditableType: invoiceMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "status", Value: status}}, New: phpstr.OrderedObject{{Key: "status", Value: "cancelled"}}}); err != nil {
		h.fail(w, err)
		return
	}
	t.event(invoiceMorph, id, "updated", map[string]any{"status": status, "updated_at": nullStringAny(updated)}, nil)
	if err := t.commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.writeInvoice(w, r, id, http.StatusOK)
}

func (h *Handlers) ResendInvoice(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.invoices.update") {
		return
	}
	id, ok := h.findID(w, r, "invoice", "invoices", invoiceMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var status string
	var owner int64
	if err := h.db.QueryRowContext(ctx, `SELECT status, user_id FROM invoices WHERE id = ?`, id).Scan(&status, &owner); err != nil {
		h.fail(w, err)
		return
	}
	if status != "pending" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Only unpaid invoices can be resent.", "")
		return
	}
	h.events.Deliver(ctx, h.origin(r), bridge.Message{Notify: []bridge.Notify{{Method: "invoiceCreatedNotification", UserID: owner, ModelID: id}}})
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": "Invoice email sent."})
}
