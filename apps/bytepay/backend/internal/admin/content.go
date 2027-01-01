package admin

import (
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) extensionGate(w http.ResponseWriter, r *http.Request, extension string) bool {
	enabled, err := h.settings.ExtensionEnabled(r.Context(), extension)
	if err != nil {
		h.fail(w, err)
		return false
	}
	if !enabled {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return false
	}
	return true
}

func (h *Handlers) KnowledgebaseCategories(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Knowledgebase") {
		return
	}
	ctx := r.Context()
	if !can(ctx, "admin.knowledgebase.categories.view") && !can(ctx, "admin.knowledgebase.articles.view") {
		laravel.WriteError(w, http.StatusForbidden, "You do not have permission to do this.", "")
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx,
		`SELECT c.id, c.name, c.slug, c.description, c.parent_id, c.sort_order, c.is_active,
			(SELECT COUNT(*) FROM ext_kb_articles a WHERE a.category_id = c.id), (SELECT COUNT(*) FROM ext_kb_categories ch WHERE ch.parent_id = c.id)
		FROM ext_kb_categories c ORDER BY c.sort_order, c.name`, nil, func(rows *sql.Rows) error {
			var id, sort, articles, children int64
			var name, slug string
			var description sql.NullString
			var parent sql.NullInt64
			var active bool
			if err := rows.Scan(&id, &name, &slug, &description, &parent, &sort, &active, &articles, &children); err != nil {
				return err
			}
			out = append(out, map[string]any{
				"id": id, "name": name, "slug": slug, "description": nullString(description), "parent_id": nullInt(parent),
				"sort_order": sort, "is_active": active, "articles_count": articles, "children_count": children,
			})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

const articleSelect = `SELECT a.id, a.category_id, c.name, a.title, a.slug, a.summary, a.is_active, a.sort_order, a.published_at, a.view_count, a.updated_at, a.content
	FROM ext_kb_articles a LEFT JOIN ext_kb_categories c ON c.id = a.category_id`

func scanArticle(rows *sql.Rows) (map[string]any, string, error) {
	var id, sort, views int64
	var categoryID sql.NullInt64
	var categoryName, summary, content sql.NullString
	var title, slug string
	var active bool
	var published, updated laravel.Timestamp
	if err := rows.Scan(&id, &categoryID, &categoryName, &title, &slug, &summary, &active, &sort, &published, &views, &updated, &content); err != nil {
		return nil, "", err
	}
	var category any
	if categoryID.Valid && categoryName.Valid {
		category = map[string]any{"id": categoryID.Int64, "name": categoryName.String}
	}
	return map[string]any{
		"id": id, "category": category, "title": title, "slug": slug, "summary": nullString(summary), "is_active": active,
		"sort_order": sort, "published_at": published, "view_count": views, "updated_at": updated,
	}, content.String, nil
}

func (h *Handlers) KnowledgebaseArticles(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Knowledgebase") || !authorize(w, r, "admin.knowledgebase.articles.view") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 100)
	category, hasCategory := errs.Int("category", query, nil, nil)
	status, _ := errs.In("status", query, "published", "scheduled", "draft")
	if errs.Failed() {
		errs.Write(w)
		return
	}
	now := time.Now().In(h.location)
	where := ` WHERE 1 = 1`
	var args []any
	if term := phpstr.Trim(search); term != "" {
		pattern := like(term)
		where += ` AND (a.title LIKE ? OR a.slug LIKE ?)`
		args = append(args, pattern, pattern)
	}
	if hasCategory && category != 0 {
		where += ` AND a.category_id = ?`
		args = append(args, category)
	}
	switch status {
	case "published":
		where += ` AND a.is_active = 1 AND (a.published_at IS NULL OR a.published_at <= ?)`
		args = append(args, now)
	case "scheduled":
		where += ` AND a.is_active = 1 AND a.published_at > ?`
		args = append(args, now)
	case "draft":
		where += ` AND a.is_active = 0`
	}
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ext_kb_articles a`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx, articleSelect+where+` ORDER BY a.sort_order, a.title LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset()), func(rows *sql.Rows) error {
		item, _, err := scanArticle(rows)
		if err == nil {
			out = append(out, item)
		}
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

func (h *Handlers) KnowledgebaseArticle(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Knowledgebase") || !authorize(w, r, "admin.knowledgebase.articles.view") {
		return
	}
	const model = `Paymenter\Extensions\Others\Knowledgebase\Models\KnowledgeArticle`
	raw := r.PathValue("article")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+model+"] "+raw, "")
		return
	}
	var data map[string]any
	if err := h.each(r.Context(), articleSelect+` WHERE a.id = ?`, []any{id}, func(rows *sql.Rows) error {
		item, content, err := scanArticle(rows)
		if err == nil {
			item["content"] = content
			data = item
		}
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	if data == nil {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+model+"] "+strconv.FormatInt(id, 10), "")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

const announcementSelect = `SELECT id, title, slug, description, is_active, published_at, updated_at, content FROM ext_announcements`

func scanAnnouncement(rows *sql.Rows) (map[string]any, string, error) {
	var id int64
	var title, slug string
	var description, content sql.NullString
	var active bool
	var published, updated laravel.Timestamp
	if err := rows.Scan(&id, &title, &slug, &description, &active, &published, &updated, &content); err != nil {
		return nil, "", err
	}
	return map[string]any{
		"id": id, "title": title, "slug": slug, "description": nullString(description), "is_active": active,
		"published_at": published, "updated_at": updated,
	}, content.String, nil
}

func (h *Handlers) Announcements(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Announcements") || !authorize(w, r, "admin.announcements.view") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 100)
	status, _ := errs.In("status", query, "published", "scheduled", "draft")
	if errs.Failed() {
		errs.Write(w)
		return
	}
	now := time.Now().In(h.location)
	where := ` WHERE 1 = 1`
	var args []any
	if term := phpstr.Trim(search); term != "" {
		pattern := like(term)
		where += ` AND (title LIKE ? OR slug LIKE ?)`
		args = append(args, pattern, pattern)
	}
	switch status {
	case "published":
		where += ` AND is_active = 1 AND published_at IS NOT NULL AND published_at <= ?`
		args = append(args, now)
	case "scheduled":
		where += ` AND is_active = 1 AND published_at > ?`
		args = append(args, now)
	case "draft":
		where += ` AND (is_active = 0 OR published_at IS NULL)`
	}
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ext_announcements`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	if err := h.each(ctx, announcementSelect+where+` ORDER BY published_at IS NULL DESC, published_at DESC, id DESC LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset()), func(rows *sql.Rows) error {
		item, _, err := scanAnnouncement(rows)
		if err == nil {
			out = append(out, item)
		}
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out))})
}

func (h *Handlers) Announcement(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Announcements") || !authorize(w, r, "admin.announcements.view") {
		return
	}
	const model = `Paymenter\Extensions\Others\Announcements\Models\Announcement`
	raw := r.PathValue("announcement")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+model+"] "+raw, "")
		return
	}
	var data map[string]any
	if err := h.each(r.Context(), announcementSelect+` WHERE id = ?`, []any{id}, func(rows *sql.Rows) error {
		item, content, err := scanAnnouncement(rows)
		if err == nil {
			item["content"] = content
			data = item
		}
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	if data == nil {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+model+"] "+strconv.FormatInt(id, 10), "")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}
