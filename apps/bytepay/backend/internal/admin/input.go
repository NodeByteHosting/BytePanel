package admin

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var alphaOnly = regexp.MustCompile(`^[\pL\pM]+$`)

type field struct {
	value   any
	present bool
}

func (f field) text() string {
	s, _ := f.value.(string)
	return s
}

func lookup(input phpstr.OrderedObject, key string) field {
	value, present := laravel.Field(input, key)
	return field{value: value, present: present}
}

func requiredString(errs *validate.Errors, input phpstr.OrderedObject, key string, max int) field {
	f := lookup(input, key)
	switch v := f.value.(type) {
	case nil:
		errs.Add(key, "required", nil)
	case string:
		if max > 0 && utf8.RuneCountInString(v) > max {
			errs.Add(key, "max.string", map[string]string{"max": strconv.Itoa(max)})
		}
	default:
		errs.Add(key, "string", nil)
	}
	return f
}

func nullableString(errs *validate.Errors, input phpstr.OrderedObject, key string, max int) field {
	f := lookup(input, key)
	switch v := f.value.(type) {
	case nil:
	case string:
		if max > 0 && utf8.RuneCountInString(v) > max {
			errs.Add(key, "max.string", map[string]string{"max": strconv.Itoa(max)})
		}
	default:
		errs.Add(key, "string", nil)
	}
	return f
}

func requiredIn(errs *validate.Errors, input phpstr.OrderedObject, key string, allowed []string) field {
	f := lookup(input, key)
	switch v := f.value.(type) {
	case nil:
		errs.Add(key, "required", nil)
	case string:
		if !slices.Contains(allowed, v) {
			errs.Add(key, "in", nil)
		}
	default:
		if !slices.Contains(allowed, phpScalar(v)) {
			errs.Add(key, "in", nil)
		}
	}
	return f
}

func phpScalar(value any) string {
	switch v := value.(type) {
	case bool:
		if v {
			return "1"
		}
		return ""
	case interface{ String() string }:
		return v.String()
	}
	return "\x00"
}

func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

func noContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) origin(r *http.Request) bridge.Context {
	url, ip, agent, method := audit.Origin(r, h.settings.Strings(r.Context(), "trusted_proxies"))
	return bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}
}

func nullableInteger(errs *validate.Errors, input phpstr.OrderedObject, key string, min, max int64) (field, bool) {
	f := lookup(input, key)
	var n float64
	switch v := f.value.(type) {
	case nil:
		return f, true
	case json.Number:
		i, err := strconv.ParseInt(v.String(), 10, 64)
		if err != nil {
			return f, false
		}
		n = float64(i)
	case string:
		if !phpInteger.MatchString(v) {
			errs.Add(key, "integer", nil)
			if !phpNumeric.MatchString(v) {
				return f, true
			}
		}
		n, _ = strconv.ParseFloat(v, 64)
	default:
		return f, false
	}
	if min != noLimit && n < float64(min) {
		errs.Add(key, "min.numeric", map[string]string{"min": strconv.FormatInt(min, 10)})
	}
	if max != noLimit && n > float64(max) {
		errs.Add(key, "max.numeric", map[string]string{"max": strconv.FormatInt(max, 10)})
	}
	return f, true
}

const noLimit = int64(-1 << 63)

func integerValue(value any) (int64, bool) {
	switch v := value.(type) {
	case json.Number:
		i, err := strconv.ParseInt(v.String(), 10, 64)
		return i, err == nil
	case int64:
		return v, true
	case string:
		if phpInteger.MatchString(v) {
			i, err := strconv.ParseInt(v, 10, 64)
			return i, err == nil
		}
	}
	return 0, false
}

func sameRaw(next, original any) bool {
	if next == original {
		return true
	}
	if next == nil || original == nil {
		return false
	}
	a, b := numericString(next), numericString(original)
	return a != "" && b != "" && phpNumeric.MatchString(a) && phpNumeric.MatchString(b) && a == b
}

func (h *Handlers) rowExists(r *http.Request, table string, id int64) (bool, error) {
	var exists bool
	err := h.db.QueryRowContext(r.Context(), "SELECT EXISTS (SELECT 1 FROM `"+table+"` WHERE id = ?)", id).Scan(&exists)
	return exists, err
}

func (h *Handlers) findID(w http.ResponseWriter, r *http.Request, param, table, model string) (int64, bool) {
	raw := r.PathValue(param)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+model+"] "+raw, "")
		return 0, false
	}
	exists, err := h.rowExists(r, table, id)
	if err != nil {
		h.fail(w, err)
		return 0, false
	}
	if !exists {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+model+"] "+strconv.FormatInt(id, 10), "")
		return 0, false
	}
	return id, true
}

func nowIn(loc *time.Location) time.Time {
	return time.Now().In(loc).Truncate(time.Second)
}

func requiredNumeric(errs *validate.Errors, input phpstr.OrderedObject, key string, min, max float64) (field, bool) {
	f := lookup(input, key)
	var n float64
	switch v := f.value.(type) {
	case nil:
		errs.Add(key, "required", nil)
		return f, true
	case json.Number:
		n, _ = v.Float64()
	case string:
		if !phpNumeric.MatchString(v) {
			errs.Add(key, "numeric", nil)
			return f, true
		}
		n, _ = strconv.ParseFloat(v, 64)
	default:
		return f, false
	}
	if n < min {
		errs.Add(key, "min.numeric", map[string]string{"min": strconv.FormatFloat(min, 'f', -1, 64)})
	}
	if n > max {
		errs.Add(key, "max.numeric", map[string]string{"max": strconv.FormatFloat(max, 'f', -1, 64)})
	}
	return f, true
}
