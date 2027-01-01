package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/settings"
)

func (h *Handlers) ProductOptions(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.viewAny") {
		return
	}
	ctx := r.Context()
	categories := []map[string]any{}
	if err := h.each(ctx, `SELECT c.id, c.name, c.slug, p.name FROM categories c LEFT JOIN categories p ON p.id = c.parent_id ORDER BY c.name`, nil, func(rows *sql.Rows) error {
		var id int64
		var name, slug string
		var parent sql.NullString
		if err := rows.Scan(&id, &name, &slug, &parent); err != nil {
			return err
		}
		categories = append(categories, map[string]any{"id": id, "name": name, "slug": slug, "parent": nullString(parent)})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	servers := []map[string]any{}
	if err := h.each(ctx, `SELECT id, name, extension FROM extensions WHERE type = 'server' AND deleted_at IS NULL ORDER BY name`, nil, func(rows *sql.Rows) error {
		var id int64
		var name, extension string
		if err := rows.Scan(&id, &name, &extension); err != nil {
			return err
		}
		servers = append(servers, map[string]any{"id": id, "name": name, "extension": extension})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	currencies := []map[string]any{}
	if err := h.each(ctx, `SELECT code, prefix, suffix FROM currencies ORDER BY code`, nil, func(rows *sql.Rows) error {
		var code string
		var prefix, suffix sql.NullString
		if err := rows.Scan(&code, &prefix, &suffix); err != nil {
			return err
		}
		currencies = append(currencies, map[string]any{"code": code, "prefix": nullString(prefix), "suffix": nullString(suffix)})
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	products := []idName{}
	if err := h.each(ctx, `SELECT id, name FROM products ORDER BY name`, nil, func(rows *sql.Rows) error {
		var p idName
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return err
		}
		products = append(products, p)
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"categories": categories, "servers": servers, "currencies": currencies, "products": products,
		"default_currency": h.setting(ctx, "default_currency"),
	}})
}

func (h *Handlers) Product(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.viewAny") {
		return
	}
	raw := r.PathValue("product")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Product] `+raw, "")
		return
	}
	h.writeProduct(w, r, id, http.StatusOK)
}

func (h *Handlers) writeProduct(w http.ResponseWriter, r *http.Request, id int64, status int) {
	if !authorize(w, r, "admin.products.viewAny") {
		return
	}
	ctx := r.Context()
	var err error
	var name, allowQuantity string
	var slug, description, image, emailTemplate sql.NullString
	var categoryID, stock, perUserLimit, serverID sql.NullInt64
	var hidden bool
	var services int64
	err = h.db.QueryRowContext(ctx,
		`SELECT name, slug, category_id, description, image, stock, per_user_limit, allow_quantity, email_template, hidden, server_id,
			(SELECT COUNT(*) FROM services s WHERE s.product_id = products.id)
		FROM products WHERE id = ?`, id,
	).Scan(&name, &slug, &categoryID, &description, &image, &stock, &perUserLimit, &allowQuantity, &emailTemplate, &hidden, &serverID, &services)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Product] `+strconv.FormatInt(id, 10), "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	serverFields := []any{}
	if serverID.Valid {
		server, err := h.findProductServer(ctx, serverID.Int64)
		if err != nil {
			h.fail(w, err)
			return
		}
		stored, err := h.productSettings(ctx, id)
		if err != nil {
			h.fail(w, err)
			return
		}
		serverFields, err = h.serverFields(ctx, server, stored)
		if errors.Is(err, servers.ErrNoProductConfig) && r.Method == http.MethodGet {
			reqctx.ToLaravel(w, r)
			return
		}
		if errors.Is(err, servers.ErrNoProductConfig) {
			serverFields, err = []any{phpstr.OrderedObject{
				{Key: "name", Value: "__error"}, {Key: "type", Value: "error"},
				{Key: "label", Value: "The server settings could not be loaded."}, {Key: "description", Value: "This server extension is not available."},
			}}, nil
		}
		if err != nil {
			h.fail(w, err)
			return
		}
	}

	planServices := map[int64]int64{}
	if err := h.each(ctx, `SELECT plan_id, COUNT(*) FROM services WHERE product_id = ? GROUP BY plan_id`, []any{id}, func(rows *sql.Rows) error {
		var planID sql.NullInt64
		var n int64
		if err := rows.Scan(&planID, &n); err != nil {
			return err
		}
		planServices[planID.Int64] = n
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	plans, err := h.presentPlans(ctx, `App\Models\Product`, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, plan := range plans {
		plan["services_count"] = planServices[plan["id"].(int64)]
	}
	upgrades := []int64{}
	if err := h.each(ctx, `SELECT p.id FROM product_upgrades pu JOIN products p ON p.id = pu.upgrade_id WHERE pu.product_id = ? ORDER BY pu.id`, []any{id}, func(rows *sql.Rows) error {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			return err
		}
		upgrades = append(upgrades, uid)
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}
	var imageURL *string
	if settings.Truthy(image.String) {
		url := laravel.StorageURL(image.String)
		imageURL = &url
	}
	laravel.WriteJSON(w, status, map[string]any{"data": map[string]any{
		"id": id, "name": name, "slug": nullString(slug), "category_id": nullInt(categoryID), "description": nullString(description),
		"image_url": imageURL, "stock": nullInt(stock), "per_user_limit": nullInt(perUserLimit), "allow_quantity": allowQuantity,
		"email_template": nullString(emailTemplate), "hidden": hidden, "services_count": services, "plans": plans,
		"upgrade_ids": upgrades, "server_id": nullInt(serverID), "server_fields": json.RawMessage(phpstr.JSONEncode(serverFields)),
	}})
}

func (h *Handlers) Category(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.categories.viewAny") {
		return
	}
	raw := r.PathValue("category")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Category] `+raw, "")
		return
	}
	var name, slug string
	var description, image, fullSlug sql.NullString
	var parentID, sort sql.NullInt64
	var products, children int64
	err = h.db.QueryRowContext(r.Context(),
		`SELECT c.name, c.slug, c.full_slug, c.description, c.parent_id, c.sort, c.image,
			(SELECT COUNT(*) FROM products p WHERE p.category_id = c.id), (SELECT COUNT(*) FROM categories ch WHERE ch.parent_id = c.id)
		FROM categories c WHERE c.id = ?`, id,
	).Scan(&name, &slug, &fullSlug, &description, &parentID, &sort, &image, &products, &children)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Category] `+strconv.FormatInt(id, 10), "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	var imageURL *string
	if settings.Truthy(image.String) {
		url := h.appURL + "/storage/" + strings.TrimLeft(image.String, "/")
		imageURL = &url
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"id": id, "name": name, "slug": slug, "full_slug": nullString(fullSlug), "description": nullString(description),
		"parent_id": nullInt(parentID), "sort": nullInt(sort), "image_url": imageURL,
		"products_count": products, "children_count": children,
	}})
}
