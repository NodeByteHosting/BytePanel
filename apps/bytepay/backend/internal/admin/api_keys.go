package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const apiKeyMorph = `App\Models\ApiKey`

//go:embed api_permissions.json
var apiPermissionsJSON []byte

var apiCatalogSource = func() permissionCatalog {
	var c permissionCatalog
	if err := json.Unmarshal(apiPermissionsJSON, &c); err != nil {
		panic(err)
	}
	return c
}()

func (h *Handlers) apiPermissions(ctx context.Context) ([][2]string, error) {
	var out [][2]string
	seen := map[string]int{}
	add := func(pairs [][2]string) {
		for _, p := range pairs {
			if i, ok := seen[p[0]]; ok {
				out[i] = p
				continue
			}
			seen[p[0]] = len(out)
			out = append(out, p)
		}
	}
	add(apiCatalogSource.Config)
	booted := map[string]bool{}
	err := h.each(ctx, `SELECT extension FROM extensions WHERE (enabled = 1 OR type IN ('server', 'gateway')) AND deleted_at IS NULL ORDER BY id`, nil, func(rows *sql.Rows) error {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		if !booted[name] {
			booted[name] = true
			add(apiCatalogSource.Extensions[name])
		}
		return nil
	})
	return out, err
}

func apiCatalog(permissions [][2]string) []any {
	var order []string
	groups := map[string][]any{}
	for _, p := range permissions {
		parts := strings.Split(p[0], ".")
		group := p[0]
		if len(parts) >= 2 {
			group = parts[len(parts)-2]
		}
		if _, ok := groups[group]; !ok {
			order = append(order, group)
		}
		groups[group] = append(groups[group], phpstr.OrderedObject{{Key: "key", Value: p[0]}, {Key: "label", Value: p[1]}})
	}
	out := []any{}
	for _, g := range order {
		label := apiCatalogSource.Headlines[g]
		if label == "" {
			label = phpstr.Headline(g)
		}
		out = append(out, phpstr.OrderedObject{{Key: "key", Value: g}, {Key: "label", Value: label}, {Key: "permissions", Value: groups[g]}})
	}
	return out
}

type apiKeyRow struct {
	id                int64
	name              string
	enabled           bool
	ips, permissions  sql.NullString
	lastUsed, created sql.NullTime
	updated           sql.NullString
}

func jsonList(raw sql.NullString) []any {
	if !raw.Valid {
		return []any{}
	}
	v, ok := phpstr.DecodeJSON(raw.String)
	if !ok {
		return []any{}
	}
	switch t := v.(type) {
	case []any:
		return t
	case phpstr.OrderedObject:
		out := make([]any, len(t))
		for i, kv := range t {
			out[i] = kv.Value
		}
		return out
	}
	return []any{v}
}

func timestamp(t sql.NullTime) any {
	if !t.Valid {
		return nil
	}
	return t.Time.UTC().Format("2006-01-02T15:04:05.000000Z")
}

func presentAPIKey(k apiKeyRow) phpstr.OrderedObject {
	return phpstr.OrderedObject{
		{Key: "id", Value: k.id}, {Key: "name", Value: k.name}, {Key: "enabled", Value: k.enabled},
		{Key: "ip_addresses", Value: jsonList(k.ips)}, {Key: "permissions", Value: jsonList(k.permissions)},
		{Key: "last_used_at", Value: timestamp(k.lastUsed)}, {Key: "created_at", Value: timestamp(k.created)},
	}
}

const apiKeyColumns = "id, name, enabled, ip_addresses, permissions, last_used_at, created_at, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s')"

func scanAPIKey(scan func(...any) error) (apiKeyRow, error) {
	var k apiKeyRow
	err := scan(&k.id, &k.name, &k.enabled, &k.ips, &k.permissions, &k.lastUsed, &k.created, &k.updated)
	return k, err
}

func writePHP(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write([]byte(phpstr.JSONEncode(body)))
}

func (h *Handlers) APIKeys(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.api_keys.viewAny") {
		return
	}
	ctx := r.Context()
	keys := []any{}
	if err := h.each(ctx, "SELECT "+apiKeyColumns+" FROM api_keys WHERE type = 'admin' ORDER BY id DESC", nil, func(rows *sql.Rows) error {
		k, err := scanAPIKey(rows.Scan)
		if err != nil {
			return err
		}
		keys = append(keys, presentAPIKey(k))
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	permissions, err := h.apiPermissions(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{{Key: "keys", Value: keys}, {Key: "catalog", Value: apiCatalog(permissions)}}}})
}

