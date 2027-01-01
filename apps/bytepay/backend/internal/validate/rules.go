package validate

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"math"
	"net"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var ErrUnsupportedRule = errors.New("validate: unsupported rule")

type parsedRule struct {
	name   string
	params []string
}

func normalizeRuleName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	return strings.NewReplacer("_", "", "-", "", " ", "").Replace(name)
}

func parseRules(rules string) ([]parsedRule, error) {
	var out []parsedRule
	for _, raw := range strings.Split(rules, "|") {
		name, param, hasParam := strings.Cut(raw, ":")
		if strings.TrimSpace(name) == "" {
			continue
		}
		r := parsedRule{name: normalizeRuleName(name)}
		if hasParam {
			if r.name == "regex" || r.name == "notregex" {
				r.params = []string{param}
			} else {
				reader := csv.NewReader(strings.NewReader(param))
				reader.LazyQuotes = true
				fields, err := reader.Read()
				if err != nil {
					return nil, ErrUnsupportedRule
				}
				r.params = fields
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func hasRuleName(rules []parsedRule, names ...string) bool {
	for _, r := range rules {
		for _, n := range names {
			if r.name == n {
				return true
			}
		}
	}
	return false
}

func isNumeric(v any) bool {
	switch t := v.(type) {
	case int, int64, float64:
		return true
	case json.Number:
		return phpNumeric.MatchString(t.String())
	case string:
		return phpNumeric.MatchString(t)
	}
	return false
}

func numberValue(v any) float64 {
	switch t := v.(type) {
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case float64:
		return t
	case json.Number:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t.String()), 64)
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	}
	return 0
}

func phpCast(v any) (string, bool) {
	switch t := v.(type) {
	case nil:
		return "", true
	case string:
		return t, true
	case bool:
		if t {
			return "1", true
		}
		return "", true
	case int:
		return strconv.Itoa(t), true
	case int64:
		return strconv.FormatInt(t, 10), true
	case json.Number:
		return t.String(), true
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10), true
		}
		return strconv.FormatFloat(t, 'G', 14, 64), true
	}
	return "", false
}

func validInteger(v any) bool {
	switch t := v.(type) {
	case int, int64:
		return true
	case bool:
		return t
	case float64:
		return t == math.Trunc(t) && math.Abs(t) <= math.MaxInt64
	case json.Number, string:
		s, _ := phpCast(t)
		s = strings.Trim(s, " \t\n\r\v\f")
		if !phpInt.MatchString(s) {
			return false
		}
		_, err := strconv.ParseInt(s, 10, 64)
		return err == nil
	}
	return false
}

func isList(v any) (int, bool) {
	switch t := v.(type) {
	case []any:
		return len(t), true
	case phpstr.OrderedObject:
		return len(t), true
	}
	return 0, false
}

func looseInArray(value string, params []string) bool {
	for _, p := range params {
		if p == value {
			return true
		}
		if phpNumeric.MatchString(p) && phpNumeric.MatchString(value) && numberValue(p) == numberValue(value) {
			return true
		}
	}
	return false
}

func pcre(pattern string) (*regexp.Regexp, error) {
	if len(pattern) < 2 {
		return nil, ErrUnsupportedRule
	}
	open := pattern[0]
	closeDelim := open
	switch open {
	case '(':
		closeDelim = ')'
	case '{':
		closeDelim = '}'
	case '[':
		closeDelim = ']'
	case '<':
		closeDelim = '>'
	}
	end := strings.LastIndexByte(pattern, closeDelim)
	if end <= 0 {
		return nil, ErrUnsupportedRule
	}
	flags := ""
	for _, f := range pattern[end+1:] {
		switch f {
		case 'i', 'm', 's', 'U':
			flags += string(f)
		case 'u', 'D':
		case 'x':
			return nil, ErrUnsupportedRule
		default:
			return nil, ErrUnsupportedRule
		}
	}
	body := pattern[1:end]
	if flags != "" {
		body = "(?" + flags + ")" + body
	}
	re, err := regexp.Compile(body)
	if err != nil {
		return nil, ErrUnsupportedRule
	}
	return re, nil
}

var (
	alphaRe       = regexp.MustCompile(`\A[\pL\pM]+\z`)
	alphaASCII    = regexp.MustCompile(`\A[a-zA-Z]+\z`)
	alphaNumRe    = regexp.MustCompile(`\A[\pL\pM\pN]+\z`)
	alphaNumASCII = regexp.MustCompile(`\A[a-zA-Z0-9]+\z`)
	alphaDashRe   = regexp.MustCompile(`\A[\pL\pM\pN_-]+\z`)
	alphaDashASC  = regexp.MustCompile(`\A[a-zA-Z0-9_-]+\z`)
	nonDigit      = regexp.MustCompile(`[^0-9]`)
	uuidRe        = regexp.MustCompile(`^[\da-fA-F]{8}-[\da-fA-F]{4}-[\da-fA-F]{4}-[\da-fA-F]{4}-[\da-fA-F]{12}$`)
)

