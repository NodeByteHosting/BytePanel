package content

import (
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/cache"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/richcontent"
)

const articleModel = `Paymenter\Extensions\Others\Knowledgebase\Models\KnowledgeArticle`

func (h *Handlers) WithCache(shared *cache.Cache) *Handlers {
	h.cache = shared
	return h
}

func (h *Handlers) KnowledgebaseArticle(w http.ResponseWriter, r *http.Request) {
	if !h.requireExtension(w, r, "Knowledgebase") {
		return
	}
	if h.cache == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	ctx := r.Context()
	now := h.now()
	var id int64
	var categoryID sql.NullInt64
	var body sql.NullString
	err := h.db.QueryRowContext(ctx, `SELECT a.id, a.category_id, a.content FROM ext_kb_articles a WHERE `+published+` AND a.slug = ? ORDER BY a.id LIMIT 1`, now, r.PathValue("article")).Scan(&id, &categoryID, &body)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+articleModel+"].", "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	var category []categoryRow
	if categoryID.Valid {
		if category, err = h.categories(ctx, `c.id = ?`, categoryID.Int64); err != nil {
			h.fail(w, err)
			return
		}
	}
	var active bool
	if len(category) > 0 {
		if err := h.db.QueryRowContext(ctx, `SELECT is_active FROM ext_kb_categories WHERE id = ?`, categoryID.Int64).Scan(&active); err != nil {
			h.fail(w, err)
			return
		}
	}
	if !active {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return
	}

	found, err := h.articles(ctx, `a.id = ?`, id)
	if err != nil || len(found) == 0 {
		h.fail(w, err)
		return
	}
	article := found[0]

	sum := sha1.Sum([]byte(reqctx.ClientIP(ctx)))
	counted, err := h.cache.Add(ctx, "kb-view:"+strconv.FormatInt(id, 10)+":"+hex.EncodeToString(sum[:]), true, time.Hour)
	if err != nil {
		h.fail(w, err)
		return
	}
	if counted {
		if _, err := h.db.ExecContext(ctx, `UPDATE ext_kb_articles SET view_count = view_count + 1, updated_at = ? WHERE id = ?`, now.Truncate(time.Second), id); err != nil {
			h.fail(w, err)
			return
		}
		article.Views++
	}

	type link struct {
		Slug  string `json:"slug"`
		Title string `json:"title"`
	}
	var previous, next *link
	rows, err := h.db.QueryContext(ctx, `SELECT a.id, a.slug, a.title FROM ext_kb_articles a WHERE a.category_id = ? AND `+published+` ORDER BY a.sort_order, a.title`, categoryID.Int64, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	var siblings []struct {
		id   int64
		link link
	}
	for rows.Next() {
		var s struct {
			id   int64
			link link
		}
		if err := rows.Scan(&s.id, &s.link.Slug, &s.link.Title); err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		siblings = append(siblings, s)
	}
	rows.Close()
	for i, s := range siblings {
		if s.id != id {
			continue
		}
		if i > 0 {
			previous = &siblings[i-1].link
		}
		if i+1 < len(siblings) {
			next = &siblings[i+1].link
		}
	}

	var parent any
	if category[0].parentID.Valid {
		parents, err := h.categories(ctx, `c.id = ? AND c.is_active = 1`, category[0].parentID.Int64)
		if err != nil {
			h.fail(w, err)
			return
		}
		if len(parents) > 0 {
			parent = map[string]any{"slug": parents[0].out.Slug, "name": parents[0].out.Name, "description": parents[0].out.Description, "articles_count": parents[0].out.ArticlesCount}
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"slug": article.Slug, "title": article.Title, "summary": article.Summary, "category": article.Category,
		"views": article.Views, "updated_at": article.UpdatedAt, "published_at": article.PublishedAt,
		"html": richcontent.SafeHTML(body.String), "category_parent": parent, "previous": previous, "next": next,
	}})
}
