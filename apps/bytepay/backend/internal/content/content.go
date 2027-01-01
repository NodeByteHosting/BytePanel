package content

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/cache"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/paginate"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/richcontent"
	"nodebytehosting/bytepay-backend/internal/richtext"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const categoryModel = `Paymenter\Extensions\Others\Knowledgebase\Models\KnowledgeCategory`

type Handlers struct {
	db         *sql.DB
	settings   *settings.Store
	location   *time.Location
	log        *slog.Logger
	cache      *cache.Cache
	activation *Activation
}

func New(db *sql.DB, store *settings.Store, location *time.Location, log *slog.Logger) *Handlers {
	return &Handlers{db: db, settings: store, location: location, log: log}
}

type categoryOut struct {
	Slug          string         `json:"slug"`
	Name          string         `json:"name"`
	Description   *string        `json:"description"`
	ArticlesCount int64          `json:"articles_count"`
	Children      *[]categoryOut `json:"children,omitempty"`
}

type categoryRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type articleOut struct {
	Slug        string            `json:"slug"`
	Title       string            `json:"title"`
	Summary     string            `json:"summary"`
	Category    *categoryRef      `json:"category"`
	Views       int64             `json:"views"`
	UpdatedAt   laravel.Timestamp `json:"updated_at"`
	PublishedAt laravel.Timestamp `json:"published_at"`
}

const published = `a.is_active = 1 AND (a.published_at IS NULL OR a.published_at <= ?)`

func (h *Handlers) now() time.Time { return time.Now().In(h.location) }

func (h *Handlers) visible(alias string) string {
	return alias + `.is_active = 1 AND (
		EXISTS (SELECT 1 FROM ext_kb_articles a WHERE a.category_id = ` + alias + `.id AND ` + published + `)
		OR EXISTS (SELECT 1 FROM ext_kb_categories ch WHERE ch.parent_id = ` + alias + `.id AND ch.is_active = 1
			AND EXISTS (SELECT 1 FROM ext_kb_articles a WHERE a.category_id = ch.id AND ` + published + `)))`
}

