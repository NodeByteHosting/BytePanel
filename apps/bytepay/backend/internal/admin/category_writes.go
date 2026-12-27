package admin

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const categoryMorph = `App\Models\Category`

type categoryInput struct {
	name, slug  string
	description any
	parent      any
	sort        any
}

func (h *Handlers) readCategory(w http.ResponseWriter, r *http.Request, self int64) (*categoryInput, bool) {
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	name := requiredString(errs, input, "name", 255)
	slug, ok := h.uniqueSlug(w, r, errs, input, "categories", self)
	if !ok {
		return nil, false
	}
	description := nullableString(errs, input, "description", 65535)
	parent, ok := nullableInteger(errs, input, "parent_id", noLimit, noLimit)
	if !ok {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	if !h.existingID(w, r, errs, parent, "parent_id", "categories") {
		return nil, false
	}
	sort, ok := nullableInteger(errs, input, "sort", 0, 255)
	if !ok {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}
	if parentID, ok := integerValue(parent.value); self != 0 && ok && parentID != 0 {
		seen := map[int64]bool{}
		current := sql.NullInt64{Int64: parentID, Valid: true}
		for current.Valid && !seen[current.Int64] {
			if current.Int64 == self {
				laravel.WriteValidation(w, "parent_id", "A category cannot be placed inside itself.")
				return nil, false
			}
			seen[current.Int64] = true
			var next sql.NullInt64
			err := h.db.QueryRowContext(ctx, `SELECT parent_id FROM categories WHERE id = ?`, current.Int64).Scan(&next)
			if err == sql.ErrNoRows {
				break
			}
			if err != nil {
				h.fail(w, err)
				return nil, false
			}
			current = next
		}
	}
	return &categoryInput{
		name: name.text(), slug: strings.ToLower(slug.text()), description: description.value,
		parent: phpValue(parent.value), sort: phpValue(sort.value),
	}, true
}

func fullSlug(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, slug string, parent any) (string, error) {
	full := slug
	id, ok := integerValue(parent)
	seen := map[int64]bool{}
	for ok && id != 0 && !seen[id] {
		seen[id] = true
		var parentSlug string
		var next sql.NullInt64
		err := q.QueryRowContext(ctx, `SELECT slug, parent_id FROM categories WHERE id = ?`, id).Scan(&parentSlug, &next)
		if err == sql.ErrNoRows {
			break
		}
		if err != nil {
			return "", err
		}
		full = parentSlug + "/" + full
		id, ok = next.Int64, next.Valid
	}
	return full, nil
}

func (h *Handlers) respondCategory(w http.ResponseWriter, r *http.Request, id int64, in *categoryInput, status int) {
	var name, slug string
	var full, description, image sql.NullString
	var products, children int64
	if err := h.db.QueryRowContext(r.Context(), `SELECT name, slug, full_slug, description, image,
		(SELECT COUNT(*) FROM products x WHERE x.category_id = c.id), (SELECT COUNT(*) FROM categories y WHERE y.parent_id = c.id)
		FROM categories c WHERE id = ?`, id).Scan(&name, &slug, &full, &description, &image, &products, &children); err != nil {
		h.fail(w, err)
		return
	}
	var imageURL any
	if image.Valid && image.String != "" && image.String != "0" {
		imageURL = h.appURL + "/storage/" + strings.TrimLeft(image.String, "/")
	}
	laravel.WriteJSON(w, status, map[string]any{"data": map[string]any{
		"id": id, "name": name, "slug": slug, "full_slug": nullString(full), "description": nullString(description),
		"parent_id": in.parent, "sort": in.sort, "image_url": imageURL, "products_count": products, "children_count": children,
	}})
}

func (h *Handlers) StoreCategory(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.categories.create") {
		return
	}
	in, ok := h.readCategory(w, r, 0)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	full, err := fullSlug(ctx, tx, in.slug, in.parent)
	if err != nil {
		h.fail(w, err)
		return
	}
	now := nowIn(h.location)
	res, err := tx.ExecContext(ctx, `INSERT INTO categories (name, slug, description, parent_id, sort, full_slug, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.name, in.slug, in.description, in.parent, in.sort, full, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.roleAudit(r, tx, audit.Entry{Event: "created", AuditableType: categoryMorph, AuditableID: id, New: phpstr.OrderedObject{
		{Key: "name", Value: in.name}, {Key: "slug", Value: in.slug}, {Key: "description", Value: in.description},
		{Key: "parent_id", Value: in.parent}, {Key: "sort", Value: in.sort}, {Key: "full_slug", Value: full}, {Key: "id", Value: id},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.respondCategory(w, r, id, in, http.StatusCreated)
}

func (h *Handlers) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.categories.update") {
		return
	}
	id, ok := h.findID(w, r, "category", "categories", categoryMorph)
	if !ok {
		return
	}
	in, ok := h.readCategory(w, r, id)
	if !ok {
		return
	}
	ctx := r.Context()
	var slug, name string
	var description, full sql.NullString
	var parent, sort sql.NullInt64
	if err := h.db.QueryRowContext(ctx, `SELECT slug, name, description, parent_id, full_slug, sort FROM categories WHERE id = ?`, id).
		Scan(&slug, &name, &description, &parent, &full, &sort); err != nil {
		h.fail(w, err)
		return
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	num := func(v sql.NullInt64) any {
		if v.Valid {
			return v.Int64
		}
		return nil
	}
	current := map[string]any{"slug": slug, "name": name, "description": str(description), "parent_id": num(parent), "full_slug": str(full), "sort": num(sort)}
	next := map[string]any{"slug": in.slug, "name": in.name, "description": in.description, "parent_id": in.parent, "sort": in.sort}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if !sameRaw(in.parent, current["parent_id"]) || in.slug != slug {
		newFull, err := fullSlug(ctx, tx, in.slug, in.parent)
		if err != nil {
			h.fail(w, err)
			return
		}
		next["full_slug"] = newFull
		type child struct {
			id   int64
			slug string
			full sql.NullString
		}
		var kids []child
		rows, err := tx.QueryContext(ctx, `SELECT id, slug, full_slug FROM categories WHERE parent_id = ? ORDER BY id`, id)
		if err != nil {
			h.fail(w, err)
			return
		}
		for rows.Next() {
			var c child
			if err := rows.Scan(&c.id, &c.slug, &c.full); err != nil {
				rows.Close()
				h.fail(w, err)
				return
			}
			kids = append(kids, c)
		}
		rows.Close()
		for _, c := range kids {
			childFull := newFull + "/" + c.slug
			if c.full.Valid && c.full.String == childFull {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE categories SET full_slug = ?, updated_at = ? WHERE id = ?`, childFull, nowIn(h.location), c.id); err != nil {
				h.fail(w, err)
				return
			}
			if err := h.roleAudit(r, tx, audit.Entry{Event: "updated", AuditableType: categoryMorph, AuditableID: c.id,
				Old: phpstr.OrderedObject{{Key: "full_slug", Value: str(c.full)}}, New: phpstr.OrderedObject{{Key: "full_slug", Value: childFull}}}); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	var sets []string
	var args []any
	for _, column := range []string{"slug", "name", "description", "parent_id", "full_slug", "sort"} {
		value, given := next[column]
		if !given || sameRaw(value, current[column]) {
			continue
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: current[column]})
		newValues = append(newValues, phpstr.KeyValue{Key: column, Value: value})
		sets = append(sets, "`"+column+"` = ?")
		args = append(args, value)
	}
	if len(sets) > 0 {
		sets = append(sets, "updated_at = ?")
		args = append(args, nowIn(h.location), id)
		if _, err := tx.ExecContext(ctx, "UPDATE categories SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := h.roleAudit(r, tx, audit.Entry{Event: "updated", AuditableType: categoryMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.respondCategory(w, r, id, in, http.StatusOK)
}

func (h *Handlers) DestroyCategory(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.categories.delete") {
		return
	}
	id, ok := h.findID(w, r, "category", "categories", categoryMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var slug, name string
	var description, image, full sql.NullString
	var parent, sort sql.NullInt64
	var products, children int64
	if err := h.db.QueryRowContext(ctx, `SELECT slug, name, description, image, parent_id, full_slug, sort,
		(SELECT COUNT(*) FROM products x WHERE x.category_id = c.id), (SELECT COUNT(*) FROM categories y WHERE y.parent_id = c.id)
		FROM categories c WHERE id = ?`, id).Scan(&slug, &name, &description, &image, &parent, &full, &sort, &products, &children); err != nil {
		h.fail(w, err)
		return
	}
	if products > 0 {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Move or delete the products in this category first.", "")
		return
	}
	if children > 0 {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Move or delete the subcategories first.", "")
		return
	}
	root := h.publicRoot()
	if image.Valid && image.String != "" && root == "" {
		reqctx.ToLaravel(w, r)
		return
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	num := func(v sql.NullInt64) any {
		if v.Valid {
			return v.Int64
		}
		return nil
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.roleAudit(r, tx, audit.Entry{Event: "deleted", AuditableType: categoryMorph, AuditableID: id, Old: phpstr.OrderedObject{
		{Key: "id", Value: id}, {Key: "slug", Value: slug}, {Key: "name", Value: name}, {Key: "description", Value: str(description)},
		{Key: "image", Value: str(image)}, {Key: "parent_id", Value: num(parent)}, {Key: "full_slug", Value: str(full)}, {Key: "sort", Value: num(sort)},
		{Key: "products_count", Value: products}, {Key: "children_count", Value: children},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	if image.Valid {
		laravel.DeletePublic(root, image.String)
	}
	noContent(w)
}
