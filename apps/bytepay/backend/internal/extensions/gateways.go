package extensions

import (
	"context"
	"database/sql"

	"nodebytehosting/bytepay-backend/internal/settings"
)

const gatewayMorph = `App\Models\Gateway`

type Gateway struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Icon      *string `json:"icon"`
	Extension string  `json:"-"`
}

func Gateways(ctx context.Context, db *sql.DB) ([]Gateway, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, name, extension FROM extensions WHERE type = 'gateway' AND deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Gateway{}
	for rows.Next() {
		var g Gateway
		if err := rows.Scan(&g.ID, &g.Name, &g.Extension); err != nil {
			return nil, err
		}
		if meta, ok := Lookup("gateway", g.Extension); ok && meta.Icon != nil && *meta.Icon != "" && *meta.Icon != "0" {
			g.Icon = meta.Icon
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func AgreementGateways(ctx context.Context, db *sql.DB, store *settings.Store) ([]Gateway, error) {
	all, err := Gateways(ctx, db)
	if err != nil {
		return nil, err
	}
	out := []Gateway{}
	for _, g := range all {
		supported := g.Extension == "Stripe"
		if g.Extension == "PayPal" {
			cfg, err := store.For(ctx, gatewayMorph, g.ID)
			if err != nil {
				return nil, err
			}
			supported = settings.Truthy(cfg["paypal_support_billing_agreements"])
		}
		if supported {
			out = append(out, g)
		}
	}
	return out, nil
}
