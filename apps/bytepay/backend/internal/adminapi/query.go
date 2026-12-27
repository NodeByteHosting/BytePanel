package adminapi

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type badRequest struct{ message string }

func (e *badRequest) Error() string { return e.message }

var phpNumeric = regexp.MustCompile(`^\s*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?\s*$`)

func clean(v string) (string, bool) {
	v = strings.Trim(v, " \t\n\r\x00\x0B")
	return v, v != ""
}

func scalar(q url.Values, key string) (string, bool) {
	values, ok := q[key]
	if !ok || len(values) == 0 {
		return "", false
	}
	return clean(values[len(values)-1])
}

func bracketed(q url.Values, key string) (map[string]string, []string, bool) {
	out := map[string]string{}
	var order []string
	prefix := key + "["
	found := false
	for name, values := range q {
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, "]") {
			continue
		}
		found = true
		field := name[len(prefix) : len(name)-1]
		if field == "" || strings.ContainsAny(field, "[]") {
			continue
		}
		v := ""
		if len(values) > 0 {
			v = values[len(values)-1]
		}
		if _, seen := out[field]; !seen {
			order = append(order, field)
		}
		out[field] = v
	}
	return out, order, found
}

func orderedKeys(raw string, key string) []string {
	var names []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, "&") {
		name, _, _ := strings.Cut(part, "=")
		decoded, err := url.QueryUnescape(name)
		if err != nil {
			continue
		}
		prefix := key + "["
		if strings.HasPrefix(decoded, prefix) && strings.HasSuffix(decoded, "]") {
			field := decoded[len(prefix) : len(decoded)-1]
			if field != "" && !strings.ContainsAny(field, "[]") && !seen[field] {
				seen[field] = true
				names = append(names, field)
			}
		}
	}
	return names
}

func list(raw string, ok bool) []string {
	if !ok {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part != "" && part != "0" {
			out = append(out, part)
		}
	}
	return out
}

