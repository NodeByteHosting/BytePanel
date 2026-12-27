package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var lookingGlassServices = []string{"game", "vps", "web"}

var testHostPattern = regexp.MustCompile(`^[A-Za-z0-9.:-]+$`)

type lookingGlassInput struct {
	values phpstr.OrderedObject
}

func isBlank(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	case []any:
		return len(t) == 0
	case phpstr.OrderedObject:
		return len(t) == 0
	}
	return false
}

func entries(v any) ([]phpstr.KeyValue, bool) {
	switch t := v.(type) {
	case []any:
		out := make([]phpstr.KeyValue, len(t))
		for i, item := range t {
			out[i] = phpstr.KeyValue{Key: strconv.Itoa(i), Value: item}
		}
		return out, true
	case phpstr.OrderedObject:
		return t, true
	}
	return nil, false
}

func validIPv4(v any) bool {
	s, ok := v.(string)
	if !ok || strings.Contains(s, ":") {
		return false
	}
	ip := net.ParseIP(s)
	return ip != nil && ip.To4() != nil
}

func validIPv6(v any) bool {
	s, ok := v.(string)
	if !ok || !strings.Contains(s, ":") {
		return false
	}
	return net.ParseIP(s) != nil
}

func lgInteger(v any) (int64, bool) {
	switch t := v.(type) {
	case json.Number:
		n, err := t.Int64()
		if err == nil {
			return n, true
		}
		f, err := t.Float64()
		if err == nil && f == float64(int64(f)) && !strings.ContainsAny(t.String(), "eE") {
			return int64(f), true
		}
		return 0, false
	case string:
		s := strings.TrimSpace(t)
		if s != t || s == "" {
			return 0, false
		}
		n, err := strconv.ParseInt(strings.TrimPrefix(s, "+"), 10, 64)
		return n, err == nil && !strings.HasPrefix(strings.TrimLeft(s, "+-"), "0") || s == "0"
	case bool:
		return 0, false
	}
	return 0, false
}

