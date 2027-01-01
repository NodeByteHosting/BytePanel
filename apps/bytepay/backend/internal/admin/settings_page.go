package admin

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/mail"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

//go:embed settings_definitions.json
var settingsDefinitionsJSON []byte

type settingOptions struct {
	Sequential bool              `json:"sequential"`
	Pairs      []json.RawMessage `json:"pairs"`
	Currencies bool              `json:"currencies"`
}

type settingDef struct {
	Name         string          `json:"name"`
	Type         string          `json:"type"`
	Label        string          `json:"label"`
	Description  *string         `json:"description"`
	Placeholder  *string         `json:"placeholder"`
	Prefix       *string         `json:"prefix"`
	Suffix       *string         `json:"suffix"`
	DatabaseType string          `json:"database_type"`
	Multiple     bool            `json:"multiple"`
	Live         bool            `json:"live"`
	Encrypted    bool            `json:"encrypted"`
	Required     json.RawMessage `json:"required"`
	Disabled     json.RawMessage `json:"disabled"`
	Default      json.RawMessage `json:"default"`
	Options      *settingOptions `json:"options"`
	Validation   json.RawMessage `json:"validation"`
}

type settingsGroup struct {
	Key      string       `json:"key"`
	Headline string       `json:"headline"`
	Fields   []settingDef `json:"fields"`
}

var settingsGroups = func() []settingsGroup {
	var groups []settingsGroup
	if err := json.Unmarshal(settingsDefinitionsJSON, &groups); err != nil {
		panic(err)
	}
	return groups
}()

var hiddenSettingsGroups = []string{"theme"}

var settingRequiredWhen = map[string]func(get func(string) any) bool{
	"captcha_site_key":     captchaEnabled,
	"captcha_secret":       captchaEnabled,
	"mail_host":            mailEnabled,
	"mail_port":            mailEnabled,
	"mail_username":        mailEnabled,
	"mail_password":        mailEnabled,
	"mail_from_address":    mailEnabled,
	"mail_from_name":       mailEnabled,
	"mail_header":          mailEnabled,
	"mail_footer":          mailEnabled,
	"mail_css":             mailEnabled,
	"ticket_mail_host":     ticketPiping,
	"ticket_mail_port":     ticketPiping,
	"ticket_mail_email":    ticketPiping,
	"ticket_mail_password": ticketPiping,
}

func captchaEnabled(get func(string) any) bool {
	v := get("captcha")
	return phpTruthy(v) && !(phpLooseString(v) == "disabled")
}

func mailEnabled(get func(string) any) bool { return !phpTruthy(get("mail_disable")) }

func ticketPiping(get func(string) any) bool { return phpTruthy(get("ticket_mail_piping")) }

var secretSettingName = regexp.MustCompile(`(?i)secret|password|passwd|token|private|api_?key|apikey|webhook_?key`)

func (d settingDef) secret() bool {
	return d.Type == "password" || d.Encrypted || secretSettingName.MatchString(d.Name)
}

func (d settingDef) defaultValue() any {
	if len(d.Default) == 0 {
		return nil
	}
	value, _ := phpstr.DecodeJSON(string(d.Default))
	return value
}

func (d settingDef) flag(key string, values map[string]any) bool {
	raw := d.Required
	if key == "disabled" {
		raw = d.Disabled
	}
	if len(raw) == 0 {
		return false
	}
	if string(raw) == "true" {
		return true
	}
	if string(raw) == "false" {
		return false
	}
	if key == "required" {
		if when, ok := settingRequiredWhen[d.Name]; ok {
			return when(func(name string) any { return values[name] })
		}
		return true
	}
	return false
}

func (d settingDef) multiple() bool {
	return d.Type == "tags" || (d.Type == "select" && d.Multiple)
}

func visibleSettingsGroups() []settingsGroup {
	var out []settingsGroup
	for _, g := range settingsGroups {
		if slices.Contains(hiddenSettingsGroups, g.Key) || len(g.Fields) == 0 {
			continue
		}
		out = append(out, g)
	}
	return out
}