func isULID(v any) bool {
	s, ok := v.(string)
	if !ok || len(s) != 26 {
		return false
	}
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZabcdefghjkmnpqrstvwxyz"
	for _, c := range s {
		if !strings.ContainsRune(alphabet, c) {
			return false
		}
	}
	return s[0] <= '7'
}

func (e *Errors) Rules(field, name string, value any, present bool, rules string) error {
	parsed, err := parseRules(rules)
	if err != nil {
		return err
	}
	nullable := hasRuleName(parsed, "nullable")
	bail := hasRuleName(parsed, "bail")
	if hasRuleName(parsed, "sometimes") && !present {
		return nil
	}
	numericType := hasRuleName(parsed, "numeric", "integer", "decimal")
	arrayType := hasRuleName(parsed, "array", "list")
	kind := "string"
	switch {
	case numericType:
		kind = "numeric"
	case arrayType:
		kind = "array"
	}
	size := func() float64 {
		if numericType && isNumeric(value) {
			return numberValue(value)
		}
		if n, ok := isList(value); ok {
			return float64(n)
		}
		s, _ := phpCast(value)
		return float64(utf8.RuneCountInString(s))
	}
	blankString := false
	if s, ok := value.(string); ok && strings.TrimSpace(s) == "" {
		blankString = true
	}
	failed := false
	fail := func(rule string, params map[string]string) {
		e.AddNamed(field, name, rule, params)
		failed = true
	}
	for _, r := range parsed {
		if bail && failed {
			return nil
		}
		switch r.name {
		case "nullable", "bail", "sometimes":
			continue
		case "required":
			empty := value == nil || blankString
			if n, ok := isList(value); ok && n == 0 {
				empty = true
			}
			if !present || empty {
				fail("required", nil)
				return nil
			}
			continue
		case "accepted", "acceptedif", "declined", "declinedif", "filled", "present", "prohibited", "prohibitedif", "prohibitedunless", "requiredif", "requiredunless", "requiredwith", "requiredwithall", "requiredwithout", "requiredwithoutall", "requiredarraykeys", "missing", "missingif", "missingunless", "missingwith", "missingwithall", "exclude", "excludeif", "excludeunless", "excludewith", "excludewithout":
			return ErrUnsupportedRule
		}
		if !present || blankString || (nullable && value == nil) {
			continue
		}
		if _, isArr := isList(value); isArr && (r.name == "lowercase" || r.name == "uppercase" || r.name == "digitsbetween") {
			return ErrUnsupportedRule
		}
		str, isString := value.(string)
		ok := true
		var params map[string]string
		rule := ""
		switch r.name {
		case "string":
			rule, ok = "string", isString
		case "numeric":
			rule = "numeric"
			if len(r.params) > 0 && r.params[0] == "strict" {
				switch value.(type) {
				case int, int64, float64:
				default:
					ok = false
				}
			} else {
				ok = isNumeric(value)
			}
		case "integer":
			rule = "integer"
			if len(r.params) > 0 && r.params[0] == "strict" {
				switch value.(type) {
				case int, int64:
				default:
					ok = false
				}
			} else {
				ok = validInteger(value)
			}
		case "boolean":
			rule = "boolean"
			switch t := value.(type) {
			case bool:
			case int64:
				ok = t == 0 || t == 1
			case json.Number:
				ok = t.String() == "0" || t.String() == "1"
			case string:
				ok = t == "0" || t == "1"
			default:
				ok = false
			}
		case "array", "list":
			rule = "array"
			_, ok = isList(value)
			if r.name == "list" {
				rule = "list"
				_, ok = value.([]any)
			}
		case "alpha", "alphanum", "alphadash":
			rule = map[string]string{"alpha": "alpha", "alphanum": "alpha_num", "alphadash": "alpha_dash"}[r.name]
			ascii := len(r.params) > 0 && r.params[0] == "ascii"
			if r.name == "alpha" {
				re := alphaRe
				if ascii {
					re = alphaASCII
				}
				ok = isString && re.MatchString(str)
				break
			}
			if !isString && !isNumeric(value) {
				ok = false
				break
			}
			s, _ := phpCast(value)
			re := map[bool]*regexp.Regexp{false: alphaNumRe, true: alphaNumASCII}[ascii]
			if r.name == "alphadash" {
				re = map[bool]*regexp.Regexp{false: alphaDashRe, true: alphaDashASC}[ascii]
			}
			ok = re.MatchString(s)
		case "digits":
			if len(r.params) != 1 {
				return ErrUnsupportedRule
			}
			rule, params = "digits", map[string]string{"digits": r.params[0]}
			s, castOK := phpCast(value)
			want, _ := strconv.Atoi(r.params[0])
			ok = castOK && (isString || isNumeric(value)) && !nonDigit.MatchString(s) && len(s) == want
		case "digitsbetween":
			if len(r.params) != 2 {
				return ErrUnsupportedRule
			}
			rule, params = "digits_between", map[string]string{"min": r.params[0], "max": r.params[1]}
			s, castOK := phpCast(value)
			lo, _ := strconv.Atoi(r.params[0])
			hi, _ := strconv.Atoi(r.params[1])
			ok = castOK && !nonDigit.MatchString(s) && len(s) >= lo && len(s) <= hi
		case "min", "max", "size":
			if len(r.params) != 1 {
				return ErrUnsupportedRule
			}
			limit, err := strconv.ParseFloat(strings.TrimSpace(r.params[0]), 64)
			if err != nil {
				return ErrUnsupportedRule
			}
			rule, params = r.name+"."+kind, map[string]string{r.name: r.params[0]}
			n := size()
			switch r.name {
			case "min":
				ok = n >= limit
			case "max":
				ok = n <= limit
			default:
				ok = n == limit
			}
		case "between":
			if len(r.params) != 2 {
				return ErrUnsupportedRule
			}
			lo, err1 := strconv.ParseFloat(strings.TrimSpace(r.params[0]), 64)
			hi, err2 := strconv.ParseFloat(strings.TrimSpace(r.params[1]), 64)
			if err1 != nil || err2 != nil {
				return ErrUnsupportedRule
			}
			rule, params = "between."+kind, map[string]string{"min": r.params[0], "max": r.params[1]}
			n := size()
			ok = n >= lo && n <= hi
		case "email":
			for _, p := range r.params {
				if p != "rfc" {
					return ErrUnsupportedRule
				}
			}
			rule = "email"
			ok = isString && laravel.ValidEmail(str)
		case "url":
			rule = "url"
			ok = laravel.IsURL(value, r.params...)
		case "in", "notin":
			if _, isArr := isList(value); isArr {
				rule, ok = "in", r.name == "notin"
				break
			}
			s, castOK := phpCast(value)
			if !castOK {
				return ErrUnsupportedRule
			}
			found := looseInArray(s, r.params)
			if r.name == "in" {
				rule, ok = "in", found
			} else {
				rule, ok = "not_in", !found
			}
		case "regex", "notregex":
			if len(r.params) != 1 {
				return ErrUnsupportedRule
			}
			re, err := pcre(r.params[0])
			if err != nil {
				return err
			}
			rule = map[string]string{"regex": "regex", "notregex": "not_regex"}[r.name]
			if !isString && !isNumeric(value) {
				ok = false
				break
			}
			s, _ := phpCast(value)
			ok = re.MatchString(s) == (r.name == "regex")
		case "startswith", "endswith", "doesntstartwith", "doesntendwith":
			if _, isArr := isList(value); isArr {
				return ErrUnsupportedRule
			}
			s, castOK := phpCast(value)
			if !castOK {
				return ErrUnsupportedRule
			}
			match := false
			for _, p := range r.params {
				if p == "" {
					continue
				}
				if (strings.Contains(r.name, "start") && strings.HasPrefix(s, p)) || (strings.Contains(r.name, "end") && strings.HasSuffix(s, p)) {
					match = true
				}
			}
			rule = map[string]string{"startswith": "starts_with", "endswith": "ends_with", "doesntstartwith": "doesnt_start_with", "doesntendwith": "doesnt_end_with"}[r.name]
			params = map[string]string{"values": strings.Join(r.params, ", ")}
			ok = match == !strings.HasPrefix(r.name, "doesnt")
		case "lowercase":
			rule, ok = "lowercase", isString && strings.ToLower(str) == str
		case "uppercase":
			rule, ok = "uppercase", isString && strings.ToUpper(str) == str
		case "uuid":
			if len(r.params) > 0 {
				return ErrUnsupportedRule
			}
			rule, ok = "uuid", isString && uuidRe.MatchString(str)
		case "ulid":
			rule, ok = "ulid", isULID(value)
		case "ip", "ipv4", "ipv6":
			rule = r.name
			ip := net.ParseIP(str)
			ok = isString && ip != nil && !strings.Contains(str, "%")
			if ok && r.name == "ipv4" {
				ok = ip.To4() != nil && !strings.Contains(str, ":")
			}
			if ok && r.name == "ipv6" {
				ok = strings.Contains(str, ":")
			}
		case "json":
			rule = "json"
			s, castOK := phpCast(value)
			if _, isArr := isList(value); isArr || !castOK {
				ok = false
			} else {
				ok = json.Valid([]byte(s))
			}
		default:
			return ErrUnsupportedRule
		}
		if !ok {
			fail(rule, params)
		}
	}
	return nil
}
