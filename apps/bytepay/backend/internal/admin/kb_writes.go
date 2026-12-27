package admin

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	kbCategoryMorph = `Paymenter\Extensions\Others\Knowledgebase\Models\KnowledgeCategory`
	kbArticleMorph  = `Paymenter\Extensions\Others\Knowledgebase\Models\KnowledgeArticle`
)

func (h *Handlers) uniqueSlug(w http.ResponseWriter, r *http.Request, errs *validate.Errors, input phpstr.OrderedObject, table string, ignore int64) (field, bool) {
	slug := requiredString(errs, input, "slug", 255)
	if s, ok := slug.value.(string); ok {
		if !alphaDash.MatchString(s) {
			errs.Add("slug", "alpha_dash", nil)
		}
		var taken bool
		if err := h.db.QueryRowContext(r.Context(), "SELECT EXISTS (SELECT 1 FROM `"+table+"` WHERE slug = ? AND id != ?)", s, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return slug, false
		}
		if taken {
			errs.Add("slug", "unique", nil)
		}
	}
	return slug, true
}

func (h *Handlers) existingID(w http.ResponseWriter, r *http.Request, errs *validate.Errors, f field, key, table string) bool {
	if f.value == nil {
		return true
	}
	id, ok := integerValue(f.value)
	exists := false
	if ok {
		var err error
		if exists, err = h.rowExists(r, table, id); err != nil {
			h.fail(w, err)
			return false
		}
	}
	if !exists {
		errs.Add(key, "exists", nil)
	}
	return true
}

func booleanField(errs *validate.Errors, input phpstr.OrderedObject, key string, fallback bool) any {
	f := lookup(input, key)
	if !f.present || f.value == nil {
		if f.present {
			errs.Add(key, "boolean", nil)
		}
		return fallback
	}
	if _, ok := laravelBool(f.value); !ok {
		errs.Add(key, "boolean", nil)
	}
	return phpValue(f.value)
}

type kbCategoryInput struct {
	name, slug  string
	description any
	parent      any
	sort        any
	active      any
}