type settingOption struct{ value, label string }

func (h *Handlers) settingOptions(ctx context.Context, d settingDef) ([]settingOption, error) {
	if d.Options == nil {
		return nil, nil
	}
	if d.Options.Currencies {
		var out []settingOption
		err := h.each(ctx, "select `code` from `currencies`", nil, func(rows *sql.Rows) error {
			var code string
			if err := rows.Scan(&code); err != nil {
				return err
			}
			out = append(out, settingOption{code, code})
			return nil
		})
		return out, err
	}
	out := make([]settingOption, 0, len(d.Options.Pairs))
	for _, raw := range d.Options.Pairs {
		var pair []json.RawMessage
		if err := json.Unmarshal(raw, &pair); err != nil || len(pair) != 2 {
			continue
		}
		var key string
		json.Unmarshal(pair[0], &key)
		label, _ := phpstr.DecodeJSON(string(pair[1]))
		if obj, ok := label.(phpstr.OrderedObject); ok {
			value, _ := laravel.Field(obj, "value")
			text, has := laravel.Field(obj, "label")
			if !has || text == nil {
				text = value
			}
			out = append(out, settingOption{phpLooseString(value), phpLooseString(text)})
			continue
		}
		text := phpLooseString(label)
		if d.Options.Sequential {
			out = append(out, settingOption{text, text})
		} else {
			out = append(out, settingOption{key, text})
		}
	}
	return out, nil
}

func (h *Handlers) currentSettings(ctx context.Context, defs []settingDef) map[string]any {
	values := map[string]any{}
	for _, d := range defs {
		if value, ok := h.settings.Get(ctx, d.Name); ok {
			values[d.Name] = value
		} else {
			values[d.Name] = d.defaultValue()
		}
	}
	return values
}

func phpTruthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case int64:
		return t != 0
	case float64:
		return t != 0
	case json.Number:
		f, _ := t.Float64()
		return f != 0 || (t.String() != "0" && !strings.HasPrefix(t.String(), "0") && t.String() != "")
	case string:
		return t != "" && t != "0"
	case []any:
		return len(t) > 0
	case phpstr.OrderedObject:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	}
	return true
}

func phpLooseString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case bool:
		if t {
			return "1"
		}
		return ""
	case string:
		return t
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'G', 14, 64)
	case json.Number:
		return t.String()
	}
	return "Array"
}

func phpFilled(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(t) != ""
	case []any:
		return len(t) > 0
	case phpstr.OrderedObject:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	}
	return true
}

func filterBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case nil:
		return false
	case []any, phpstr.OrderedObject, map[string]any:
		return false
	}
	switch strings.ToLower(strings.TrimSpace(phpLooseString(v))) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

func listOf(v any) ([]any, bool) {
	switch t := v.(type) {
	case []any:
		return t, true
	case phpstr.OrderedObject:
		out := make([]any, len(t))
		for i, kv := range t {
			out[i] = kv.Value
		}
		return out, true
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		out := make([]any, len(keys))
		for i, k := range keys {
			out[i] = t[k]
		}
		return out, true
	}
	return nil, false
}

func presentedType(t string) string {
	switch t {
	case "markdown":
		return "textarea"
	case "text", "password", "email", "number", "textarea", "select", "checkbox", "tags", "color", "time", "placeholder":
		return t
	}
	return "unsupported"
}

func presentSettingValue(kind string, d settingDef, value any) any {
	if value == nil {
		value = d.defaultValue()
	}
	if kind == "checkbox" {
		return filterBool(value)
	}
	if kind == "tags" || (kind == "select" && d.Multiple) {
		var list []any
		if s, ok := value.(string); ok {
			decoded, ok := phpstr.DecodeJSON(s)
			if l, isList := listOf(decoded); ok && isList {
				list = l
			} else if phpTruthy(s) {
				list = []any{s}
			}
		} else if l, ok := listOf(value); ok {
			list = l
		} else if value != nil {
			list = []any{value}
		}
		out := make([]any, len(list))
		for i, item := range list {
			out[i] = phpLooseString(item)
		}
		return out
	}
	switch value.(type) {
	case string, bool, int64, int, float64, json.Number:
		return phpLooseString(value)
	}
	return nil
}