func expandIncludes(allowed []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, include := range allowed {
		parts := strings.Split(include, ".")
		for i := range parts {
			path := strings.Join(parts[:i+1], ".")
			add(path)
			if i == 0 {
				add(path + "Count")
				add(path + "Exists")
			}
		}
	}
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

type filter struct {
	column string
	values []string
	all    bool
}

type query struct {
	includes []string
	filters  []filter
	sorts    [][2]string
	fields   map[string][]string
}

func parseFields(r *http.Request) (map[string][]string, error) {
	q := r.URL.Query()
	if _, ok := q["fields"]; ok {
		if _, has := scalar(q, "fields"); has {
			return nil, &badRequest{"The fields parameter must be an array of resource types."}
		}
	}
	fields, _, _ := bracketed(q, "fields")
	out := map[string][]string{}
	for name, raw := range fields {
		var keep []string
		if v, ok := clean(raw); ok {
			for _, f := range strings.Split(v, ",") {
				if f != "" {
					keep = append(keep, f)
				}
			}
		}
		out[name] = keep
	}
	return out, nil
}

func parseIncludes(r *http.Request, allowed []string) ([]string, error) {
	raw, ok := scalar(r.URL.Query(), "include")
	requested := list(raw, ok)
	names := expandIncludes(allowed)
	var unknown []string
	for _, inc := range requested {
		if !contains(names, inc) {
			unknown = append(unknown, inc)
		}
	}
	if len(unknown) > 0 {
		message := "Requested include(s) `" + strings.Join(unknown, ", ") + "` are not allowed. "
		if len(names) > 0 {
			message += "Allowed include(s) are `" + strings.Join(names, ", ") + "`."
		} else {
			message += "There are no allowed includes."
		}
		return nil, &badRequest{message}
	}
	return requested, nil
}

func parseQuery(r *http.Request, allowedFilters, allowedIncludes, allowedSorts []string) (*query, error) {
	q := r.URL.Query()
	out := &query{}

	if allowedFilters != nil {
		values, _, _ := bracketed(q, "filter")
		names := orderedKeys(r.URL.RawQuery, "filter")
		var unknown []string
		for _, name := range names {
			if !contains(allowedFilters, name) {
				unknown = append(unknown, name)
			}
		}
		if len(unknown) > 0 {
			return nil, &badRequest{"Requested filter(s) `" + strings.Join(unknown, ", ") + "` are not allowed. Allowed filter(s) are `" + strings.Join(allowedFilters, ", ") + "`."}
		}
		for _, name := range allowedFilters {
			raw, requested := values[name]
			if !requested {
				continue
			}
			v, present := clean(raw)
			if !present {
				continue
			}
			f := filter{column: name}
			switch {
			case strings.Contains(v, ","):
				for _, part := range strings.Split(v, ",") {
					if part != "" {
						f.values = append(f.values, part)
					}
				}
				if len(f.values) == 0 {
					continue
				}
			case v == "true":
				f.values = []string{"1"}
			case v == "false":
				f.values = []string{""}
			default:
				f.values = []string{v}
			}
			out.filters = append(out.filters, f)
		}
	}

	includes, err := parseIncludes(r, allowedIncludes)
	if err != nil {
		return nil, err
	}
	out.includes = includes

	if allowedSorts != nil {
		raw, ok := scalar(q, "sort")
		var unknown []string
		for _, s := range list(raw, ok) {
			name := strings.TrimLeft(s, "-")
			if !contains(allowedSorts, name) {
				unknown = append(unknown, name)
				continue
			}
			dir := "asc"
			if strings.HasPrefix(s, "-") {
				dir = "desc"
			}
			out.sorts = append(out.sorts, [2]string{name, dir})
		}
		if len(unknown) > 0 {
			return nil, &badRequest{"Requested sort(s) `" + strings.Join(unknown, ", ") + "` is not allowed. Allowed sort(s) are `" + strings.Join(allowedSorts, ", ") + "`."}
		}
	}

	fields, err := parseFields(r)
	if err != nil {
		return nil, err
	}
	out.fields = fields
	return out, nil
}

func escapeLike(v string) string {
	return strings.NewReplacer(`\`, `\\`, `_`, `\_`, `%`, `\%`).Replace(v)
}

func (q *query) where(table string) (string, []any) {
	var clauses []string
	var args []any
	for _, f := range q.filters {
		column := "LOWER(`" + table + "`.`" + f.column + "`) LIKE ?"
		if len(f.values) == 1 {
			clauses = append(clauses, column)
			args = append(args, "%"+escapeLike(strings.ToLower(f.values[0]))+"%")
			continue
		}
		var or []string
		for _, v := range f.values {
			or = append(or, column)
			args = append(args, "%"+escapeLike(strings.ToLower(v))+"%")
		}
		clauses = append(clauses, "("+strings.Join(or, " OR ")+")")
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (q *query) orderBy() string {
	if len(q.sorts) == 0 {
		return ""
	}
	parts := make([]string, len(q.sorts))
	for i, s := range q.sorts {
		parts[i] = "`" + s[0] + "` " + s[1]
	}
	return " ORDER BY " + strings.Join(parts, ", ")
}

type page struct {
	current  int64
	perPage  float64
	perRaw   any
	limit    int64
	offset   int64
	sliceLen int64
}

var errServer = &serverError{}

type serverError struct{}

func (*serverError) Error() string { return "Server Error" }

func pagination(r *http.Request) (*page, error) {
	q := r.URL.Query()
	p := &page{current: 1, perPage: 15, perRaw: int64(15)}
	if raw, ok := scalar(q, "per_page"); ok {
		if !phpNumeric.MatchString(raw) {
			return nil, errServer
		}
		n, _ := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if n != 0 {
			p.perPage, p.perRaw = n, raw
		}
	}
	if raw, ok := scalar(q, "page"); ok {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n >= 1 {
			p.current = n
		}
	}
	p.offset = int64(float64(p.current-1) * p.perPage)
	if p.offset < 0 {
		p.offset = 0
	}
	p.limit = int64(p.perPage + 1)
	p.sliceLen = int64(p.perPage)
	return p, nil
}
