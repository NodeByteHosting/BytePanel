package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
)

func (h *Handlers) loadServiceForPricing(ctx context.Context, id int64) (*upgradeService, error) {
	var user int64
	if err := h.db.QueryRowContext(ctx, `SELECT user_id FROM services WHERE id = ?`, id).Scan(&user); err != nil {
		return nil, err
	}
	svc, err := h.upgradeService(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if svc == nil {
		return nil, sql.ErrNoRows
	}
	return svc, nil
}

func (h *Handlers) ServicePrice(ctx context.Context, id int64) (string, error) {
	svc, err := h.loadServiceForPricing(ctx, id)
	if err != nil {
		return "", err
	}
	childIDs := []int64{}
	for _, c := range svc.configs {
		if c.valueID.Valid {
			childIDs = append(childIDs, c.valueID.Int64)
		}
	}
	childPlans, err := h.plans(ctx, optionMorph, unique(childIDs))
	if err != nil {
		return "", err
	}
	pr, err := h.pricing(ctx, map[int64][]*plan{svc.productID: {svc.plan}}, childPlans)
	if err != nil {
		return "", err
	}
	price, err := h.servicePrice(ctx, pr, svc, childPlans)
	if err != nil {
		return "", err
	}
	return money.NumberFormat(price, 2, ".", ""), nil
}

func (h *Handlers) StoredUpgradePrice(ctx context.Context, upgradeID int64) (float64, error) {
	var serviceID, productID int64
	if err := h.db.QueryRowContext(ctx, `SELECT service_id, product_id FROM service_upgrades WHERE id = ?`, upgradeID).Scan(&serviceID, &productID); err != nil {
		return 0, err
	}
	svc, err := h.loadServiceForPricing(ctx, serviceID)
	if err != nil {
		return 0, err
	}
	products, err := h.loadProducts(ctx, unique([]int64{svc.productID, productID}))
	if err != nil {
		return 0, err
	}
	var from, to *product
	for _, p := range products {
		if p.id == svc.productID {
			from = p
		}
		if p.id == productID {
			to = p
		}
	}
	if from == nil || to == nil {
		return 0, errors.New("upgrade product missing")
	}
	rows, err := h.db.QueryContext(ctx, `SELECT config_option_id, config_value_id FROM service_configs WHERE configurable_type = ? AND configurable_id = ? ORDER BY id`, upgradeMorph, upgradeID)
	if err != nil {
		return 0, err
	}
	var options []upgradeOption
	selected := laravel.Object{}
	childIDs := []int64{}
	for rows.Next() {
		var option int64
		var value sql.NullInt64
		if err := rows.Scan(&option, &value); err != nil {
			rows.Close()
			return 0, err
		}
		if !value.Valid {
			continue
		}
		options = append(options, upgradeOption{id: option, children: []optionChild{{ID: value.Int64}}})
		selected = append(selected, laravel.Pair{Key: strconv.FormatInt(option, 10), Value: value.Int64})
		childIDs = append(childIDs, value.Int64)
	}
	rows.Close()
	for _, c := range svc.configs {
		if c.valueID.Valid {
			childIDs = append(childIDs, c.valueID.Int64)
		}
	}
	childPlans, err := h.plans(ctx, optionMorph, unique(childIDs))
	if err != nil {
		return 0, err
	}
	pr, err := h.pricing(ctx, map[int64][]*plan{from.id: from.plans, to.id: to.plans}, childPlans)
	if err != nil {
		return 0, err
	}
	return h.upgradeQuote(ctx, pr, svc, from, to, options, selected, childPlans)
}