func optionalString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func (h *Handlers) presentSettingFields(ctx context.Context, defs []settingDef, values map[string]any) ([]any, error) {
	out := make([]any, 0, len(defs))
	for _, d := range defs {
		kind := presentedType(d.Type)
		options := []any{}
		if kind == "select" {
			list, err := h.settingOptions(ctx, d)
			if err != nil {
				return nil, err
			}
			for _, o := range list {
				options = append(options, phpstr.OrderedObject{{Key: "value", Value: o.value}, {Key: "label", Value: o.label}})
			}
		}
		secret := d.secret()
		value := values[d.Name]
		var shown any
		if !secret {
			shown = presentSettingValue(kind, d, value)
		}
		out = append(out, phpstr.OrderedObject{
			{Key: "name", Value: d.Name},
			{Key: "type", Value: kind},
			{Key: "label", Value: d.Label},
			{Key: "description", Value: optionalString(d.Description)},
			{Key: "placeholder", Value: optionalString(d.Placeholder)},
			{Key: "required", Value: d.flag("required", values)},
			{Key: "multiple", Value: d.Multiple},
			{Key: "live", Value: d.Live},
			{Key: "disabled", Value: d.flag("disabled", values)},
			{Key: "prefix", Value: optionalString(d.Prefix)},
			{Key: "suffix", Value: optionalString(d.Suffix)},
			{Key: "options", Value: options},
			{Key: "secret", Value: secret},
			{Key: "has_value", Value: phpFilled(value)},
			{Key: "value", Value: shown},
		})
	}
	return out, nil
}

func (h *Handlers) settingsIndex(ctx context.Context, saved map[string]any) (phpstr.OrderedObject, error) {
	groups := []any{}
	for _, g := range visibleSettingsGroups() {
		values := h.currentSettings(ctx, g.Fields)
		for k, v := range saved {
			if _, ok := values[k]; ok {
				values[k] = v
			}
		}
		fields, err := h.presentSettingFields(ctx, g.Fields, values)
		if err != nil {
			return nil, err
		}
		groups = append(groups, phpstr.OrderedObject{{Key: "key", Value: g.Key}, {Key: "label", Value: g.Headline}, {Key: "fields", Value: fields}})
	}
	return phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{
		{Key: "groups", Value: groups},
		{Key: "can_update", Value: can(ctx, "admin.settings.update")},
	}}}, nil
}

func (h *Handlers) Settings(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.settings.view") {
		return
	}
	body, err := h.settingsIndex(r.Context(), nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, body)
}

func settingRules(d settingDef) []string {
	if len(d.Validation) == 0 {
		return nil
	}
	var rules []string
	var text string
	if json.Unmarshal(d.Validation, &text) == nil {
		rules = strings.Split(text, "|")
	} else {
		var list []any
		json.Unmarshal(d.Validation, &list)
		for _, item := range list {
			if s, ok := item.(string); ok {
				rules = append(rules, s)
			}
		}
	}
	var out []string
	for _, rule := range rules {
		if strings.HasPrefix(rule, "required") || rule == "nullable" {
			continue
		}
		out = append(out, rule)
	}
	return out
}

var errUnsupportedSettingRule = errors.New("unsupported setting validation rule")

func pcrePattern(rule string) (*regexp.Regexp, error) {
	if len(rule) < 2 {
		return nil, errUnsupportedSettingRule
	}
	delim := rule[0]
	end := strings.LastIndexByte(rule, delim)
	if end <= 0 {
		return nil, errUnsupportedSettingRule
	}
	flags := rule[end+1:]
	prefix := ""
	for _, f := range flags {
		switch f {
		case 'i', 'm', 's':
			prefix += string(f)
		case 'u':
		default:
			return nil, errUnsupportedSettingRule
		}
	}
	pattern := rule[1:end]
	if prefix != "" {
		pattern = "(?" + prefix + ")" + pattern
	}
	return regexp.Compile(pattern)
}

