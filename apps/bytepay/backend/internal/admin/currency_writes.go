package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const currencyNotFound = `No query results for model [App\Models\Currency].`

type currencyRow struct {
	code                         string
	name, prefix, suffix, format sql.NullString
}

func WhereCurrency(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("currency")
		if len(code) != 3 || !isASCIILetters(code) {
			laravel.WriteError(w, http.StatusNotFound, "The route "+r.URL.Path[1:]+" could not be found.", "")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isASCIILetters(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i] | 0x20
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return s != ""
}

func (h *Handlers) presentCurrency(r *http.Request, c currencyRow) (map[string]any, error) {
	ctx := r.Context()
	var services int64
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM services WHERE currency_code = ?`, c.code).Scan(&services); err != nil {
		return nil, err
	}
	defaultCode, isString := h.setting(ctx, "default_currency").(string)
	currency := &money.Currency{Code: c.code, Prefix: c.prefix.String, Suffix: c.suffix.String, Format: c.format.String}
	return map[string]any{
		"code": c.code, "name": nullString(c.name), "prefix": nullString(c.prefix), "suffix": nullString(c.suffix), "format": nullString(c.format),
		"example": money.Make(1234.5, currency).Formatted, "services_count": services, "default": isString && c.code == defaultCode,
	}, nil
}

func currencyRules(errs *validate.Errors, input phpstr.OrderedObject) map[string]field {
	return map[string]field{
		"name":   requiredString(errs, input, "name", 255),
		"prefix": nullableString(errs, input, "prefix", 10),
		"suffix": nullableString(errs, input, "suffix", 10),
		"format": requiredIn(errs, input, "format", currencyFormats),
	}
}

func (h *Handlers) findCurrency(r *http.Request, code string) (currencyRow, error) {
	var c currencyRow
	err := h.db.QueryRowContext(r.Context(), `SELECT code, name, prefix, suffix, format FROM currencies WHERE code = ? LIMIT 1`, code).Scan(&c.code, &c.name, &c.prefix, &c.suffix, &c.format)
	return c, err
}

func (h *Handlers) StoreCurrency(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.currencies.create") {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	code := lookup(input, "code")
	switch v := code.value.(type) {
	case nil:
		errs.Add("code", "required", nil)
	case string:
		if utf8.RuneCountInString(v) != 3 {
			errs.Add("code", "size.string", map[string]string{"size": "3"})
		}
		if !alphaOnly.MatchString(v) {
			errs.Add("code", "alpha", nil)
		}
		var taken bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM currencies WHERE code = ?)`, v).Scan(&taken); err != nil {
			h.fail(w, err)
			return
		}
		if taken {
			errs.Add("code", "unique", nil)
		}
	default:
		errs.Add("code", "string", nil)
	}
	fields := currencyRules(errs, input)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	c := currencyRow{code: asciiUpper(code.text())}
	columns := []string{"code"}
	args := []any{c.code}
	for _, key := range []string{"name", "prefix", "suffix", "format"} {
		f := fields[key]
		if !f.present {
			continue
		}
		columns = append(columns, key)
		args = append(args, f.value)
		value := sql.NullString{String: f.text(), Valid: f.value != nil}
		switch key {
		case "name":
			c.name = value
		case "prefix":
			c.prefix = value
		case "suffix":
			c.suffix = value
		case "format":
			c.format = value
		}
	}
	if _, err := h.db.ExecContext(ctx, "INSERT INTO currencies ("+joinColumns(columns)+") VALUES ("+placeholders(len(columns))+")", args...); err != nil {
		h.fail(w, err)
		return
	}
	h.events.Deliver(ctx, h.origin(r), bridge.Message{FlushCache: true})
	body, err := h.presentCurrency(r, c)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusCreated, map[string]any{"data": body})
}

func (h *Handlers) UpdateCurrency(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.currencies.update") {
		return
	}
	ctx := r.Context()
	c, err := h.findCurrency(r, r.PathValue("currency"))
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, currencyNotFound, "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	fields := currencyRules(errs, input)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	var sets []string
	var args []any
	for _, change := range []struct {
		key     string
		current *sql.NullString
	}{{"name", &c.name}, {"prefix", &c.prefix}, {"suffix", &c.suffix}, {"format", &c.format}} {
		f := fields[change.key]
		if !f.present {
			continue
		}
		next := sql.NullString{String: f.text(), Valid: f.value != nil}
		if next == *change.current {
			continue
		}
		*change.current = next
		sets = append(sets, "`"+change.key+"` = ?")
		args = append(args, f.value)
	}
	if len(sets) > 0 {
		if _, err := h.db.ExecContext(ctx, "UPDATE currencies SET "+joinColumns(sets)+" WHERE code = ?", append(args, c.code)...); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.events.Deliver(ctx, h.origin(r), bridge.Message{FlushCache: true})
	body, err := h.presentCurrency(r, c)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": body})
}

func (h *Handlers) DestroyCurrency(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.currencies.delete") {
		return
	}
	ctx := r.Context()
	c, err := h.findCurrency(r, r.PathValue("currency"))
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, currencyNotFound, "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if defaultCode, ok := h.setting(ctx, "default_currency").(string); ok && c.code == defaultCode {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "The default currency cannot be deleted.", "")
		return
	}
	var used bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE currency_code = ?) OR EXISTS (SELECT 1 FROM orders WHERE currency_code = ?)
		OR EXISTS (SELECT 1 FROM credits WHERE currency_code = ?) OR EXISTS (SELECT 1 FROM invoices WHERE currency_code = ?) OR EXISTS (SELECT 1 FROM prices WHERE currency_code = ?)`,
		c.code, c.code, c.code, c.code, c.code).Scan(&used); err != nil {
		h.fail(w, err)
		return
	}
	if used {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This currency is in use by prices, services, invoices or credits and cannot be deleted.", "")
		return
	}
	if _, err := h.db.ExecContext(ctx, `DELETE FROM currencies WHERE code = ?`, c.code); err != nil {
		h.fail(w, err)
		return
	}
	h.events.Deliver(ctx, h.origin(r), bridge.Message{FlushCache: true})
	noContent(w)
}

func joinColumns(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		if p[0] != '`' && !containsSpace(p) {
			p = "`" + p + "`"
		}
		out += p
	}
	return out
}

func containsSpace(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' {
			return true
		}
	}
	return false
}
