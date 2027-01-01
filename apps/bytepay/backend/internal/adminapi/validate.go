package adminapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var (
	errDefer   = errors.New("needs laravel")
	phpInteger = regexp.MustCompile(`^[+-]?(0|[1-9][0-9]*)$`)
	dateOnly   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	dateTime   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}(:\d{2})?$`)
)

type spec struct {
	name   string
	rules  []string
	custom func(ctx context.Context, f *field) (string, error)
}

type field struct {
	name    string
	value   any
	present bool
	rules   []string
	input   phpstr.OrderedObject
	db      *sql.DB
	ctx     context.Context
	loc     *time.Location
}

func normalize(v any) any {
	switch t := v.(type) {
	case json.Number:
		s := t.String()
		if !strings.ContainsAny(s, ".eE") {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil {
				return n
			}
		}
		f, _ := t.Float64()
		return f
	case phpstr.OrderedObject:
		for i := range t {
			t[i].Value = normalize(t[i].Value)
		}
	case []any:
		for i := range t {
			t[i] = normalize(t[i])
		}
	}
	return v
}

func phpString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case bool:
		if t {
			return "1"
		}
		return ""
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case string:
		return t
	}
	return fmt.Sprint(v)
}

func isNumeric(v any) bool {
	switch t := v.(type) {
	case int64, float64:
		return true
	case string:
		return phpNumeric.MatchString(t)
	}
	return false
}

func numberOf(v any) float64 {
	switch t := v.(type) {
	case int64:
		return float64(t)
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	}
	return 0
}

func (f *field) has(rule string) bool {
	for _, r := range f.rules {
		if r == rule {
			return true
		}
	}
	return false
}

func parseDate(v any, loc *time.Location) (time.Time, bool, error) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false, errDefer
	}
	switch {
	case dateOnly.MatchString(s):
		t, err := time.ParseInLocation("2006-01-02", s, loc)
		return t, err == nil, nil
	case dateTime.MatchString(s):
		layout := "2006-01-02 15:04:05"
		value := strings.Replace(s, "T", " ", 1)
		if len(value) == 16 {
			layout = "2006-01-02 15:04"
		}
		t, err := time.ParseInLocation(layout, value, loc)
		return t, err == nil, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true, nil
	}
	return time.Time{}, false, errDefer
}

func size(f *field) (float64, string) {
	numeric := f.has("numeric") || f.has("integer")
	kind := "string"
	if numeric {
		kind = "numeric"
	}
	if numeric && isNumeric(f.value) {
		return numberOf(f.value), kind
	}
	return float64(utf8.RuneCountInString(phpString(f.value))), kind
}

func (f *field) exists(table, column string) (bool, error) {
	var found bool
	err := f.db.QueryRowContext(f.ctx, "SELECT EXISTS (SELECT 1 FROM `"+table+"` WHERE `"+column+"` = ?)", phpString(f.value)).Scan(&found)
	return found, err
}

func run(ctx context.Context, db *sql.DB, loc *time.Location, input phpstr.OrderedObject, specs []spec) (phpstr.OrderedObject, *validate.Errors, error) {
	errs := validate.New(ctx)
	validated := phpstr.OrderedObject{}
	for _, s := range specs {
		value, present := laravel.Field(input, s.name)
		value = normalize(value)
		f := &field{name: s.name, value: value, present: present, rules: s.rules, input: input, db: db, ctx: ctx, loc: loc}
		if contains(s.rules, "sometimes") && !present {
			continue
		}
		if _, isList := value.([]any); isList {
			return nil, nil, errDefer
		}
		if _, isObject := value.(phpstr.OrderedObject); isObject {
			return nil, nil, errDefer
		}
		failed := false
		for _, rule := range s.rules {
			name, param, _ := strings.Cut(rule, ":")
			if name == "sometimes" {
				continue
			}
			if name == "required" {
				if value == nil {
					errs.Add(s.name, "required", nil)
					failed = true
					break
				}
				continue
			}
			if name == "nullable" {
				if value == nil {
					break
				}
				continue
			}
			if !present {
				break
			}
			switch name {
			case "string":
				if _, ok := value.(string); !ok {
					errs.Add(s.name, "string", nil)
					failed = true
				}
			case "numeric":
				if !isNumeric(value) {
					errs.Add(s.name, "numeric", nil)
					failed = true
				}
			case "integer":
				ok := false
				switch t := value.(type) {
				case int64:
					ok = true
				case float64:
					ok = t == float64(int64(t))
				case string:
					ok = phpInteger.MatchString(t)
				}
				if !ok {
					errs.Add(s.name, "integer", nil)
					failed = true
				}
			case "email":
				str, ok := value.(string)
				if !ok || !laravel.ValidEmail(str) {
					errs.Add(s.name, "email", nil)
					failed = true
				}
			case "date":
				if _, ok, err := parseDate(value, loc); err != nil {
					return nil, nil, err
				} else if !ok {
					errs.Add(s.name, "date", nil)
					failed = true
				}
			case "after_or_equal":
				d, ok, err := parseDate(value, loc)
				if err != nil {
					return nil, nil, err
				}
				now := time.Now().In(loc)
				today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
				if !ok || d.Before(today) {
					errs.Add(s.name, "after_or_equal", map[string]string{"date": param})
					failed = true
				}
			case "min", "max":
				limit, _ := strconv.ParseFloat(param, 64)
				n, kind := size(f)
				if (name == "min" && n < limit) || (name == "max" && n > limit) {
					errs.Add(s.name, name+"."+kind, map[string]string{name: param})
					failed = true
				}
			case "in":
				if _, isBool := value.(bool); isBool || !contains(strings.Split(param, ","), phpString(value)) {
					errs.Add(s.name, "in", nil)
					failed = true
				}
			case "exists":
				if failed {
					continue
				}
				table, column, _ := strings.Cut(param, ",")
				ok, err := f.exists(table, column)
				if err != nil {
					return nil, nil, err
				}
				if !ok {
					errs.Add(s.name, "exists", nil)
					failed = true
				}
			case "custom":
				if s.custom == nil {
					continue
				}
				text, err := s.custom(ctx, f)
				if err != nil {
					return nil, nil, err
				}
				if text == "validation.unique" && failed {
					continue
				}
				if text != "" {
					if text == "validation.unique" {
						errs.Add(s.name, "unique", nil)
					} else {
						errs.AddMessage(s.name, s.name, text)
					}
					failed = true
				}
			}
		}
		if present {
			validated = append(validated, phpstr.KeyValue{Key: s.name, Value: value})
		}
	}
	return validated, errs, nil
}