func isPHPArray(v any) bool {
	switch v.(type) {
	case []any, phpstr.OrderedObject, map[string]any:
		return true
	}
	return false
}

func isPHPNumeric(v any) bool {
	switch t := v.(type) {
	case int64, int, float64, json.Number:
		return true
	case string:
		return phpNumericString.MatchString(t)
	}
	return false
}

var phpNumericString = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?[ \t\n\r\v\f]*$`)

func (h *Handlers) validateSettingFields(ctx context.Context, errs *validate.Errors, defs []settingDef, values, stored map[string]any) error {
	var wildcards []string
	defer func() {
		for _, field := range wildcards {
			errs.AddWildcard(field, "in", nil)
		}
	}()
	for _, d := range defs {
		if d.Type == "placeholder" || d.Type == "file" {
			continue
		}
		key := "settings." + d.Name
		label := strings.ToLower(d.Label)
		multiple := d.multiple()
		keepsSecret := d.secret() && phpFilled(stored[d.Name])
		required := d.flag("required", values) && !keepsSecret && d.Type != "checkbox"
		options, err := h.settingOptions(ctx, d)
		if err != nil {
			return err
		}
		allowed := make([]string, len(options))
		for i, o := range options {
			allowed[i] = o.value
		}
		value, present := values[d.Name]
		if required {
			empty := !present || value == nil
			if s, ok := value.(string); ok && strings.TrimSpace(s) == "" {
				empty = true
			}
			if l, ok := listOf(value); ok && len(l) == 0 {
				empty = true
			}
			if empty {
				errs.AddNamed(key, label, "required", nil)
				continue
			}
		} else if value == nil {
			continue
		}
		if s, ok := value.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		switch {
		case d.Type == "checkbox":
			ok := false
			switch t := value.(type) {
			case bool:
				ok = true
			case int64:
				ok = t == 0 || t == 1
			case json.Number:
				ok = t.String() == "0" || t.String() == "1"
			case string:
				ok = t == "0" || t == "1"
			}
			if !ok {
				errs.AddNamed(key, label, "boolean", nil)
			}
		case d.Type == "number":
			if !isPHPNumeric(value) {
				errs.AddNamed(key, label, "numeric", nil)
			}
		case d.Type == "email":
			s, ok := value.(string)
			if !ok || !laravel.ValidEmail(s) {
				errs.AddNamed(key, label, "email", nil)
			}
		case multiple:
			if !isPHPArray(value) {
				errs.AddNamed(key, label, "array", nil)
			}
		case d.Type == "select":
			if _, ok := value.(string); !ok {
				errs.AddNamed(key, label, "string", nil)
			}
			if isPHPArray(value) || !slices.Contains(allowed, phpLooseString(value)) {
				errs.AddNamed(key, label, "in", nil)
			}
		default:
			s, ok := value.(string)
			if !ok {
				errs.AddNamed(key, label, "string", nil)
			} else if utf8.RuneCountInString(s) > 65535 {
				errs.AddNamed(key, label, "max.string", map[string]string{"max": "65535"})
			}
		}
		for _, rule := range settingRules(d) {
			name, param, _ := strings.Cut(rule, ":")
			switch name {
			case "in":
				if isPHPArray(value) || !slices.Contains(strings.Split(param, ","), phpLooseString(value)) {
					errs.AddNamed(key, label, "in", nil)
				}
			case "url":
				var protocols []string
				if param != "" {
					protocols = strings.Split(param, ",")
				}
				if !laravel.IsURL(value, protocols...) {
					errs.AddNamed(key, label, "url", nil)
				}
			case "string":
				if _, ok := value.(string); !ok {
					errs.AddNamed(key, label, "string", nil)
				}
			case "integer":
				if _, ok := lgInteger(value); !ok {
					errs.AddNamed(key, label, "integer", nil)
				}
			case "numeric":
				if !isPHPNumeric(value) {
					errs.AddNamed(key, label, "numeric", nil)
				}
			case "json":
				if !validJSONValue(value) {
					errs.AddNamed(key, label, "json", nil)
				}
			case "min", "max":
				limit, _ := strconv.ParseFloat(param, 64)
				numericRule := d.Type == "number" || slices.Contains(settingRules(d), "integer") || slices.Contains(settingRules(d), "numeric")
				var size float64
				kind := "string"
				if n, ok := numericValue(value); ok && numericRule {
					size, kind = n, "numeric"
				} else if list, ok := listOf(value); ok {
					size, kind = float64(len(list)), "array"
				} else {
					size = float64(utf8.RuneCountInString(phpLooseString(value)))
				}
				if (name == "min" && size < limit) || (name == "max" && size > limit) {
					errs.AddNamed(key, label, name+"."+kind, map[string]string{name: param})
				}
			case "regex":
				re, err := pcrePattern(param)
				if err != nil {
					return err
				}
				_, isString := value.(string)
				if (!isString && !isPHPNumeric(value)) || !re.MatchString(phpLooseString(value)) {
					errs.AddNamed(key, label, "regex", nil)
				}
			default:
				return errUnsupportedSettingRule
			}
		}
		if d.Type == "select" && multiple {
			if list, ok := listOf(value); ok {
				for i, item := range list {
					if isPHPArray(item) || !slices.Contains(allowed, phpLooseString(item)) {
						wildcards = append(wildcards, key+"."+strconv.Itoa(i))
					}
				}
			}
		}
	}
	return nil
}

func sameSetting(d settingDef, next, old any) bool {
	if d.DatabaseType == "boolean" || d.Type == "checkbox" {
		return filterBool(next) == filterBool(old)
	}
	if isPHPArray(next) || isPHPArray(old) {
		decode := func(v any) []any {
			if s, ok := v.(string); ok {
				decoded, ok := phpstr.DecodeJSON(s)
				if l, isList := listOf(decoded); ok && isList {
					return l
				}
				return []any{}
			}
			if l, ok := listOf(v); ok {
				return l
			}
			if v == nil {
				return []any{}
			}
			return []any{v}
		}
		a, b := decode(next), decode(old)
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if !phpLooseEqual(a[i], b[i]) {
				return false
			}
		}
		return true
	}
	return phpLooseString(next) == phpLooseString(old)
}

func phpLooseEqual(a, b any) bool {
	if isPHPArray(a) || isPHPArray(b) {
		la, okA := listOf(a)
		lb, okB := listOf(b)
		if !okA || !okB || len(la) != len(lb) {
			return false
		}
		for i := range la {
			if !phpLooseEqual(la[i], lb[i]) {
				return false
			}
		}
		return true
	}
	if a == nil || b == nil {
		return !phpTruthy(a) && !phpTruthy(b) && (a == nil || phpLooseString(a) == "") && (b == nil || phpLooseString(b) == "")
	}
	_, boolA := a.(bool)
	_, boolB := b.(bool)
	if boolA || boolB {
		return phpTruthy(a) == phpTruthy(b)
	}
	if isPHPNumeric(a) && isPHPNumeric(b) {
		fa, _ := strconv.ParseFloat(strings.TrimSpace(phpLooseString(a)), 64)
		fb, _ := strconv.ParseFloat(strings.TrimSpace(phpLooseString(b)), 64)
		return fa == fb
	}
	return phpLooseString(a) == phpLooseString(b)
}

func storableSetting(v any) any {
	switch t := v.(type) {
	case []any, phpstr.OrderedObject, map[string]any:
		list, _ := listOf(t)
		return phpstr.JSONEncode(list)
	case bool:
		if t {
			return "1"
		}
		return "0"
	}
	return v
}

type savedSetting struct {
	value     any
	auditable any
}

func (h *Handlers) settingValue(value any, kind string, encrypted bool) (savedSetting, error) {
	if encrypted {
		cipher, err := h.settings.Encrypt(phpLooseString(value))
		if err != nil {
			return savedSetting{}, err
		}
		return savedSetting{value: cipher, auditable: phpLooseString(value)}, nil
	}
	switch kind {
	case "boolean":
		b := phpTruthy(value)
		return savedSetting{value: boolInt(b), auditable: b}, nil
	case "integer":
		n := settingIntCast(value)
		return savedSetting{value: n, auditable: n}, nil
	case "float":
		f, _ := strconv.ParseFloat(strings.TrimSpace(phpLooseString(value)), 64)
		return savedSetting{value: phpLooseString(f), auditable: phpstr.Float(f)}, nil
	case "array":
		if s, ok := value.(string); ok {
			if decoded, ok := phpstr.DecodeJSON(s); ok && decoded != nil {
				return savedSetting{value: s, auditable: s}, nil
			}
		}
		encoded := phpstr.JSONEncode(value)
		return savedSetting{value: encoded, auditable: encoded}, nil
	}
	if n, ok := value.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return savedSetting{value: i, auditable: i}, nil
		}
		f, _ := n.Float64()
		return savedSetting{value: phpLooseString(f), auditable: phpstr.Float(f)}, nil
	}
	return savedSetting{value: value, auditable: value}, nil
}

func settingIntCast(v any) int64 {
	switch t := v.(type) {
	case bool:
		if t {
			return 1
		}
		return 0
	case int64:
		return t
	case float64:
		return int64(t)
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		f, _ := t.Float64()
		return int64(f)
	case string:
		s := strings.TrimLeft(t, " \t\n\r\v\f")
		end := 0
		for end < len(s) && (s[end] >= '0' && s[end] <= '9' || (end == 0 && (s[end] == '-' || s[end] == '+'))) {
			end++
		}
		n, _ := strconv.ParseInt(s[:end], 10, 64)
		return n
	}
	return 0
}

func redactRight(v any) string {
	s := phpLooseString(v)
	total := len(s)
	tenth := int(math.Ceil(float64(total) / 10))
	length := 1
	if total > tenth {
		length = total - tenth
	}
	keep := total - length
	if keep < 0 {
		keep = 0
	}
	return s[:keep] + strings.Repeat("#", total-keep)
}

type storedSetting struct {
	id        int64
	value     sql.NullString
	kind      string
	encrypted bool
}

func (h *Handlers) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.settings.update") {
		return
	}
	ctx := r.Context()
	var group *settingsGroup
	for _, g := range visibleSettingsGroups() {
		if g.Key == r.PathValue("group") {
			g := g
			group = &g
		}
	}
	if group == nil {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return
	}
	var editable []settingDef
	for _, d := range group.Fields {
		if d.Type != "placeholder" && d.Type != "file" {
			editable = append(editable, d)
		}
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	submittedRaw, present := laravel.Field(input, "settings")
	if !present {
		errs.Add("settings", "present", nil)
	} else if submittedRaw != nil && !isPHPArray(submittedRaw) {
		errs.Add("settings", "array", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	submitted, ok := submittedRaw.(phpstr.OrderedObject)
	if !ok {
		if list, isList := submittedRaw.([]any); isList {
			for i, item := range list {
				submitted = append(submitted, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
			}
		} else {
			h.fail(w, errors.New("settings payload is null"))
			return
		}
	}
	current := h.currentSettings(ctx, editable)
	values := map[string]any{}
	for k, v := range current {
		values[k] = v
	}
	for _, kv := range submitted {
		var def *settingDef
		for i := range editable {
			if editable[i].Name == kv.Key {
				def = &editable[i]
			}
		}
		if def == nil {
			continue
		}
		if def.secret() && (kv.Value == nil || kv.Value == "") && phpFilled(current[kv.Key]) {
			continue
		}
		values[kv.Key] = kv.Value
	}
	if err := h.validateSettingFields(ctx, errs, editable, values, current); errors.Is(err, errUnsupportedSettingRule) {
		reqctx.ToLaravel(w, r)
		return
	} else if err != nil {
		h.fail(w, err)
		return
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	names := make([]any, len(editable))
	for i, d := range editable {
		names[i] = d.Name
	}
	stored := map[string]storedSetting{}
	err := h.each(ctx, "SELECT id, `key`, value, type, encrypted FROM settings WHERE settingable_type IS NULL AND `key` IN ("+placeholders(len(names))+") ORDER BY id", names, func(rows *sql.Rows) error {
		var s storedSetting
		var key string
		var kind sql.NullString
		if err := rows.Scan(&s.id, &key, &s.value, &kind, &s.encrypted); err != nil {
			return err
		}
		s.kind = kind.String
		stored[key] = s
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	now := time.Now().In(h.location).Truncate(time.Second)
	changed := false
	configured := map[string]any{}
	for _, d := range editable {
		next := values[d.Name]
		if sameSetting(d, next, current[d.Name]) {
			continue
		}
		kind := d.DatabaseType
		if kind == "" {
			kind = "string"
		}
		saved, err := h.settingValue(storableSetting(next), kind, d.Encrypted)
		if err != nil {
			h.fail(w, err)
			return
		}
		configured[d.Name] = configuredSetting(storableSetting(next), saved.value, kind, d.Encrypted)
		redact := func(v any) any {
			if d.Encrypted {
				return redactRight(v)
			}
			return v
		}
		if s, ok := stored[d.Name]; ok {
			oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
			sets := []string{}
			args := []any{}
			var original any
			if s.value.Valid {
				original = s.value.String
			}
			if !settingOriginalEquivalent(saved.value, original) {
				oldValues = append(oldValues, phpstr.KeyValue{Key: "value", Value: redact(h.auditOriginal(original, s.encrypted))})
				newValues = append(newValues, phpstr.KeyValue{Key: "value", Value: redact(saved.auditable)})
				sets = append(sets, "value = ?")
				args = append(args, saved.value)
			}
			if s.kind != kind {
				oldValues = append(oldValues, phpstr.KeyValue{Key: "type", Value: s.kind})
				newValues = append(newValues, phpstr.KeyValue{Key: "type", Value: kind})
				sets = append(sets, "type = ?")
				args = append(args, kind)
			}
			if s.encrypted != d.Encrypted {
				oldValues = append(oldValues, phpstr.KeyValue{Key: "encrypted", Value: boolInt(s.encrypted)})
				newValues = append(newValues, phpstr.KeyValue{Key: "encrypted", Value: d.Encrypted})
				sets = append(sets, "encrypted = ?")
				args = append(args, d.Encrypted)
			}
			if len(sets) == 0 {
				continue
			}
			sets = append(sets, "updated_at = ?")
			args = append(args, now, s.id)
			if _, err := tx.ExecContext(ctx, "UPDATE settings SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
				h.fail(w, err)
				return
			}
			if err := h.settingAudit(r, tx, audit.Entry{Event: "updated", AuditableType: settingMorph, AuditableID: s.id, Old: oldValues, New: newValues}); err != nil {
				h.fail(w, err)
				return
			}
		} else {
			res, err := tx.ExecContext(ctx, "INSERT INTO settings (`key`, settingable_type, value, type, encrypted, updated_at, created_at) VALUES (?, NULL, ?, ?, ?, ?, ?)", d.Name, saved.value, kind, d.Encrypted, now, now)
			if err != nil {
				h.fail(w, err)
				return
			}
			id, err := res.LastInsertId()
			if err != nil {
				h.fail(w, err)
				return
			}
			entry := phpstr.OrderedObject{
				{Key: "key", Value: d.Name}, {Key: "settingable_type", Value: nil}, {Key: "value", Value: redact(saved.auditable)},
				{Key: "type", Value: kind}, {Key: "encrypted", Value: d.Encrypted}, {Key: "id", Value: id},
			}
			if err := h.settingAudit(r, tx, audit.Entry{Event: "created", AuditableType: settingMorph, AuditableID: id, New: entry}); err != nil {
				h.fail(w, err)
				return
			}
		}
		changed = true
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	if changed {
		h.flushSettings(ctx)
	}
	body, err := h.settingsIndex(ctx, configured)
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, body)
}

func settingOriginalEquivalent(next, original any) bool {
	if original == nil {
		return next == nil
	}
	if next == nil {
		return false
	}
	if s, ok := next.(string); ok {
		return s == original
	}
	if isPHPNumeric(next) && isPHPNumeric(original) {
		return phpLooseString(next) == phpLooseString(original)
	}
	return false
}

func (h *Handlers) settingAudit(r *http.Request, tx *sql.Tx, e audit.Entry) error {
	query, args := audit.Row(r, h.settings.Strings(r.Context(), "trusted_proxies"), h.location, e)
	_, err := tx.ExecContext(r.Context(), query, args...)
	return err
}

func (h *Handlers) flushSettings(ctx context.Context) {
	if err := h.settings.Load(ctx); err != nil {
		h.log.Error("settings reload failed", "error", err)
	}
	if h.cache == nil {
		return
	}
	if err := h.cache.Forget(ctx, "settings"); err != nil {
		h.log.Error("settings cache flush failed", "error", err)
	}
	if err := h.cache.Forever(ctx, "illuminate:queue:restart", time.Now().Unix()); err != nil {
		h.log.Error("queue restart signal failed", "error", err)
	}
}

func (h *Handlers) WithMailer(mailer *mail.Notifier, appName string) *Handlers {
	h.mailer, h.appName = mailer, appName
	return h
}

func (h *Handlers) TestEmail(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.settings.update") {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	recipient := lookup(input, "recipient")
	switch v := recipient.value.(type) {
	case nil:
		errs.Add("recipient", "required", nil)
	case string:
		if !laravel.ValidEmail(v) {
			errs.Add("recipient", "email", nil)
		}
		if utf8.RuneCountInString(v) > 255 {
			errs.Add("recipient", "max.string", map[string]string{"max": "255"})
		}
	default:
		errs.Add("recipient", "email", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if h.mailer == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	to := recipient.text()
	if err := h.mailer.SendSystem(ctx, r, h.appName, to, "Test email from "+h.appName, "<p>This is a test email to check your mail settings are working.</p>"); err != nil {
		writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{{Key: "ok", Value: false}, {Key: "message", Value: phpstr.Limit(err.Error(), 300)}}}})
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{{Key: "ok", Value: true}, {Key: "message", Value: "Test email sent to " + to + "."}}}})
}

func (h *Handlers) auditOriginal(original any, encrypted bool) any {
	cipher, ok := original.(string)
	if !encrypted || !ok || cipher == "" {
		return original
	}
	plain, err := h.settings.Decrypt(cipher)
	if err != nil {
		return nil
	}
	return plain
}

func validJSONValue(v any) bool {
	switch t := v.(type) {
	case string:
		return json.Valid([]byte(t))
	case json.Number:
		return json.Valid([]byte(t.String()))
	case int64, int, float64:
		return true
	case bool:
		return t
	}
	return false
}

func configuredSetting(storable, stored any, kind string, encrypted bool) any {
	if encrypted {
		return stored
	}
	switch kind {
	case "array":
		return stored
	case "boolean":
		return phpTruthy(storable)
	case "integer":
		n, _ := strconv.ParseInt(strings.TrimSpace(phpLooseString(storable)), 10, 64)
		return n
	case "float":
		f, _ := strconv.ParseFloat(strings.TrimSpace(phpLooseString(storable)), 64)
		return f
	}
	return storable
}
