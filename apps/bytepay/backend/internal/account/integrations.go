package account

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/extensions"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const (
	gatewayMorph = `App\Models\Gateway`
	serviceMorph = `App\Models\Service`
)

type paymentMethod struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Type          *string `json:"type"`
	Expiry        *string `json:"expiry"`
	Gateway       *string `json:"gateway"`
	ServicesCount int64   `json:"services_count"`
	CreatedAt     *string `json:"created_at"`
}

func (h *Handlers) PaymentMethods(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := reqctx.UserID(ctx)

	rows, err := h.db.QueryContext(ctx,
		`SELECT b.ulid, b.name, b.type, b.expiry, b.created_at, e.name,
			(SELECT COUNT(*) FROM services s WHERE s.billing_agreement_id = b.id)
		FROM billing_agreements b
		LEFT JOIN extensions e ON e.id = b.gateway_id AND e.type = 'gateway' AND e.deleted_at IS NULL
		WHERE b.user_id = ? AND b.deleted_at IS NULL
		ORDER BY b.created_at DESC`, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	methods := []paymentMethod{}
	for rows.Next() {
		var m paymentMethod
		var kind, expiry, gateway sql.NullString
		var created sql.NullTime
		if err := rows.Scan(&m.ID, &m.Name, &kind, &expiry, &created, &gateway, &m.ServicesCount); err != nil {
			rows.Close()
			h.fail(w, err)
			return
		}
		m.Type, m.Expiry, m.Gateway = nullString(kind), dateOnly(expiry), nullString(gateway)
		if created.Valid {
			iso := created.Time.In(h.loc()).Format("2006-01-02T15:04:05-07:00")
			m.CreatedAt = &iso
		}
		methods = append(methods, m)
	}
	rows.Close()

	gateways, err := extensions.AgreementGateways(ctx, h.db, h.settings)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"methods": methods, "gateways": gateways}})
}

type affiliateStats struct {
	Code     string            `json:"code"`
	Visitors int64             `json:"visitors"`
	Signups  int64             `json:"signups"`
	Orders   int               `json:"orders"`
	Earnings []money.Money     `json:"earnings"`
	Recent   []affiliateRecent `json:"recent"`
}

type affiliateRecent struct {
	OrderID   int64             `json:"order_id"`
	CreatedAt laravel.Timestamp `json:"created_at"`
	Paid      bool              `json:"paid"`
}

func (h *Handlers) Affiliate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := reqctx.UserID(ctx)

	enabled, err := h.settings.ExtensionEnabled(ctx, "Affiliates")
	if err != nil {
		h.fail(w, err)
		return
	}
	if !enabled {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return
	}
	cfg, err := h.settings.ExtensionSettings(ctx, "Affiliates")
	if err != nil {
		h.fail(w, err)
		return
	}

	var affiliateID, reward sql.NullInt64
	var code string
	var visitors, signups int64
	err = h.db.QueryRowContext(ctx,
		`SELECT id, code, reward, visitors, signups FROM ext_affiliates WHERE user_id = ? ORDER BY id LIMIT 1`, id,
	).Scan(&affiliateID, &code, &reward, &visitors, &signups)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}

	percent := phpFloat(cfg["default_reward"])
	if reward.Valid && reward.Int64 != 0 {
		percent = float64(reward.Int64)
	}
	codeType := any("random")
	if value, ok := cfg["type"]; ok && value != nil {
		codeType = value
	}

	data := map[string]any{
		"code_type":      codeType,
		"reward_percent": percent,
		"cookie_days":    int64(phpFloat(cfg["cookie_max_age"])),
		"affiliate":      nil,
	}
	if affiliateID.Valid {
		stats, err := h.affiliateStats(ctx, affiliateID.Int64, percent)
		if err != nil {
			h.fail(w, err)
			return
		}
		stats.Code, stats.Visitors, stats.Signups = code, visitors, signups
		data["affiliate"] = stats
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (h *Handlers) affiliateStats(ctx context.Context, affiliateID int64, percent float64) (*affiliateStats, error) {
	stats := &affiliateStats{Earnings: []money.Money{}, Recent: []affiliateRecent{}}

	var orderCount int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ext_affiliate_orders WHERE affiliate_id = ?`, affiliateID).Scan(&orderCount); err != nil {
		return nil, err
	}
	stats.Orders = orderCount

	payouts, err := AffiliatePayouts(ctx, h.db, affiliateID, percent)
	if err != nil {
		return nil, err
	}
	stats.Earnings = payouts.Earnings
	serviceInvoices := payouts.ServiceInvoices

	rows, err := h.db.QueryContext(ctx,
		`SELECT ao.order_id, o.created_at FROM ext_affiliate_orders ao JOIN orders o ON o.id = ao.order_id
		WHERE ao.affiliate_id = ? ORDER BY ao.order_id DESC LIMIT 10`, affiliateID)
	if err != nil {
		return nil, err
	}
	var recent []affiliateRecent
	for rows.Next() {
		var item affiliateRecent
		if err := rows.Scan(&item.OrderID, &item.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		recent = append(recent, item)
	}
	rows.Close()

	for _, item := range recent {
		services, err := h.db.QueryContext(ctx, `SELECT id FROM services WHERE order_id = ?`, item.OrderID)
		if err != nil {
			return nil, err
		}
		for services.Next() {
			var serviceID int64
			if err := services.Scan(&serviceID); err != nil {
				services.Close()
				return nil, err
			}
			if len(serviceInvoices[serviceID]) > 0 {
				item.Paid = true
			}
		}
		services.Close()
		stats.Recent = append(stats.Recent, item)
	}
	return stats, nil
}

func (h *Handlers) Discord(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := reqctx.UserID(ctx)

	enabled, err := h.settings.DiscordLinkAvailable(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	data := map[string]any{"enabled": enabled, "linked": nil}
	if enabled {
		var discordID, username string
		var avatar sql.NullString
		var linkedAt laravel.Timestamp
		err := h.db.QueryRowContext(ctx,
			`SELECT discord_id, discord_username, discord_avatar, created_at FROM ext_discord_users WHERE user_id = ? ORDER BY id LIMIT 1`, id,
		).Scan(&discordID, &username, &avatar, &linkedAt)
		switch {
		case err == nil:
			var avatarURL *string
			if avatar.Valid && avatar.String != "" && avatar.String != "0" {
				link := "https://cdn.discordapp.com/avatars/" + discordID + "/" + avatar.String + ".png?size=128"
				avatarURL = &link
			}
			data["linked"] = map[string]any{"discord_id": discordID, "username": username, "avatar_url": avatarURL, "linked_at": linkedAt}
		case !errors.Is(err, sql.ErrNoRows):
			h.fail(w, err)
			return
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (h *Handlers) Push(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := reqctx.UserID(ctx)

	public, _ := settings.PHPString(h.setting(ctx, "vapid_public_key"))
	private, _ := settings.PHPString(h.setting(ctx, "vapid_private_key"))
	if !(settings.Truthy(public) && settings.Truthy(private) && len(public) > 80 && len(private) > 40) {
		reqctx.ToLaravel(w, r)
		return
	}

	var subscriptions int64
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notification_subscriptions WHERE user_id = ?`, id).Scan(&subscriptions); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"supported":     true,
		"public_key":    h.setting(ctx, "vapid_public_key"),
		"subscriptions": subscriptions,
	}})
}