func (h *Handlers) readKBCategory(w http.ResponseWriter, r *http.Request, self int64) (*kbCategoryInput, bool) {
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	name := requiredString(errs, input, "name", 255)
	slug, ok := h.uniqueSlug(w, r, errs, input, "ext_kb_categories", self)
	if !ok {
		return nil, false
	}
	description := nullableString(errs, input, "description", 65535)
	parent, ok := nullableInteger(errs, input, "parent_id", noLimit, noLimit)
	if !ok {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	if !h.existingID(w, r, errs, parent, "parent_id", "ext_kb_categories") {
		return nil, false
	}
	sort, ok := nullableInteger(errs, input, "sort_order", 0, 65535)
	if !ok {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	in := &kbCategoryInput{active: booleanField(errs, input, "is_active", true)}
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
			err := h.db.QueryRowContext(ctx, `SELECT parent_id FROM ext_kb_categories WHERE id = ?`, current.Int64).Scan(&next)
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

	in.name, in.slug = name.text(), strings.ToLower(slug.text())
	in.description = description.value
	in.parent = phpValue(parent.value)
	in.sort = phpValue(sort.value)
	if in.sort == nil {
		in.sort = int64(0)
	}
	return in, true
}

func (h *Handlers) respondKBCategory(w http.ResponseWriter, r *http.Request, id int64, parent any, status int) {
	var name, slug string
	var description sql.NullString
	var sort, articles, children int64
	var active bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT name, slug, description, sort_order, is_active,
		(SELECT COUNT(*) FROM ext_kb_articles a WHERE a.category_id = c.id), (SELECT COUNT(*) FROM ext_kb_categories ch WHERE ch.parent_id = c.id)
		FROM ext_kb_categories c WHERE id = ?`, id).Scan(&name, &slug, &description, &sort, &active, &articles, &children); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, status, map[string]any{"data": map[string]any{
		"id": id, "name": name, "slug": slug, "description": nullString(description), "parent_id": parent,
		"sort_order": sort, "is_active": active, "articles_count": articles, "children_count": children,
	}})
}

func (h *Handlers) StoreKBCategory(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Knowledgebase") || !authorize(w, r, "admin.knowledgebase.categories.create") {
		return
	}
	in, ok := h.readKBCategory(w, r, 0)
	if !ok {
		return
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	active, _ := laravelBool(in.active)
	res, err := h.db.ExecContext(r.Context(),
		`INSERT INTO ext_kb_categories (name, slug, description, parent_id, sort_order, is_active, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.name, in.slug, in.description, in.parent, in.sort, active, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	h.respondKBCategory(w, r, id, in.parent, http.StatusCreated)
}

func (h *Handlers) UpdateKBCategory(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Knowledgebase") || !authorize(w, r, "admin.knowledgebase.categories.update") {
		return
	}
	id, ok := h.findID(w, r, "category", "ext_kb_categories", kbCategoryMorph)
	if !ok {
		return
	}
	in, ok := h.readKBCategory(w, r, id)
	if !ok {
		return
	}
	ctx := r.Context()
	var name, slug string
	var description sql.NullString
	var parent sql.NullInt64
	var sort int64
	var active bool
	if err := h.db.QueryRowContext(ctx, `SELECT name, slug, description, parent_id, sort_order, is_active FROM ext_kb_categories WHERE id = ?`, id).
		Scan(&name, &slug, &description, &parent, &sort, &active); err != nil {
		h.fail(w, err)
		return
	}
	nextActive, _ := laravelBool(in.active)
	var oldDescription, oldParent any
	if description.Valid {
		oldDescription = description.String
	}
	if parent.Valid {
		oldParent = parent.Int64
	}
	if name != in.name || slug != in.slug || !sameRaw(in.description, oldDescription) || !sameRaw(in.parent, oldParent) || !sameRaw(in.sort, sort) || nextActive != active {
		now := time.Now().In(h.location).Truncate(time.Second)
		if _, err := h.db.ExecContext(ctx,
			`UPDATE ext_kb_categories SET name = ?, slug = ?, description = ?, parent_id = ?, sort_order = ?, is_active = ?, updated_at = ? WHERE id = ?`,
			in.name, in.slug, in.description, in.parent, in.sort, nextActive, now, id); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.respondKBCategory(w, r, id, in.parent, http.StatusOK)
}

func (h *Handlers) DestroyKBCategory(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Knowledgebase") || !authorize(w, r, "admin.knowledgebase.categories.delete") {
		return
	}
	id, ok := h.findID(w, r, "category", "ext_kb_categories", kbCategoryMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var articles, children int64
	if err := h.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM ext_kb_articles WHERE category_id = ?), (SELECT COUNT(*) FROM ext_kb_categories WHERE parent_id = ?)`, id, id).Scan(&articles, &children); err != nil {
		h.fail(w, err)
		return
	}
	if articles > 0 {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Move or delete the articles in this category first.", "")
		return
	}
	if children > 0 {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Move or delete the subcategories first.", "")
		return
	}
	if _, err := h.db.ExecContext(ctx, `DELETE FROM ext_kb_categories WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}

type kbArticleInput struct {
	category              any
	title, slug, content  string
	summary, active, sort any
	published             any
}

func (h *Handlers) readKBArticle(w http.ResponseWriter, r *http.Request, self int64) (*kbArticleInput, bool) {
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	category := lookup(input, "category_id")
	if category.value == nil {
		errs.Add("category_id", "required", nil)
	} else {
		checked, ok := nullableInteger(errs, input, "category_id", noLimit, noLimit)
		if !ok {
			reqctx.ToLaravel(w, r)
			return nil, false
		}
		if !h.existingID(w, r, errs, checked, "category_id", "ext_kb_categories") {
			return nil, false
		}
	}
	title := requiredString(errs, input, "title", 255)
	slug, ok := h.uniqueSlug(w, r, errs, input, "ext_kb_articles", self)
	if !ok {
		return nil, false
	}
	summary := nullableString(errs, input, "summary", 255)
	content := requiredString(errs, input, "content", 500000)
	in := &kbArticleInput{active: booleanField(errs, input, "is_active", true)}
	sort, ok := nullableInteger(errs, input, "sort_order", 0, 65535)
	if !ok {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	switch v := lookup(input, "published_at").value.(type) {
	case nil:
	case string:
		t, _, ok := parseInputDate(v, h.location)
		if !ok {
			reqctx.ToLaravel(w, r)
			return nil, false
		}
		in.published = t.In(h.location).Format("2006-01-02 15:04:05")
	default:
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}
	in.category = phpValue(category.value)
	in.title, in.slug, in.content = title.text(), strings.ToLower(slug.text()), content.text()
	in.summary = summary.value
	in.sort = phpValue(sort.value)
	if in.sort == nil {
		in.sort = int64(0)
	}
	return in, true
}

func (h *Handlers) respondKBArticle(w http.ResponseWriter, r *http.Request, id int64, status int) {
	var data map[string]any
	if err := h.each(r.Context(), articleSelect+` WHERE a.id = ?`, []any{id}, func(rows *sql.Rows) error {
		item, _, err := scanArticle(rows)
		data = item
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, status, map[string]any{"data": data})
}

func (h *Handlers) StoreKBArticle(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Knowledgebase") || !authorize(w, r, "admin.knowledgebase.articles.create") {
		return
	}
	in, ok := h.readKBArticle(w, r, 0)
	if !ok {
		return
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	active, _ := laravelBool(in.active)
	res, err := h.db.ExecContext(r.Context(),
		`INSERT INTO ext_kb_articles (category_id, title, slug, summary, content, is_active, sort_order, published_at, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.category, in.title, in.slug, in.summary, in.content, active, in.sort, in.published, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	h.respondKBArticle(w, r, id, http.StatusCreated)
}

func (h *Handlers) UpdateKBArticle(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Knowledgebase") || !authorize(w, r, "admin.knowledgebase.articles.update") {
		return
	}
	id, ok := h.findID(w, r, "article", "ext_kb_articles", kbArticleMorph)
	if !ok {
		return
	}
	in, ok := h.readKBArticle(w, r, id)
	if !ok {
		return
	}
	ctx := r.Context()
	var title, slug string
	var category sql.NullInt64
	var summary, content, published sql.NullString
	var sort int64
	var active bool
	if err := h.db.QueryRowContext(ctx, `SELECT category_id, title, slug, summary, content, is_active, sort_order, DATE_FORMAT(published_at, '%Y-%m-%d %H:%i:%s') FROM ext_kb_articles WHERE id = ?`, id).
		Scan(&category, &title, &slug, &summary, &content, &active, &sort, &published); err != nil {
		h.fail(w, err)
		return
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	var oldCategory any
	if category.Valid {
		oldCategory = category.Int64
	}
	nextActive, _ := laravelBool(in.active)
	if !sameRaw(in.category, oldCategory) || title != in.title || slug != in.slug || !sameRaw(in.summary, str(summary)) || !content.Valid || content.String != in.content ||
		nextActive != active || !sameRaw(in.sort, sort) || in.published != str(published) {
		now := time.Now().In(h.location).Truncate(time.Second)
		if _, err := h.db.ExecContext(ctx,
			`UPDATE ext_kb_articles SET category_id = ?, title = ?, slug = ?, summary = ?, content = ?, is_active = ?, sort_order = ?, published_at = ?, updated_at = ? WHERE id = ?`,
			in.category, in.title, in.slug, in.summary, in.content, nextActive, in.sort, in.published, now, id); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.respondKBArticle(w, r, id, http.StatusOK)
}

func (h *Handlers) DestroyKBArticle(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Knowledgebase") || !authorize(w, r, "admin.knowledgebase.articles.delete") {
		return
	}
	id, ok := h.findID(w, r, "article", "ext_kb_articles", kbArticleMorph)
	if !ok {
		return
	}
	if _, err := h.db.ExecContext(r.Context(), `DELETE FROM ext_kb_articles WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}