func (h *Handlers) requireExtension(w http.ResponseWriter, r *http.Request, name string) bool {
	enabled, err := h.settings.ExtensionEnabled(r.Context(), name)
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

func (h *Handlers) Knowledgebase(w http.ResponseWriter, r *http.Request) {
	if !h.requireExtension(w, r, "Knowledgebase") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()

	errs := validate.New(ctx)
	search := ""
	for key := range query {
		if len(key) > 7 && key[:7] == "search[" {
			errs.Add("search", "string", nil)
		}
	}
	if values, ok := query["search"]; ok && len(values) > 0 && values[0] != "" {
		search = values[0]
		if utf8.RuneCountInString(search) > 100 {
			errs.Add("search", "max.string", map[string]string{"max": "100"})
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	search = phpstr.Trim(search)
	now := h.now()

	top, err := h.categories(ctx, `c.parent_id IS NULL AND `+h.visible("c")+` ORDER BY c.sort_order, c.name`, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	for i := range top {
		children, err := h.categories(ctx, `c.parent_id = ? AND `+h.visible("c")+` ORDER BY c.sort_order, c.name`, top[i].id, now, now)
		if err != nil {
			h.fail(w, err)
			return
		}
		list := make([]categoryOut, 0, len(children))
		for _, child := range children {
			list = append(list, child.out)
		}
		top[i].out.Children = &list
	}
	categories := make([]categoryOut, 0, len(top))
	for _, c := range top {
		categories = append(categories, c.out)
	}

	data := map[string]any{"categories": categories, "popular": []articleOut{}, "results": nil}
	activeCategory := `EXISTS (SELECT 1 FROM ext_kb_categories c WHERE c.id = a.category_id AND c.is_active = 1)`
	if search == "" {
		popular, err := h.articles(ctx, published+` AND `+activeCategory+` ORDER BY a.view_count DESC, a.title LIMIT 6`, now)
		if err != nil {
			h.fail(w, err)
			return
		}
		data["popular"] = popular
	} else {
		like := "%" + search + "%"
		results, err := h.articles(ctx, published+` AND `+activeCategory+` AND (a.title LIKE ? OR a.summary LIKE ? OR a.content LIKE ?) ORDER BY a.sort_order, a.title LIMIT 30`, now, like, like, like)
		if err != nil {
			h.fail(w, err)
			return
		}
		data["results"] = results
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (h *Handlers) KnowledgebaseCategory(w http.ResponseWriter, r *http.Request) {
	if !h.requireExtension(w, r, "Knowledgebase") {
		return
	}
	ctx := r.Context()
	now := h.now()

	found, err := h.categories(ctx, `c.is_active = 1 AND c.slug = ? ORDER BY c.id LIMIT 1`, r.PathValue("category"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(found) == 0 {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+categoryModel+"].", "")
		return
	}
	cat := found[0]

	var parent any
	if cat.parentID.Valid {
		parents, err := h.categories(ctx, `c.id = ? AND c.is_active = 1`, cat.parentID.Int64)
		if err != nil {
			h.fail(w, err)
			return
		}
		if len(parents) > 0 {
			parent = parents[0].out
		}
	}
	children, err := h.categories(ctx, `c.parent_id = ? AND `+h.visible("c")+` ORDER BY c.sort_order, c.name`, cat.id, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	childList := make([]categoryOut, 0, len(children))
	for _, child := range children {
		childList = append(childList, child.out)
	}
	articles, err := h.articles(ctx, `a.category_id = ? AND `+published+` ORDER BY a.sort_order, a.title`, cat.id, now)
	if err != nil {
		h.fail(w, err)
		return
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"slug":           cat.out.Slug,
		"name":           cat.out.Name,
		"description":    cat.out.Description,
		"articles_count": cat.out.ArticlesCount,
		"parent":         parent,
		"children":       childList,
		"articles":       articles,
	}})
}

type categoryRow struct {
	id       int64
	parentID sql.NullInt64
	out      categoryOut
}

func (h *Handlers) categories(ctx context.Context, where string, args ...any) ([]categoryRow, error) {
	now := h.now()
	rows, err := h.db.QueryContext(ctx,
		`SELECT c.id, c.parent_id, c.slug, c.name, c.description,
			(SELECT COUNT(*) FROM ext_kb_articles a WHERE a.category_id = c.id AND `+published+`)
		FROM ext_kb_categories c WHERE `+where, append([]any{now}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []categoryRow
	for rows.Next() {
		var c categoryRow
		var description sql.NullString
		if err := rows.Scan(&c.id, &c.parentID, &c.out.Slug, &c.out.Name, &description, &c.out.ArticlesCount); err != nil {
			return nil, err
		}
		if description.Valid {
			c.out.Description = &description.String
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (h *Handlers) articles(ctx context.Context, where string, args ...any) ([]articleOut, error) {
	rows, err := h.db.QueryContext(ctx,
		`SELECT a.slug, a.title, a.summary, a.content, a.view_count, a.updated_at, a.published_at, c.slug, c.name
		FROM ext_kb_articles a LEFT JOIN ext_kb_categories c ON c.id = a.category_id WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []articleOut{}
	for rows.Next() {
		var a articleOut
		var summary, body, categorySlug, categoryName sql.NullString
		if err := rows.Scan(&a.Slug, &a.Title, &summary, &body, &a.Views, &a.UpdatedAt, &a.PublishedAt, &categorySlug, &categoryName); err != nil {
			return nil, err
		}
		a.Summary = summaryOr(summary, body, 160)
		if categorySlug.Valid {
			a.Category = &categoryRef{Slug: categorySlug.String, Name: categoryName.String}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type announcementOut struct {
	Slug        string            `json:"slug"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	PublishedAt laravel.Timestamp `json:"published_at"`
}

func (h *Handlers) Announcements(w http.ResponseWriter, r *http.Request) {
	if !h.requireExtension(w, r, "Announcements") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()

	perPage := int64(10)
	if values, ok := query["per_page"]; ok && len(values) > 0 && values[0] != "" {
		perPage = phpInt(values[0])
	}
	perPage = min(max(perPage, 1), 50)
	page := paginate.CurrentPage(query.Get("page"))
	now := h.now()

	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ext_announcements WHERE is_active = 1 AND published_at IS NOT NULL AND published_at <= ?`, now).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	rows, err := h.db.QueryContext(ctx,
		`SELECT slug, title, description, content, published_at FROM ext_announcements
		WHERE is_active = 1 AND published_at IS NOT NULL AND published_at <= ?
		ORDER BY published_at DESC LIMIT ? OFFSET ?`, now, perPage, (int64(page)-1)*perPage)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer rows.Close()
	items := []announcementOut{}
	for rows.Next() {
		var a announcementOut
		var description, body sql.NullString
		if err := rows.Scan(&a.Slug, &a.Title, &description, &body, &a.PublishedAt); err != nil {
			h.fail(w, err)
			return
		}
		a.Description = summaryOr(description, body, 200)
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		h.fail(w, err)
		return
	}

	lastPage := max((total+int(perPage)-1)/int(perPage), 1)
	var from, to *int
	if len(items) > 0 {
		f := (page-1)*int(perPage) + 1
		t := f + len(items) - 1
		from, to = &f, &t
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{
		"data": items,
		"meta": map[string]any{
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
			"from":         from,
			"to":           to,
		},
	})
}

func summaryOr(summary, body sql.NullString, limit int) string {
	if summary.Valid && summary.String != "" && summary.String != "0" {
		return summary.String
	}
	html := ""
	if rendered := richtext.ToHTML(&body.String); rendered != nil {
		html = *rendered
	}
	return phpstr.Excerpt(html, limit)
}

func phpInt(raw string) int64 {
	n := int64(0)
	i := 0
	for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t' || raw[i] == '\n' || raw[i] == '\r' || raw[i] == '\v' || raw[i] == '\f') {
		i++
	}
	start := i
	if i < len(raw) && (raw[i] == '+' || raw[i] == '-') {
		i++
	}
	for i < len(raw) && raw[i] >= '0' && raw[i] <= '9' {
		i++
	}
	if parsed, err := strconv.ParseInt(raw[start:i], 10, 64); err == nil {
		n = parsed
	}
	return n
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	h.log.Error("content request failed", "error", err)
	laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
}

func (h *Handlers) Announcement(w http.ResponseWriter, r *http.Request) {
	if !h.requireExtension(w, r, "Announcements") {
		return
	}
	ctx := r.Context()
	var a announcementOut
	var description, body sql.NullString
	err := h.db.QueryRowContext(ctx, `SELECT slug, title, description, content, published_at FROM ext_announcements
		WHERE is_active = 1 AND published_at IS NOT NULL AND published_at <= ? AND slug = ?
		ORDER BY published_at DESC LIMIT 1`, h.now(), r.PathValue("announcement")).Scan(&a.Slug, &a.Title, &description, &body, &a.PublishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [Paymenter\Extensions\Others\Announcements\Models\Announcement].`, "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	a.Description = summaryOr(description, body, 200)
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"slug": a.Slug, "title": a.Title, "description": a.Description, "published_at": a.PublishedAt,
		"html": richcontent.SafeHTML(body.String),
	}})
}