func numericValue(v any) (float64, bool) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		if !phpNumericString.MatchString(t) {
			return 0, false
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

func lookingGlassRules(errs *validate.Errors, input phpstr.OrderedObject) phpstr.OrderedObject {
	var wildcard []func()
	get := func(key string) (any, bool) { return laravel.Field(input, key) }

	name, _ := get("name")
	switch v := name.(type) {
	case nil:
		errs.Add("name", "required", nil)
	case string:
		if strings.TrimSpace(v) == "" {
			errs.Add("name", "required", nil)
		} else if utf8.RuneCountInString(v) > 100 {
			errs.Add("name", "max.string", map[string]string{"max": "100"})
		}
	default:
		if isBlank(v) {
			errs.Add("name", "required", nil)
		} else {
			errs.Add("name", "string", nil)
		}
	}

	if country, ok := get("country_code"); ok && !isBlank(country) {
		s, isString := country.(string)
		if !isString {
			errs.Add("country_code", "string", nil)
		}
		if isString && utf8.RuneCountInString(s) != 2 {
			errs.Add("country_code", "size.string", map[string]string{"size": "2"})
		}
		if !isString || !alphaOnly.MatchString(s) {
			errs.Add("country_code", "alpha", nil)
		}
	}
	if city, ok := get("city"); ok && !isBlank(city) {
		s, isString := city.(string)
		if !isString {
			errs.Add("city", "string", nil)
		} else if utf8.RuneCountInString(s) > 100 {
			errs.Add("city", "max.string", map[string]string{"max": "100"})
		}
	}
	services, servicesPresent := get("services")
	serviceItems, servicesList := entries(services)
	if servicesPresent && !(isBlank(services) && servicesList) {
		if _, isString := services.(string); !servicesList && !(isString && isBlank(services)) {
			errs.Add("services", "array", nil)
		}
	}
	for _, item := range serviceItems {
		field := "services." + item.Key
		value := item.Value
		wildcard = append(wildcard, func() {
			if _, ok := value.(string); !ok {
				errs.AddWildcard(field, "string", nil)
			}
			s, _ := value.(string)
			if _, ok := value.(string); !ok || !slices.Contains(lookingGlassServices, s) {
				if n, isNum := value.(json.Number); !isNum || !slices.Contains(lookingGlassServices, n.String()) {
					errs.AddWildcard(field, "in", nil)
				}
			}
		})
	}
	if host, ok := get("test_host"); ok && !isBlank(host) {
		s, isString := host.(string)
		if !isString {
			errs.Add("test_host", "string", nil)
		} else if utf8.RuneCountInString(s) > 255 {
			errs.Add("test_host", "max.string", map[string]string{"max": "255"})
		}
		if !isString || !testHostPattern.MatchString(s) {
			if _, isNum := host.(json.Number); !isNum || !testHostPattern.MatchString(host.(json.Number).String()) {
				errs.Add("test_host", "regex", nil)
			}
		}
	}
	if v4, ok := get("ipv4"); ok && !isBlank(v4) && !validIPv4(v4) {
		errs.Add("ipv4", "ipv4", nil)
	}
	if v6, ok := get("ipv6"); ok && !isBlank(v6) && !validIPv6(v6) {
		errs.Add("ipv6", "ipv6", nil)
	}
	enabled, enabledPresent := get("enabled")
	ping, _ := get("ping_url")
	if isBlank(ping) {
		if b, ok := enabled.(bool); ok && b {
			errs.AddMessage("ping_url", "ping url", "Add a test URL before making this location public.")
		}
	} else {
		if !laravel.IsURL(ping, "https") {
			errs.Add("ping_url", "url", nil)
		}
		if s, ok := ping.(string); ok && utf8.RuneCountInString(s) > 500 {
			errs.Add("ping_url", "max.string", map[string]string{"max": "500"})
		}
	}
	files, filesPresent := get("test_files")
	fileItems, filesList := entries(files)
	if filesPresent && !(isBlank(files) && filesList) {
		if !filesList {
			errs.Add("test_files", "array", nil)
		} else if len(fileItems) > 6 {
			errs.Add("test_files", "max.array", map[string]string{"max": "6"})
		}
	}
	for _, part := range []string{"label", "url"} {
		for _, item := range fileItems {
			obj, _ := item.Value.(phpstr.OrderedObject)
			value, _ := laravel.Field(obj, part)
			field := "test_files." + item.Key + "." + part
			part := part
			wildcard = append(wildcard, func() {
				if isBlank(value) {
					errs.AddWildcard(field, "required", nil)
					return
				}
				if part == "label" {
					s, isString := value.(string)
					if !isString {
						errs.AddWildcard(field, "string", nil)
					} else if utf8.RuneCountInString(s) > 40 {
						errs.AddWildcard(field, "max.string", map[string]string{"max": "40"})
					}
					return
				}
				if !laravel.IsURL(value, "https") {
					errs.AddWildcard(field, "url", nil)
				}
				if s, ok := value.(string); ok && utf8.RuneCountInString(s) > 500 {
					errs.AddWildcard(field, "max.string", map[string]string{"max": "500"})
				}
			})
		}
	}
	if enabledPresent && enabled != nil {
		ok := false
		switch t := enabled.(type) {
		case bool:
			ok = true
		case json.Number:
			ok = t.String() == "0" || t.String() == "1"
		case string:
			ok = t == "0" || t == "1"
		}
		if !ok {
			errs.Add("enabled", "boolean", nil)
		}
	}
	if sort, ok := get("sort"); ok && !isBlank(sort) {
		_, isInt := lgInteger(sort)
		if !isInt {
			errs.Add("sort", "integer", nil)
		}
		if f, isNum := numericValue(sort); isNum {
			if f < 0 {
				errs.Add("sort", "min.numeric", map[string]string{"min": "0"})
			}
			if f > 65535 {
				errs.Add("sort", "max.numeric", map[string]string{"max": "65535"})
			}
		}
	}
	for _, add := range wildcard {
		add()
	}

	str := func(key string) any {
		v, _ := get(key)
		if isBlank(v) {
			return nil
		}
		return v
	}
	country := str("country_code")
	if s, ok := country.(string); ok {
		country = strings.ToUpper(s)
	}
	unique := []any{}
	seen := map[string]bool{}
	for _, item := range serviceItems {
		s := phpLooseString(item.Value)
		if seen[s] {
			continue
		}
		seen[s] = true
		unique = append(unique, item.Value)
	}
	testFiles := []any{}
	for _, item := range fileItems {
		obj, _ := item.Value.(phpstr.OrderedObject)
		label, _ := laravel.Field(obj, "label")
		url, _ := laravel.Field(obj, "url")
		testFiles = append(testFiles, phpstr.OrderedObject{{Key: "label", Value: label}, {Key: "url", Value: url}})
	}
	sortValue := int64(0)
	if v, ok := get("sort"); ok && !isBlank(v) {
		sortValue = settingIntCast(v)
	}
	return phpstr.OrderedObject{
		{Key: "name", Value: name},
		{Key: "country_code", Value: country},
		{Key: "city", Value: str("city")},
		{Key: "services", Value: unique},
		{Key: "test_host", Value: str("test_host")},
		{Key: "ipv4", Value: str("ipv4")},
		{Key: "ipv6", Value: str("ipv6")},
		{Key: "ping_url", Value: str("ping_url")},
		{Key: "test_files", Value: testFiles},
		{Key: "enabled", Value: phpTruthy(enabled)},
		{Key: "sort", Value: sortValue},
	}
}

type lookingGlassRow struct {
	id                                                   int64
	source, sourceKey, country, city, host, v4, v6, ping sql.NullString
	name                                                 string
	services, files                                      sql.NullString
	nodes, sort                                          sql.NullInt64
	enabled                                              bool
	synced                                               laravel.Timestamp
}

const lookingGlassColumns = "id, source, source_key, name, country_code, city, services, nodes_count, test_host, ipv4, ipv6, ping_url, test_files, enabled, sort, synced_at"

func scanLookingGlass(row interface{ Scan(...any) error }) (*lookingGlassRow, error) {
	var l lookingGlassRow
	err := row.Scan(&l.id, &l.source, &l.sourceKey, &l.name, &l.country, &l.city, &l.services, &l.nodes, &l.host, &l.v4, &l.v6, &l.ping, &l.files, &l.enabled, &l.sort, &l.synced)
	return &l, err
}

func presentLookingGlass(id int64, source any, data phpstr.OrderedObject, nodes int64, synced any) phpstr.OrderedObject {
	field := func(key string) any { v, _ := laravel.Field(data, key); return v }
	return phpstr.OrderedObject{
		{Key: "id", Value: id}, {Key: "source", Value: source}, {Key: "name", Value: field("name")},
		{Key: "country_code", Value: field("country_code")}, {Key: "city", Value: field("city")}, {Key: "services", Value: field("services")},
		{Key: "nodes_count", Value: nodes}, {Key: "test_host", Value: field("test_host")}, {Key: "ipv4", Value: field("ipv4")},
		{Key: "ipv6", Value: field("ipv6")}, {Key: "ping_url", Value: field("ping_url")}, {Key: "test_files", Value: field("test_files")},
		{Key: "enabled", Value: field("enabled")}, {Key: "sort", Value: field("sort")}, {Key: "synced_at", Value: synced},
	}
}

func lookingGlassArgs(data phpstr.OrderedObject) []any {
	args := make([]any, 0, len(data))
	for _, kv := range data {
		switch kv.Key {
		case "services", "test_files":
			args = append(args, phpstr.JSONEncode(kv.Value))
		case "enabled":
			args = append(args, kv.Value.(bool))
		default:
			args = append(args, kv.Value)
		}
	}
	return args
}

func (h *Handlers) StoreLookingGlass(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.looking_glass.update") {
		return
	}
	ctx := r.Context()
	errs := validate.New(ctx)
	data := lookingGlassRules(errs, laravel.ReadInput(r))
	if errs.Failed() {
		errs.Write(w)
		return
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	args := append(lookingGlassArgs(data), "manual", now, now)
	res, err := h.db.ExecContext(ctx, "INSERT INTO looking_glass_locations (name, country_code, city, services, test_host, ipv4, ipv6, ping_url, test_files, enabled, sort, source, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", args...)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusCreated, phpstr.OrderedObject{{Key: "data", Value: presentLookingGlass(id, "manual", data, 0, nil)}})
}