func (h *Handlers) setting(ctx context.Context, key string) any {
	value, _ := h.settings.Get(ctx, key)
	return value
}

func nullString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func dateOnly(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	s := value.String
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		s = t.Format("2006-01-02")
	}
	return &s
}

func placeholders(n int) string {
	out := make([]byte, 0, n*2)
	for i := 0; i < n; i++ {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, '?')
	}
	return string(out)
}

func anys[T any](values []T) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

type Payouts struct {
	Earnings        []money.Money
	PaidInvoices    int
	ServiceInvoices map[int64][]int64
}

func AffiliatePayouts(ctx context.Context, db *sql.DB, affiliateID int64, percent float64) (*Payouts, error) {
	out := &Payouts{Earnings: []money.Money{}}
	rows, err := db.QueryContext(ctx,
		`SELECT i.id, i.currency_code FROM invoices i
		WHERE i.status = 'paid' AND EXISTS (
			SELECT 1 FROM invoice_items ii JOIN services s ON s.id = ii.reference_id
			WHERE ii.invoice_id = i.id AND ii.reference_type = ?
			AND s.order_id IN (SELECT order_id FROM ext_affiliate_orders WHERE affiliate_id = ?))
		ORDER BY i.id`, serviceMorph, affiliateID)
	if err != nil {
		return nil, err
	}
	type paidInvoice struct {
		id       int64
		currency string
		total    float64
	}
	var paid []*paidInvoice
	byID := map[int64]*paidInvoice{}
	var ids []int64
	for rows.Next() {
		p := &paidInvoice{}
		if err := rows.Scan(&p.id, &p.currency); err != nil {
			rows.Close()
			return nil, err
		}
		paid = append(paid, p)
		byID[p.id] = p
		ids = append(ids, p.id)
	}
	rows.Close()

	serviceInvoices := map[int64][]int64{}
	if len(ids) > 0 {
		rows, err = db.QueryContext(ctx,
			`SELECT invoice_id, price, quantity, reference_type, reference_id FROM invoice_items WHERE invoice_id IN (`+placeholders(len(ids))+`) ORDER BY id`, anys(ids)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var invoiceID int64
			var price sql.NullString
			var quantity float64
			var refType sql.NullString
			var refID sql.NullInt64
			if err := rows.Scan(&invoiceID, &price, &quantity, &refType, &refID); err != nil {
				rows.Close()
				return nil, err
			}
			amount, _ := strconv.ParseFloat(price.String, 64)
			byID[invoiceID].total += amount * quantity
			if refType.String == serviceMorph && refID.Valid {
				serviceInvoices[refID.Int64] = append(serviceInvoices[refID.Int64], invoiceID)
			}
		}
		rows.Close()
	}

	var order []string
	sums := map[string]float64{}
	for _, p := range paid {
		if _, ok := sums[p.currency]; !ok {
			order = append(order, p.currency)
		}
		sums[p.currency] += p.total
	}
	currencies, err := money.LoadCurrencies(ctx, db, order)
	if err != nil {
		return nil, err
	}
	for _, code := range order {
		amount := money.Round(sums[code]*percent/100, 2).InexactFloat64()
		out.Earnings = append(out.Earnings, money.Make(amount, currencies[code]))
	}

	out.PaidInvoices = len(paid)
	out.ServiceInvoices = serviceInvoices
	return out, nil
}
