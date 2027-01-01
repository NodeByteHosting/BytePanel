package admin

import (
	"net/http"
	"slices"
	"strings"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/pricing"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const taxRateMorph = `App\Models\TaxRate`

func taxCountryCodes() []string {
	codes := []string{"all"}
	for _, pair := range pricing.Countries() {
		if pair[0] != "" && !slices.Contains(codes, pair[0]) {
			codes = append(codes, pair[0])
		}
	}
	return codes
}

func (h *Handlers) readTaxRate(w http.ResponseWriter, r *http.Request, ignore int64) (phpstr.OrderedObject, bool) {
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	name := requiredString(errs, input, "name", 255)
	rate, ok := requiredNumeric(errs, input, "rate", 0, 100)
	if !ok {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	country := requiredIn(errs, input, "country", taxCountryCodes())
	if code, isString := country.value.(string); isString {
		var taken bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tax_rates WHERE country = ? AND id != ?)`, code, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return nil, false
		}
		if taken {
			errs.Add("country", "unique", nil)
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}
	return phpstr.OrderedObject{{Key: "name", Value: name.text()}, {Key: "rate", Value: phpValue(rate.value)}, {Key: "country", Value: country.text()}}, true
}

func (h *Handlers) StoreTaxRate(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tax_rates.create") {
		return
	}
	values, ok := h.readTaxRate(w, r, 0)
	if !ok {
		return
	}
	ctx := r.Context()
	now := nowIn(h.location)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO tax_rates (name, rate, country, updated_at, created_at) VALUES (?, ?, ?, ?, ?)`, values[0].Value, values[1].Value, values[2].Value, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "created", AuditableType: taxRateMorph, AuditableID: id, New: append(values, phpstr.KeyValue{Key: "id", Value: id}),
	})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.TaxRates(w, r)
}

func (h *Handlers) UpdateTaxRate(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tax_rates.update") {
		return
	}
	id, ok := h.findID(w, r, "taxRate", "tax_rates", taxRateMorph)
	if !ok {
		return
	}
	values, ok := h.readTaxRate(w, r, id)
	if !ok {
		return
	}
	ctx := r.Context()
	var name, rate, country string
	if err := h.db.QueryRowContext(ctx, `SELECT name, rate, country FROM tax_rates WHERE id = ?`, id).Scan(&name, &rate, &country); err != nil {
		h.fail(w, err)
		return
	}
	current := map[string]any{"name": name, "rate": rate, "country": country}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	var sets []string
	var args []any
	for _, kv := range values {
		if sameRaw(kv.Value, current[kv.Key]) {
			continue
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: kv.Key, Value: current[kv.Key]})
		newValues = append(newValues, kv)
		sets = append(sets, "`"+kv.Key+"` = ?")
		args = append(args, kv.Value)
	}
	if len(sets) > 0 {
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		sets = append(sets, "updated_at = ?")
		args = append(args, nowIn(h.location), id)
		if _, err := tx.ExecContext(ctx, "UPDATE tax_rates SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		query, auditArgs := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
			Event: "updated", AuditableType: taxRateMorph, AuditableID: id, Old: oldValues, New: newValues,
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
	h.TaxRates(w, r)
}

func (h *Handlers) DestroyTaxRate(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tax_rates.delete") {
		return
	}
	id, ok := h.findID(w, r, "taxRate", "tax_rates", taxRateMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var name, rate, country string
	if err := h.db.QueryRowContext(ctx, `SELECT name, rate, country FROM tax_rates WHERE id = ?`, id).Scan(&name, &rate, &country); err != nil {
		h.fail(w, err)
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM tax_rates WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "deleted", AuditableType: taxRateMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "id", Value: id}, {Key: "name", Value: name}, {Key: "rate", Value: rate}, {Key: "country", Value: country}},
	})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}
