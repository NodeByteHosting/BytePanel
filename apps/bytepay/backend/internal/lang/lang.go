package lang

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed translations.json
var raw []byte

type key int

const localeKey key = 0

var (
	catalog     map[string]map[string]any
	headerShape = regexp.MustCompile(`^[a-z]{2}(?:[_-][A-Za-z]{2})?$`)
	Default     = "en"
	Fallback    = "en"
)

func init() {
	if err := json.Unmarshal(raw, &catalog); err != nil {
		panic("lang: translations.json is invalid: " + err.Error())
	}
}

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(WithLocale(r.Context(), Resolve(r.Header.Get("X-Panel-Locale")))))
	})
}

func Resolve(header string) string {
	if !headerShape.MatchString(header) {
		return Default
	}
	locale := strings.ReplaceAll(header, "-", "_")
	for _, candidate := range []string{locale, locale[:2]} {
		if _, ok := catalog[candidate]; ok {
			return candidate
		}
	}
	return Default
}

func WithLocale(ctx context.Context, locale string) context.Context {
	return context.WithValue(ctx, localeKey, locale)
}

func Locale(ctx context.Context) string {
	if locale, ok := ctx.Value(localeKey).(string); ok {
		return locale
	}
	return Default
}

func T(ctx context.Context, key string, replace map[string]string) string {
	line, ok := lookup(Locale(ctx), key)
	if !ok {
		line, ok = lookup(Fallback, key)
	}
	if !ok {
		line = key
	}
	return Replace(line, replace)
}

func Replace(line string, replace map[string]string) string {
	if len(replace) == 0 {
		return line
	}
	pairs := map[string]string{}
	for k, value := range replace {
		pairs[":"+ucfirst(k)] = ucfirst(value)
		pairs[":"+strings.ToUpper(k)] = strings.ToUpper(value)
		pairs[":"+k] = value
	}
	keys := make([]string, 0, len(pairs))
	for k := range pairs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	args := make([]string, 0, len(keys)*2)
	for _, k := range keys {
		args = append(args, k, pairs[k])
	}
	return strings.NewReplacer(args...).Replace(line)
}

func lookup(locale, key string) (string, bool) {
	files, ok := catalog[locale]
	if !ok {
		return "", false
	}
	if jsonLines, ok := files["_json"].(map[string]any); ok {
		if line, ok := jsonLines[key].(string); ok {
			return line, true
		}
	}

	parts := strings.Split(key, ".")
	var node any = map[string]any(files)
	for _, part := range parts {
		m, ok := node.(map[string]any)
		if !ok {
			return "", false
		}
		node, ok = m[part]
		if !ok {
			return "", false
		}
	}
	line, ok := node.(string)
	return line, ok
}

func ucfirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}
