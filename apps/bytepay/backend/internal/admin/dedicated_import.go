package admin

import (
	"database/sql"
	"errors"
	"net/http"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
)

func (h *Handlers) hetznerRobotConfigured(r *http.Request) (bool, error) {
	var id int64
	err := h.db.QueryRowContext(r.Context(), "SELECT id FROM extensions WHERE extension = 'HetznerRobot' AND type = 'server' AND deleted_at IS NULL ORDER BY id LIMIT 1").Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (h *Handlers) DedicatedImport(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.create") {
		return
	}
	configured, err := h.hetznerRobotConfigured(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	if configured {
		reqctx.ToLaravel(w, r)
		return
	}
	ctx := r.Context()
	categories := []any{}
	err = h.each(ctx, "SELECT id, name FROM categories ORDER BY name", nil, func(rows *sql.Rows) error {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return err
		}
		categories = append(categories, map[string]any{"id": id, "name": name})
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	currencies := []any{}
	err = h.each(ctx, "SELECT code FROM currencies ORDER BY code", nil, func(rows *sql.Rows) error {
		var code string
		if err := rows.Scan(&code); err != nil {
			return err
		}
		currencies = append(currencies, code)
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"configured": false,
		"error":      nil,
		"products":   []any{},
		"categories": categories,
		"currencies": currencies,
	}})
}

func (h *Handlers) StoreDedicatedImport(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.products.create") {
		return
	}
	configured, err := h.hetznerRobotConfigured(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	if configured {
		reqctx.ToLaravel(w, r)
		return
	}
	laravel.WriteError(w, http.StatusUnprocessableEntity, "Set up the HetznerRobot server extension first.", "")
}
