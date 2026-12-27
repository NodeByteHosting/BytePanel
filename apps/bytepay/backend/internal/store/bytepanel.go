package store

import (
	"net/http"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/settings"
)

type bytePanelSettings struct {
	PlanID            *string `json:"plan_id"`
	EggID             *string `json:"egg_id"`
	LocationID        *string `json:"location_id"`
	CanSelectGame     bool    `json:"can_select_game"`
	CanSelectLocation bool    `json:"can_select_location"`
}

type bytePanelProduct struct {
	*Product
	BytePanel bytePanelSettings `json:"bytepanel"`
}

func settingText(values map[string]any, key string) *string {
	value, _ := settings.PHPString(values[key])
	if value == "" {
		return nil
	}
	return &value
}

func (h *Handlers) BytePanelProducts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	products, err := h.products(ctx, false, `p.hidden = 0 AND p.server_id IN (SELECT id FROM extensions WHERE type = 'server' AND extension = ? AND deleted_at IS NULL) ORDER BY p.sort, p.id`, "BytePanel")
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]bytePanelProduct, 0, len(products))
	for _, product := range products {
		values, err := h.settings.For(ctx, productMorph, product.ID)
		if err != nil {
			h.fail(w, err)
			return
		}
		out = append(out, bytePanelProduct{Product: product, BytePanel: bytePanelSettings{
			PlanID:            settingText(values, "plan"),
			EggID:             settingText(values, "egg"),
			LocationID:        settingText(values, "location"),
			CanSelectGame:     settings.Truthy(values["customer_can_select_egg"]),
			CanSelectLocation: settings.Truthy(values["customer_can_select_location"]),
		}})
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}
