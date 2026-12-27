package admin

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
)

const protectedRole = 1

//go:embed permissions.json
var permissionsJSON []byte

type permissionCatalog struct {
	Config     [][2]string            `json:"config"`
	Extensions map[string][][2]string `json:"extensions"`
	Headlines  map[string]string      `json:"headlines"`
}

var catalogSource = func() permissionCatalog {
	var c permissionCatalog
	if err := json.Unmarshal(permissionsJSON, &c); err != nil {
		panic(err)
	}
	return c
}()

type permissionEntry struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type permissionGroup struct {
	Key         string            `json:"key"`
	Label       string            `json:"label"`
	Permissions []permissionEntry `json:"permissions"`
}

func (h *Handlers) permissionCatalog(ctx context.Context) ([]permissionGroup, error) {
	order := []string{}
	labels := map[string]string{}
	add := func(pairs [][2]string) {
		for _, pair := range pairs {
			if _, ok := labels[pair[0]]; !ok {
				order = append(order, pair[0])
			}
			labels[pair[0]] = pair[1]
		}
	}
	add(catalogSource.Config)

	booted := map[string]bool{}
	err := h.each(ctx, `SELECT extension FROM extensions WHERE (enabled = 1 OR type IN ('server', 'gateway')) AND deleted_at IS NULL ORDER BY id`, nil, func(rows *sql.Rows) error {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		if booted[name] {
			return nil
		}
		booted[name] = true
		if pairs, ok := catalogSource.Extensions[name]; ok {
			add(pairs)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	groups := []permissionGroup{}
	index := map[string]int{}
	for _, key := range order {
		if !strings.Contains(key, ".") {
			continue
		}
		parts := strings.Split(key, ".")
		group := key
		if len(parts) > 1 {
			group = parts[1]
		}
		i, ok := index[group]
		if !ok {
			label := catalogSource.Headlines[group]
			i = len(groups)
			index[group] = i
			groups = append(groups, permissionGroup{Key: group, Label: label, Permissions: []permissionEntry{}})
		}
		groups[i].Permissions = append(groups[i].Permissions, permissionEntry{Key: key, Label: labels[key]})
	}
	return groups, nil
}

type roleRow struct {
	id          int64
	name        string
	permissions []any
	created     laravel.Timestamp
}

func (h *Handlers) currentRoleID(ctx context.Context) (int64, error) {
	user, _ := reqctx.UserID(ctx)
	var role sql.NullInt64
	err := h.db.QueryRowContext(ctx, `SELECT role_id FROM users WHERE id = ?`, user).Scan(&role)
	return role.Int64, err
}

func (h *Handlers) presentRole(role roleRow, own int64) map[string]any {
	all := false
	for _, p := range role.permissions {
		if p == "*" {
			all = true
		}
	}
	return map[string]any{
		"id": role.id, "name": role.name, "all": all, "permissions_count": len(role.permissions),
		"protected": role.id == protectedRole, "own": role.id == own, "created_at": role.created,
	}
}

func scanRole(rows *sql.Rows) (roleRow, error) {
	var r roleRow
	var raw sql.NullString
	if err := rows.Scan(&r.id, &r.name, &raw, &r.created); err != nil {
		return r, err
	}
	r.permissions = decodePermissions(raw)
	return r, nil
}

func decodePermissions(raw sql.NullString) []any {
	if !raw.Valid {
		return []any{}
	}
	var decoded any
	if json.Unmarshal([]byte(raw.String), &decoded) != nil {
		return []any{}
	}
	switch v := decoded.(type) {
	case []any:
		return v
	case map[string]any:
		out := []any{}
		for _, item := range v {
			out = append(out, item)
		}
		return out
	case nil:
		return []any{}
	default:
		return []any{v}
	}
}

func (h *Handlers) Roles(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.roles.viewAny") {
		return
	}
	ctx := r.Context()
	own, err := h.currentRoleID(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	counts := map[int64]int64{}
	if err := h.each(ctx, `SELECT role_id, COUNT(*) FROM users WHERE role_id IS NOT NULL GROUP BY role_id`, nil, func(rows *sql.Rows) error {
		var id, n int64
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		counts[id] = n
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx, `SELECT id, name, permissions, created_at FROM roles ORDER BY id`, nil, func(rows *sql.Rows) error {
		role, err := scanRole(rows)
		if err != nil {
			return err
		}
		item := h.presentRole(role, own)
		item["users_count"] = counts[role.id]
		out = append(out, item)
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) Role(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.roles.viewAny") {
		return
	}
	raw := r.PathValue("role")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Role] `+raw, "")
		return
	}
	h.writeRole(w, r, id, http.StatusOK)
}

func (h *Handlers) writeRole(w http.ResponseWriter, r *http.Request, id int64, status int) {
	if !authorize(w, r, "admin.roles.viewAny") {
		return
	}
	ctx := r.Context()
	rows, err := h.db.QueryContext(ctx, `SELECT id, name, permissions, created_at FROM roles WHERE id = ?`, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	var role *roleRow
	for rows.Next() {
		found, err := scanRole(rows)
		if err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		role = &found
	}
	rows.Close()
	if role == nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Role] `+strconv.FormatInt(id, 10), "")
		return
	}
	own, err := h.currentRoleID(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	var users int64
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role_id = ?`, id).Scan(&users); err != nil {
		h.fail(w, err)
		return
	}
	catalog, err := h.permissionCatalog(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	data := h.presentRole(*role, own)
	data["users_count"] = users
	data["permissions"] = role.permissions
	data["catalog"] = catalog
	laravel.WriteJSON(w, status, map[string]any{"data": data})
}

func (h *Handlers) RoleOptions(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.roles.viewAny") {
		return
	}
	catalog, err := h.permissionCatalog(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"catalog": catalog}})
}
