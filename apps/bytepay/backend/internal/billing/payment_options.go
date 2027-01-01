package billing

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/extensions"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
)

const creditMorph = `App\Models\Credit`

type savedMethod struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Type    *string `json:"type"`
	Expiry  *string `json:"expiry"`
	Gateway *string `json:"gateway"`
}

func (h *Handlers) PaymentOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := userID(r)
	raw := r.PathValue("invoice")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Invoice`, raw)
		return
	}

	var status, currencyCode string
	err = h.db.QueryRowContext(ctx, `SELECT status, currency_code FROM invoices WHERE user_id = ? AND id = ?`, user, id).Scan(&status, &currencyCode)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w, `App\Models\Invoice`, strconv.FormatInt(id, 10))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if status != "pending" {
		laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
			"payable": false, "credit": nil, "gateways": []any{}, "saved_methods": []any{}, "has_recurring_services": false,
		}})
		return
	}

	currencies, err := h.currencies(ctx, []string{currencyCode})
	if err != nil {
		h.fail(w, err)
		return
	}

	var credit any
	var deposit bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoice_items WHERE invoice_id = ? AND reference_type = ?)`, id, creditMorph).Scan(&deposit); err != nil {
		h.fail(w, err)
		return
	}
	if !deposit {
		var amount sql.NullString
		err := h.db.QueryRowContext(ctx, `SELECT amount FROM credits WHERE user_id = ? AND currency_code = ? AND amount > 0 ORDER BY id LIMIT 1`, user, currencyCode).Scan(&amount)
		switch {
		case err == nil:
			credit = money.Make(parseFloat(amount), currencies[currencyCode])
		case !errors.Is(err, sql.ErrNoRows):
			h.fail(w, err)
			return
		}
	}

	gateways, err := extensions.Gateways(ctx, h.db)
	if err != nil {
		h.fail(w, err)
		return
	}
	agreementGateways, err := extensions.AgreementGateways(ctx, h.db, h.settings)
	if err != nil {
		h.fail(w, err)
		return
	}
	allowed := map[int64]bool{}
	for _, g := range agreementGateways {
		allowed[g.ID] = true
	}

	rows, err := h.db.QueryContext(ctx,
		`SELECT b.ulid, b.name, b.type, b.expiry, b.gateway_id, e.name FROM billing_agreements b
		LEFT JOIN extensions e ON e.id = b.gateway_id AND e.type = 'gateway' AND e.deleted_at IS NULL
		WHERE b.user_id = ? AND b.deleted_at IS NULL ORDER BY b.id`, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	methods := []savedMethod{}
	for rows.Next() {
		var m savedMethod
		var kind, expiry, gateway sql.NullString
		var gatewayID sql.NullInt64
		if err := rows.Scan(&m.ID, &m.Name, &kind, &expiry, &gatewayID, &gateway); err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		if !gatewayID.Valid || !allowed[gatewayID.Int64] {
			continue
		}
		if kind.Valid {
			m.Type = &kind.String
		}
		m.Expiry = dateString(sql.NullTime{})
		if expiry.Valid {
			m.Expiry = dateOnlyString(expiry.String)
		}
		if gateway.Valid {
			m.Gateway = &gateway.String
		}
		methods = append(methods, m)
	}
	rows.Close()

	var recurring bool
	if err := h.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM invoice_items ii JOIN services s ON s.id = ii.reference_id JOIN plans p ON p.id = s.plan_id
		WHERE ii.invoice_id = ? AND ii.reference_type = ? AND p.type NOT IN ('one-time', 'free'))`, id, serviceMorph).Scan(&recurring); err != nil {
		h.fail(w, err)
		return
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"payable":                true,
		"credit":                 credit,
		"gateways":               gateways,
		"saved_methods":          methods,
		"has_recurring_services": recurring,
	}})
}

func dateOnlyString(value string) *string {
	if len(value) >= 10 && value[4] == '-' && value[7] == '-' {
		s := value[:10]
		return &s
	}
	return &value
}