func (h *Handlers) findLookingGlass(w http.ResponseWriter, r *http.Request) (*lookingGlassRow, bool) {
	id := r.PathValue("location")
	l, err := scanLookingGlass(h.db.QueryRowContext(r.Context(), "SELECT "+lookingGlassColumns+" FROM looking_glass_locations WHERE id = ? LIMIT 1", id))
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\LookingGlassLocation] `+id, "")
		return nil, false
	}
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	return l, true
}

func jsonListEqual(stored sql.NullString, next any) bool {
	if !stored.Valid {
		return false
	}
	decoded, ok := phpstr.DecodeJSON(stored.String)
	if !ok {
		return false
	}
	return phpstr.JSONEncode(decoded) == phpstr.JSONEncode(next)
}

func (h *Handlers) UpdateLookingGlass(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.looking_glass.update") {
		return
	}
	ctx := r.Context()
	l, ok := h.findLookingGlass(w, r)
	if !ok {
		return
	}
	errs := validate.New(ctx)
	data := lookingGlassRules(errs, laravel.ReadInput(r))
	if errs.Failed() {
		errs.Write(w)
		return
	}
	current := map[string]any{
		"name": l.name, "country_code": nullString(l.country), "city": nullString(l.city), "test_host": nullString(l.host),
		"ipv4": nullString(l.v4), "ipv6": nullString(l.v6), "ping_url": nullString(l.ping), "enabled": l.enabled, "sort": l.sort.Int64,
	}
	var sets []string
	var args []any
	for i, kv := range data {
		changed := false
		switch kv.Key {
		case "services":
			changed = !jsonListEqual(l.services, kv.Value)
		case "test_files":
			changed = !jsonListEqual(l.files, kv.Value)
		case "sort":
			changed = !l.sort.Valid || l.sort.Int64 != kv.Value.(int64)
		case "enabled":
			changed = current["enabled"] != kv.Value
		default:
			changed = phpstr.JSONEncode(current[kv.Key]) != phpstr.JSONEncode(kv.Value)
		}
		if changed {
			sets = append(sets, "`"+kv.Key+"` = ?")
			args = append(args, lookingGlassArgs(data[i : i+1])[0])
		}
	}
	if len(sets) > 0 {
		now := time.Now().In(h.location).Truncate(time.Second)
		args = append(args, now, l.id)
		if _, err := h.db.ExecContext(ctx, "UPDATE looking_glass_locations SET "+strings.Join(sets, ", ")+", updated_at = ? WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: presentLookingGlass(l.id, nullString(l.source), data, l.nodes.Int64, l.synced)}})
}

func (h *Handlers) DestroyLookingGlass(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.looking_glass.update") {
		return
	}
	l, ok := h.findLookingGlass(w, r)
	if !ok {
		return
	}
	if _, err := h.db.ExecContext(r.Context(), "DELETE FROM looking_glass_locations WHERE id = ?", l.id); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}

func (h *Handlers) SyncLookingGlass(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.looking_glass.update") {
		return
	}
	ctx := r.Context()
	type server struct {
		id        int64
		name      string
		extension string
	}
	var list []server
	err := h.each(ctx, "SELECT id, name, extension FROM extensions WHERE type = 'server' AND deleted_at IS NULL AND extension IN ('Pterodactyl', 'Virtfusion') ORDER BY id", nil, func(rows *sql.Rows) error {
		var s server
		if err := rows.Scan(&s.id, &s.name, &s.extension); err != nil {
			return err
		}
		list = append(list, s)
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	created, updated := 0, 0
	problems := []any{}
	for _, s := range list {
		if h.lifecycle == nil {
			h.fail(w, errors.New("server lifecycle not configured"))
			return
		}
		found, err := h.lifecycle.DiscoverLocations(ctx, s.id, s.extension)
		if err != nil {
			h.log.Error("looking glass sync failed", "server", s.id, "error", err)
			problems = append(problems, s.name+": "+phpstr.Limit(err.Error(), 160))
			continue
		}
		for _, entry := range found {
			now := time.Now().In(h.location).Truncate(time.Second)
			var id, nodes int64
			err := h.db.QueryRowContext(ctx, "SELECT id, nodes_count FROM looking_glass_locations WHERE source_key = ? LIMIT 1", entry.Key).Scan(&id, &nodes)
			if errors.Is(err, sql.ErrNoRows) {
				services := make([]any, len(entry.Services))
				for i, v := range entry.Services {
					services[i] = v
				}
				if _, err := h.db.ExecContext(ctx, "INSERT INTO looking_glass_locations (source, name, services, nodes_count, source_key, enabled, synced_at, updated_at, created_at) VALUES (?, ?, ?, ?, ?, 0, ?, ?, ?)",
					entry.Source, entry.Name, phpstr.JSONEncode(services), entry.NodesCount, entry.Key, now, now, now); err != nil {
					h.fail(w, err)
					return
				}
				created++
				continue
			}
			if err != nil {
				h.fail(w, err)
				return
			}
			if _, err := h.db.ExecContext(ctx, "UPDATE looking_glass_locations SET nodes_count = ?, synced_at = ?, updated_at = ? WHERE id = ?", entry.NodesCount, now, now, id); err != nil {
				h.fail(w, err)
				return
			}
			updated++
		}
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{
		{Key: "created", Value: created}, {Key: "updated", Value: updated}, {Key: "servers", Value: len(list)}, {Key: "errors", Value: problems},
	}}})
}