type apiKeyInput struct {
	name        string
	ips         any
	permissions string
}

func (h *Handlers) readAPIKey(w http.ResponseWriter, r *http.Request, input phpstr.OrderedObject) (*apiKeyInput, bool) {
	ctx := r.Context()
	errs := validate.New(ctx)
	name := lookup(input, "name")
	switch v := name.value.(type) {
	case nil:
		errs.Add("name", "required", nil)
	case string:
		if utf8.RuneCountInString(v) > 255 {
			errs.Add("name", "max.string", map[string]string{"max": "255"})
		}
	default:
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	var ips []string
	var wildcard []func()
	ipField := lookup(input, "ip_addresses")
	if ipField.present {
		list, isList := ipField.value.([]any)
		if obj, isObject := ipField.value.(phpstr.OrderedObject); isObject && len(obj) == 0 {
			isList = true
		}
		if !isList {
			errs.Add("ip_addresses", "array", nil)
		} else {
			if len(list) > 50 {
				errs.Add("ip_addresses", "max.array", map[string]string{"max": "50"})
			}
			for i, item := range list {
				s, ok := item.(string)
				if !ok || net.ParseIP(s) == nil {
					field := "ip_addresses." + strconv.Itoa(i)
					wildcard = append(wildcard, func() { errs.AddWildcard(field, "ip", nil) })
					continue
				}
				if !slices.Contains(ips, s) {
					ips = append(ips, s)
				}
			}
		}
	}
	permissions, err := h.apiPermissions(ctx)
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	known := map[string]bool{}
	for _, p := range permissions {
		known[p[0]] = true
	}
	var granted []string
	permField := lookup(input, "permissions")
	if permField.present {
		list, isList := permField.value.([]any)
		if obj, isObject := permField.value.(phpstr.OrderedObject); isObject && len(obj) == 0 {
			isList = true
		}
		if !isList {
			errs.Add("permissions", "array", nil)
		} else {
			for i, item := range list {
				field := "permissions." + strconv.Itoa(i)
				s, ok := item.(string)
				if !ok {
					wildcard = append(wildcard, func() { errs.AddWildcard(field, "string", nil); errs.AddWildcard(field, "in", nil) })
					continue
				}
				if !known[s] {
					wildcard = append(wildcard, func() { errs.AddWildcard(field, "in", nil) })
					continue
				}
				if !slices.Contains(granted, s) {
					granted = append(granted, s)
				}
			}
		}
	}
	if f := lookup(input, "enabled"); f.present {
		if _, ok := laravelBool(f.value); !ok {
			errs.Add("enabled", "boolean", nil)
		}
	}
	for _, add := range wildcard {
		add()
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}
	out := &apiKeyInput{name: name.text(), permissions: encodePermissions(granted)}
	if len(ips) > 0 {
		out.ips = encodePermissions(ips)
	}
	return out, true
}

func (h *Handlers) apiKeyAudit(r *http.Request, tx *sql.Tx, e audit.Entry) error {
	query, args := audit.Row(r, h.settings.Strings(r.Context(), "trusted_proxies"), h.location, e)
	_, err := tx.ExecContext(r.Context(), query, args...)
	return err
}

func (h *Handlers) StoreAPIKey(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.api_keys.create") {
		return
	}
	ctx := r.Context()
	data, ok := h.readAPIKey(w, r, laravel.ReadInput(r))
	if !ok {
		return
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		h.fail(w, err)
		return
	}
	token := "BPAY_" + hex.EncodeToString(raw[:])
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	now := nowIn(h.location)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO api_keys (name, ip_addresses, permissions, token, type, enabled, updated_at, created_at) VALUES (?, ?, ?, ?, 'admin', 1, ?, ?)`,
		data.name, data.ips, data.permissions, hash, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.apiKeyAudit(r, tx, audit.Entry{Event: "created", AuditableType: apiKeyMorph, AuditableID: id, New: phpstr.OrderedObject{
		{Key: "name", Value: data.name}, {Key: "ip_addresses", Value: data.ips}, {Key: "permissions", Value: data.permissions},
		{Key: "token", Value: hash}, {Key: "type", Value: "admin"}, {Key: "enabled", Value: true}, {Key: "id", Value: id},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	k, err := scanAPIKey(h.db.QueryRowContext(ctx, "SELECT "+apiKeyColumns+" FROM api_keys WHERE id = ?", id).Scan)
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusCreated, phpstr.OrderedObject{{Key: "data", Value: append(presentAPIKey(k), phpstr.KeyValue{Key: "token", Value: token})}})
}

func (h *Handlers) findAPIKey(w http.ResponseWriter, r *http.Request) (apiKeyRow, bool) {
	raw := r.PathValue("key")
	k, err := scanAPIKey(h.db.QueryRowContext(r.Context(), "SELECT "+apiKeyColumns+" FROM api_keys WHERE type = 'admin' AND id = ?", raw).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+apiKeyMorph+"] "+raw, "")
		return k, false
	}
	if err != nil {
		h.fail(w, err)
		return k, false
	}
	return k, true
}

func sameJSONList(a any, b sql.NullString) bool {
	if a == nil {
		return !b.Valid
	}
	if !b.Valid {
		return false
	}
	return phpstr.JSONEncode(jsonList(sql.NullString{String: a.(string), Valid: true})) == phpstr.JSONEncode(jsonList(b))
}

func (h *Handlers) UpdateAPIKey(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.api_keys.update") {
		return
	}
	k, ok := h.findAPIKey(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	data, ok := h.readAPIKey(w, r, input)
	if !ok {
		return
	}
	enabled := k.enabled
	if f := lookup(input, "enabled"); f.present {
		enabled, _ = laravelBool(f.value)
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	if data.name != k.name {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "name", Value: k.name})
		newValues = append(newValues, phpstr.KeyValue{Key: "name", Value: data.name})
	}
	if !sameJSONList(data.permissions, k.permissions) {
		var before any
		if k.permissions.Valid {
			before = k.permissions.String
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: "permissions", Value: before})
		newValues = append(newValues, phpstr.KeyValue{Key: "permissions", Value: data.permissions})
	}
	if !sameJSONList(data.ips, k.ips) {
		var before any
		if k.ips.Valid {
			before = k.ips.String
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: "ip_addresses", Value: before})
		newValues = append(newValues, phpstr.KeyValue{Key: "ip_addresses", Value: data.ips})
	}
	oldValues = append(oldValues, phpstr.KeyValue{Key: "enabled", Value: boolInt(k.enabled)})
	newValues = append(newValues, phpstr.KeyValue{Key: "enabled", Value: enabled})
	if len(newValues) > 0 {
		now := nowIn(h.location)
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE api_keys SET name = ?, ip_addresses = ?, permissions = ?, enabled = ?, updated_at = ? WHERE id = ?`,
			data.name, data.ips, data.permissions, enabled, now, k.id); err != nil {
			h.fail(w, err)
			return
		}
		if err := h.apiKeyAudit(r, tx, audit.Entry{Event: "updated", AuditableType: apiKeyMorph, AuditableID: k.id, Old: oldValues, New: newValues}); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
	}
	fresh, err := scanAPIKey(h.db.QueryRowContext(ctx, "SELECT "+apiKeyColumns+" FROM api_keys WHERE id = ?", k.id).Scan)
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: presentAPIKey(fresh)}})
}

func (h *Handlers) DestroyAPIKey(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.api_keys.delete") {
		return
	}
	k, ok := h.findAPIKey(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var token string
	var kind, userID sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT token, type, user_id FROM api_keys WHERE id = ?`, k.id).Scan(&token, &kind, &userID); err != nil {
		h.fail(w, err)
		return
	}
	var ips, perms, user any
	if k.ips.Valid {
		ips = k.ips.String
	}
	if k.permissions.Valid {
		perms = k.permissions.String
	}
	if userID.Valid {
		user, _ = strconv.ParseInt(userID.String, 10, 64)
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM api_keys WHERE id = ?`, k.id); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.apiKeyAudit(r, tx, audit.Entry{Event: "deleted", AuditableType: apiKeyMorph, AuditableID: k.id, Old: phpstr.OrderedObject{
		{Key: "id", Value: k.id}, {Key: "name", Value: k.name}, {Key: "permissions", Value: perms}, {Key: "token", Value: token},
		{Key: "user_id", Value: user}, {Key: "type", Value: kind.String}, {Key: "ip_addresses", Value: ips}, {Key: "enabled", Value: boolInt(k.enabled)},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
