package validate

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
)

var phpInt = regexp.MustCompile(`^[+-]?(0|[1-9][0-9]*)$`)

var phpNumeric = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?[ \t\n\r\v\f]*$`)

type Errors struct {
	ctx    context.Context
	fields []string
	byName map[string][]string
}

func New(ctx context.Context) *Errors {
	return &Errors{ctx: ctx, byName: map[string][]string{}}
}

func (e *Errors) skipPresence(field, rule string) bool {
	return (rule == "unique" || rule == "exists") && len(e.byName[field]) > 0
}

func (e *Errors) Add(field, rule string, params map[string]string) {
	if e.skipPresence(field, rule) {
		return
	}
	replace := map[string]string{"attribute": attribute(e.ctx, field)}
	for k, v := range params {
		replace[k] = v
	}
	e.push(field, lang.T(e.ctx, "validation."+rule, replace))
}

func (e *Errors) push(field, message string) {
	if _, seen := e.byName[field]; !seen {
		e.fields = append(e.fields, field)
	}
	for _, existing := range e.byName[field] {
		if existing == message {
			return
		}
	}
	e.byName[field] = append(e.byName[field], message)
}

func (e *Errors) Failed() bool {
	return len(e.fields) > 0
}

func (e *Errors) Write(w http.ResponseWriter) {
	var all []string
	ordered := laravel.OrderedMap{}
	for _, field := range e.fields {
		all = append(all, e.byName[field]...)
		ordered = append(ordered, laravel.Pair{Key: field, Value: e.byName[field]})
	}

	message := all[0]
	if rest := len(all) - 1; rest > 0 {
		phrase := "(and :count more error)"
		if rest > 1 {
			phrase = "(and :count more errors)"
		}
		message += " " + lang.T(e.ctx, phrase, map[string]string{"count": strconv.Itoa(rest)})
	}
	laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": message, "errors": ordered})
}

func (e *Errors) In(field string, values map[string][]string, allowed ...string) (string, bool) {
	value, present := first(values, field)
	if !present || value == "" {
		return "", true
	}
	for _, option := range allowed {
		if value == option {
			return value, true
		}
	}
	e.Add(field, "in", nil)
	return "", false
}

func (e *Errors) Int(field string, values map[string][]string, min, max *int64) (int64, bool) {
	value, present := first(values, field)
	if !present || value == "" {
		return 0, false
	}

	trimmed := strings.TrimSpace(value)
	ok := true
	n, err := strconv.ParseInt(strings.TrimPrefix(trimmed, "+"), 10, 64)
	if !phpInt.MatchString(trimmed) || err != nil {
		e.Add(field, "integer", nil)
		ok = false
	}

	size := float64(utf8.RuneCountInString(value))
	if phpNumeric.MatchString(value) {
		size, _ = strconv.ParseFloat(strings.TrimSpace(value), 64)
	}
	if min != nil && size < float64(*min) {
		e.Add(field, "min.numeric", map[string]string{"min": strconv.FormatInt(*min, 10)})
		ok = false
	}
	if max != nil && size > float64(*max) {
		e.Add(field, "max.numeric", map[string]string{"max": strconv.FormatInt(*max, 10)})
		ok = false
	}
	return n, ok
}

func Ptr(n int64) *int64 {
	return &n
}

func first(values map[string][]string, field string) (string, bool) {
	list, ok := values[field]
	if !ok || len(list) == 0 {
		return "", false
	}
	return list[0], true
}

func attribute(ctx context.Context, field string) string {
	custom := lang.T(ctx, "validation.attributes."+field, nil)
	if custom != "validation.attributes."+field {
		return custom
	}
	return strings.ReplaceAll(field, "_", " ")
}

func (e *Errors) Bool(field string, values map[string][]string, nullable bool) (bool, bool) {
	value, present := first(values, field)
	if !present {
		return false, false
	}
	if value == "" {
		if !nullable {
			e.Add(field, "boolean", nil)
		}
		return false, false
	}
	if value != "1" && value != "0" {
		e.Add(field, "boolean", nil)
		return false, false
	}
	return value == "1", true
}

func (e *Errors) String(field string, values map[string][]string, max int) (string, bool) {
	for key := range values {
		if strings.HasPrefix(key, field+"[") {
			e.Add(field, "string", nil)
			return "", false
		}
	}
	value, present := first(values, field)
	if !present || value == "" {
		return "", false
	}
	if max > 0 && utf8.RuneCountInString(value) > max {
		e.Add(field, "max.string", map[string]string{"max": strconv.Itoa(max)})
		return value, false
	}
	return value, true
}

func (e *Errors) AddWildcard(field, rule string, params map[string]string) {
	if e.skipPresence(field, rule) {
		return
	}
	name := field
	if custom := lang.T(e.ctx, "validation.attributes."+field, nil); custom != "validation.attributes."+field {
		name = custom
	}
	replace := map[string]string{"attribute": name}
	for k, v := range params {
		replace[k] = v
	}
	e.push(field, lang.T(e.ctx, "validation."+rule, replace))
}

func (e *Errors) AddNamed(field, name, rule string, params map[string]string) {
	replace := map[string]string{"attribute": name}
	for k, v := range params {
		replace[k] = v
	}
	e.push(field, lang.T(e.ctx, "validation."+rule, replace))
}

func (e *Errors) AddMessage(field, name, message string) {
	e.push(field, lang.Replace(message, map[string]string{"attribute": name}))
}
