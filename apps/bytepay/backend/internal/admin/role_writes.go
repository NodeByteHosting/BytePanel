package admin

import (
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const roleMorph = `App\Models\Role`

func (h *Handlers) readRole(w http.ResponseWriter, r *http.Request, ignore int64) (string, []string, bool) {
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	name := requiredString(errs, input, "name", 255)
	if s, ok := name.value.(string); ok {
		var taken bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE name = ? AND id != ?)`, s, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return "", nil, false
		}
		if taken {
			errs.Add("name", "unique", nil)
		}
	}
	catalog, err := h.permissionCatalog(ctx)
	if err != nil {
		h.fail(w, err)
		return "", nil, false
	}
	keys := []string{"*"}
	for _, group := range catalog {
		for _, p := range group.Permissions {
			keys = append(keys, p.Key)
		}
	}
	var permissions []string
	f := lookup(input, "permissions")
	switch v := f.value.(type) {
	case []any:
		for i, item := range v {
			field := "permissions." + strconv.Itoa(i)
			switch s := item.(type) {
			case string:
				if !slices.Contains(keys, s) {
					errs.AddWildcard(field, "in", nil)
				}
				permissions = append(permissions, s)
			case nil:
				errs.AddWildcard(field, "string", nil)
				errs.AddWildcard(field, "in", nil)
			default:
				reqctx.ToLaravel(w, r)
				return "", nil, false
			}
		}
	case phpstr.OrderedObject:
		if len(v) > 0 {
			reqctx.ToLaravel(w, r)
			return "", nil, false
		}
	case nil:
		if f.present {
			errs.Add("permissions", "array", nil)
		} else {
			errs.Add("permissions", "present", nil)
		}
	default:
		errs.Add("permissions", "array", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return "", nil, false
	}
	if slices.Contains(permissions, "*") {
		permissions = []string{"*"}
	} else {
		unique := []string{}
		for _, p := range permissions {
			if !slices.Contains(unique, p) {
				unique = append(unique, p)
			}
		}
		permissions = unique
	}
	return name.text(), permissions, true
}

func canGrant(r *http.Request, before, after []string) bool {
	ctx := r.Context()
	if can(ctx, "*") {
		return true
	}
	for _, p := range after {
		if !slices.Contains(before, p) && !can(ctx, p) {
			return false
		}
	}
	for _, p := range before {
		if !slices.Contains(after, p) && !can(ctx, p) {
			return false
		}
	}
	return true
}

func encodePermissions(list []string) string {
	items := make([]any, len(list))
	for i, p := range list {
		items[i] = p
	}
	return phpstr.JSONEncode(items)
}

func (h *Handlers) editableRole(w http.ResponseWriter, r *http.Request) (int64, string, sql.NullString, bool) {
	id, ok := h.findID(w, r, "role", "roles", roleMorph)
	if !ok {
		return 0, "", sql.NullString{}, false
	}
	ctx := r.Context()
	if id == protectedRole {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "The main administrator role cannot be changed.", "")
		return 0, "", sql.NullString{}, false
	}
	own, err := h.currentRoleID(ctx)
	if err != nil {
		h.fail(w, err)
		return 0, "", sql.NullString{}, false
	}
	if id == own {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "You cannot change your own role.", "")
		return 0, "", sql.NullString{}, false
	}
	var name string
	var raw sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT name, permissions FROM roles WHERE id = ?`, id).Scan(&name, &raw); err != nil {
		h.fail(w, err)
		return 0, "", sql.NullString{}, false
	}
	return id, name, raw, true
}

func (h *Handlers) roleAudit(r *http.Request, tx *sql.Tx, e audit.Entry) error {
	query, args := audit.Row(r, h.settings.Strings(r.Context(), "trusted_proxies"), h.location, e)
	_, err := tx.ExecContext(r.Context(), query, args...)
	return err
}

func (h *Handlers) StoreRole(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.roles.create") {
		return
	}
	name, permissions, ok := h.readRole(w, r, 0)
	if !ok {
		return
	}
	if !canGrant(r, nil, permissions) {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "You can only grant or remove permissions you have yourself.", "")
		return
	}
	ctx := r.Context()
	encoded := encodePermissions(permissions)
	now := nowIn(h.location)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO roles (name, permissions, updated_at, created_at) VALUES (?, ?, ?, ?)`, name, encoded, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.roleAudit(r, tx, audit.Entry{Event: "created", AuditableType: roleMorph, AuditableID: id,
		New: phpstr.OrderedObject{{Key: "name", Value: name}, {Key: "permissions", Value: encoded}, {Key: "id", Value: id}}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.writeRole(w, r, id, http.StatusCreated)
}

func (h *Handlers) UpdateRole(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.roles.update") {
		return
	}
	id, currentName, raw, ok := h.editableRole(w, r)
	if !ok {
		return
	}
	name, permissions, ok := h.readRole(w, r, id)
	if !ok {
		return
	}
	before := []string{}
	for _, p := range decodePermissions(raw) {
		if s, ok := p.(string); ok {
			before = append(before, s)
		}
	}
	if !canGrant(r, before, permissions) {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "You can only grant or remove permissions you have yourself.", "")
		return
	}
	ctx := r.Context()
	encoded := encodePermissions(permissions)
	var original any
	if raw.Valid {
		original = raw.String
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	var sets []string
	var args []any
	if name != currentName {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "name", Value: currentName})
		newValues = append(newValues, phpstr.KeyValue{Key: "name", Value: name})
		sets = append(sets, "name = ?")
		args = append(args, name)
	}
	if !sameJSONArray(encoded, original) {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "permissions", Value: original})
		newValues = append(newValues, phpstr.KeyValue{Key: "permissions", Value: encoded})
		sets = append(sets, "permissions = ?")
		args = append(args, encoded)
	}
	if len(sets) > 0 {
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		sets = append(sets, "updated_at = ?")
		args = append(args, nowIn(h.location), id)
		if _, err := tx.ExecContext(ctx, "UPDATE roles SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := h.roleAudit(r, tx, audit.Entry{Event: "updated", AuditableType: roleMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.writeRole(w, r, id, http.StatusOK)
}

func (h *Handlers) DestroyRole(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.roles.delete") {
		return
	}
	id, name, raw, ok := h.editableRole(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var used bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE role_id = ?)`, id).Scan(&used); err != nil {
		h.fail(w, err)
		return
	}
	if used {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Move the staff with this role to another role first.", "")
		return
	}
	before := []string{}
	for _, p := range decodePermissions(raw) {
		if s, ok := p.(string); ok {
			before = append(before, s)
		}
	}
	if !canGrant(r, before, nil) {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "You can only grant or remove permissions you have yourself.", "")
		return
	}
	var original any
	if raw.Valid {
		original = raw.String
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM roles WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.roleAudit(r, tx, audit.Entry{Event: "deleted", AuditableType: roleMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "id", Value: id}, {Key: "name", Value: name}, {Key: "permissions", Value: original}}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}
