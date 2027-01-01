package store

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/fraud"
	"nodebytehosting/bytepay-backend/internal/servers"
	"sort"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/richtext"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const (
	productMorph = `App\Models\Product`
	optionMorph  = `App\Models\ConfigOption`
)

type Handlers struct {
	db        *sql.DB
	settings  *settings.Store
	location  *time.Location
	log       *slog.Logger
	events    *bridge.Client
	fraud     *fraud.Screener
	servers   *servers.Checkout
	provision func(ctx context.Context, service int64) error
	complete  func(ctx context.Context, r *http.Request, upgrade int64) error

	couponAttempts attemptLimiter
}

func New(db *sql.DB, store *settings.Store, location *time.Location, log *slog.Logger) *Handlers {
	return &Handlers{db: db, settings: store, location: location, log: log}
}

type categorySummary struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description *string `json:"description"`
	ImageURL    *string `json:"image_url"`
}

type categoryDetail struct {
	categorySummary
	Parent   *categoryRef      `json:"parent"`
	Children []categorySummary `json:"children"`
	Products []*Product        `json:"products"`
}

type categoryRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type category struct {
	id          int64
	name, slug  string
	description sql.NullString
	image       sql.NullString
	parentID    sql.NullInt64
}

const categoryColumns = `id, name, slug, description, image, parent_id`

const visibleCategory = `(EXISTS (SELECT 1 FROM categories child WHERE child.parent_id = categories.id)
	OR EXISTS (SELECT 1 FROM products p WHERE p.category_id = categories.id AND p.hidden = 0))`

func (h *Handlers) Categories(w http.ResponseWriter, r *http.Request) {
	list, err := h.categories(r.Context(), `parent_id IS NULL AND `+visibleCategory+` ORDER BY sort, id`)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]categorySummary, 0, len(list))
	for _, c := range list {
		out = append(out, c.summary())
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) Category(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	found, err := h.categories(ctx, `slug = ? ORDER BY id LIMIT 1`, r.PathValue("category"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(found) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Category].`, "")
		return
	}
	cat := found[0]

	tree, err := h.categoryTree(ctx, cat.id)
	if err != nil {
		h.fail(w, err)
		return
	}
	products, err := h.products(ctx, false, `p.category_id IN (`+placeholders(len(tree))+`) AND p.hidden = 0 ORDER BY p.category_id, p.sort, p.id`, anys(tree)...)
	if err != nil {
		h.fail(w, err)
		return
	}
	children, err := h.categories(ctx, `parent_id = ? AND `+visibleCategory+` ORDER BY sort, id`, cat.id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(products) == 0 && len(children) == 0 {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return
	}

	detail := categoryDetail{categorySummary: cat.summary(), Children: []categorySummary{}, Products: products}
	if cat.parentID.Valid {
		parents, err := h.categories(ctx, `id = ?`, cat.parentID.Int64)
		if err != nil {
			h.fail(w, err)
			return
		}
		if len(parents) > 0 {
			detail.Parent = &categoryRef{Slug: parents[0].slug, Name: parents[0].name}
		}
	}
	for _, child := range children {
		detail.Children = append(detail.Children, child.summary())
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": detail})
}

func (h *Handlers) Product(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	found, err := h.categories(ctx, `slug = ? ORDER BY id LIMIT 1`, r.PathValue("category"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(found) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Category].`, "")
		return
	}
	products, err := h.products(ctx, true, `p.category_id = ? AND p.slug = ? AND p.hidden = 0 ORDER BY p.id LIMIT 1`, found[0].id, r.PathValue("product"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(products) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Product].`, "")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": products[0]})
}

func (h *Handlers) categories(ctx context.Context, where string, args ...any) ([]category, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT `+categoryColumns+` FROM categories WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []category
	for rows.Next() {
		var c category
		if err := rows.Scan(&c.id, &c.name, &c.slug, &c.description, &c.image, &c.parentID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (h *Handlers) categoryTree(ctx context.Context, root int64) ([]int64, error) {
	ids := []int64{root}
	seen := map[int64]bool{root: true}
	level := []int64{root}
	for len(level) > 0 {
		rows, err := h.db.QueryContext(ctx, `SELECT id FROM categories WHERE parent_id IN (`+placeholders(len(level))+`)`, anys(level)...)
		if err != nil {
			return nil, err
		}
		var next []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			if !seen[id] {
				seen[id] = true
				next = append(next, id)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		ids = append(ids, next...)
		level = next
	}
	return ids, nil
}

func (c category) summary() categorySummary {
	return categorySummary{
		ID:          c.id,
		Name:        c.name,
		Slug:        c.slug,
		Description: richtext.ToHTML(nullable(c.description)),
		ImageURL:    storageURL(c.image),
	}
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	h.log.Error("store request failed", "error", err)
	laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
}

func storageURL(image sql.NullString) *string {
	if !image.Valid || image.String == "" || image.String == "0" {
		return nil
	}
	path := laravel.StorageURL(image.String)
	return &path
}

func nullable(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func anys[T any](values []T) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func stableSortBy[T any](items []T, key func(T) float64) {
	sort.SliceStable(items, func(i, j int) bool { return key(items[i]) < key(items[j]) })
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
