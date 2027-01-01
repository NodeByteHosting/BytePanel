package admin

import (
	"context"
	"database/sql"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/account"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const affiliateModel = `Paymenter\Extensions\Others\Affiliates\Models\Affiliate`

var leadingFloat = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

func floatOf(value any) float64 {
	switch v := value.(type) {
	case nil:
		return 0
	case bool:
		if v {
			return 1
		}
		return 0
	case int64:
		return float64(v)
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(strings.TrimLeft(leadingFloat.FindString(v), " \t\n\r\v\f"), 64)
		return f
	}
	return 1
}

func (h *Handlers) defaultReward(ctx context.Context) (float64, error) {
	cfg, err := h.settings.ExtensionSettings(ctx, "Affiliates")
	if err != nil {
		return 0, err
	}
	return floatOf(cfg["default_reward"]), nil
}

const affiliateSelect = `SELECT a.id, a.code, a.enabled, a.reward, a.visitors, a.signups, a.created_at,
	(SELECT COUNT(*) FROM ext_affiliate_orders o WHERE o.affiliate_id = a.id), u.id, u.first_name, u.last_name, u.email
	FROM ext_affiliates a LEFT JOIN users u ON u.id = a.user_id`

type affiliateRow struct {
	data   map[string]any
	id     int64
	reward sql.NullInt64
}

func (h *Handlers) scanAffiliates(ctx context.Context, query string, args []any, defaultReward float64) ([]affiliateRow, error) {
	var out []affiliateRow
	err := h.each(ctx, query, args, func(rows *sql.Rows) error {
		var a affiliateRow
		var code string
		var enabled sql.NullBool
		var visitors, signups, orders int64
		var created laravel.Timestamp
		var userID sql.NullInt64
		var first, last, email sql.NullString
		if err := rows.Scan(&a.id, &code, &enabled, &a.reward, &visitors, &signups, &created, &orders, &userID, &first, &last, &email); err != nil {
			return err
		}
		effective := defaultReward
		var reward any
		if a.reward.Valid {
			reward = a.reward.Int64
			if a.reward.Int64 != 0 {
				effective = float64(a.reward.Int64)
			}
		}
		a.data = map[string]any{
			"id": a.id, "user": summaryOf(userID, first, last, email), "code": code, "enabled": !enabled.Valid || enabled.Bool,
			"reward": reward, "effective_reward": effective, "visitors": visitors, "signups": signups, "orders": orders, "created_at": created,
		}
		out = append(out, a)
		return nil
	})
	return out, err
}

func (h *Handlers) Affiliates(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Affiliates") || !authorize(w, r, "admin.affiliates.view") {
		return
	}
	ctx := r.Context()
	errs := validate.New(ctx)
	search, _ := errs.String("search", r.URL.Query(), 100)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	defaultReward, err := h.defaultReward(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	where := ` WHERE 1 = 1`
	var args []any
	if term := phpstr.Trim(search); term != "" {
		pattern := like(term)
		where += ` AND (a.code LIKE ? OR EXISTS (SELECT 1 FROM users su WHERE su.id = a.user_id AND (su.email LIKE ? OR su.first_name LIKE ? OR su.last_name LIKE ?)))`
		args = append(args, pattern, pattern, pattern, pattern)
	}
	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ext_affiliates a`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	rows, err := h.scanAffiliates(ctx, affiliateSelect+where+` ORDER BY a.id DESC LIMIT ? OFFSET ?`, append(args, p.perPage, p.offset()), defaultReward)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := []map[string]any{}
	for _, a := range rows {
		out = append(out, a.data)
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "meta": p.meta(total, len(out)), "default_reward": defaultReward})
}

func (h *Handlers) Affiliate(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Affiliates") || !authorize(w, r, "admin.affiliates.view") {
		return
	}
	ctx := r.Context()
	raw := r.PathValue("affiliate")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+affiliateModel+"] "+raw, "")
		return
	}
	defaultReward, err := h.defaultReward(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	rows, err := h.scanAffiliates(ctx, affiliateSelect+` WHERE a.id = ?`, []any{id}, defaultReward)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(rows) == 0 {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+affiliateModel+"] "+strconv.FormatInt(id, 10), "")
		return
	}
	a := rows[0]
	percent := defaultReward
	if a.reward.Valid && a.reward.Int64 != 0 {
		percent = float64(a.reward.Int64)
	}
	payouts, err := account.AffiliatePayouts(ctx, h.db, id, percent)
	if err != nil {
		h.fail(w, err)
		return
	}
	recent := []map[string]any{}
	if err := h.each(ctx,
		`SELECT ao.order_id, o.created_at, u.id, u.first_name, u.last_name, u.email FROM ext_affiliate_orders ao
		JOIN orders o ON o.id = ao.order_id LEFT JOIN users u ON u.id = o.user_id
		WHERE ao.affiliate_id = ? ORDER BY ao.order_id DESC LIMIT 25`, []any{id}, func(rows *sql.Rows) error {
			var orderID int64
			var created laravel.Timestamp
			var userID sql.NullInt64
			var first, last, email sql.NullString
			if err := rows.Scan(&orderID, &created, &userID, &first, &last, &email); err != nil {
				return err
			}
			recent = append(recent, map[string]any{"id": orderID, "user": summaryOf(userID, first, last, email), "created_at": created})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	data := a.data
	data["earnings"] = payouts.Earnings
	data["default_reward"] = defaultReward
	data["paid_invoices"] = payouts.PaidInvoices
	data["recent_orders"] = recent
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}
