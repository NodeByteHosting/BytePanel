package admin

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type userRow struct {
	userSummary
	Role                *string `json:"role"`
	EmailVerified       bool    `json:"email_verified"`
	TwoFactorEnabled    bool    `json:"two_factor_enabled"`
	ActiveServicesCount int64   `json:"active_services_count"`
	CreatedAt           *string `json:"created_at"`
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (h *Handlers) Users(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.users.viewAny") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 255)
	staff, _ := errs.Bool("staff", query, true)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	where := ` WHERE 1 = 1`
	var args []any
	if settings.Truthy(search) {
		pattern := like(search)
		where += ` AND (u.email LIKE ? OR u.first_name LIKE ? OR u.last_name LIKE ? OR concat(u.first_name, ' ', u.last_name) LIKE ?`
		args = append(args, pattern, pattern, pattern, pattern)
		if isDigits(search) {
			n, _ := strconv.ParseInt(search, 10, 64)
			where += ` OR u.id = ?`
			args = append(args, n)
		}
		where += `)`
	}
	if staff {
		where += ` AND u.role_id IS NOT NULL`
	}

	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users u`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	rows, err := h.db.QueryContext(ctx,
		`SELECT u.id, u.first_name, u.last_name, u.email, u.email_verified_at, u.tfa_secret, u.created_at, r.name,
			(SELECT COUNT(*) FROM services s WHERE s.user_id = u.id AND s.status = 'active')
		FROM users u LEFT JOIN roles r ON r.id = u.role_id`+where+` ORDER BY u.id DESC LIMIT ? OFFSET ?`,
		append(args, p.perPage, p.offset())...)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer rows.Close()
	users := []userRow{}
	for rows.Next() {
		var u userRow
		var first, last, secret, role sql.NullString
		var verified, created sql.NullTime
		if err := rows.Scan(&u.ID, &first, &last, &u.Email, &verified, &secret, &created, &role, &u.ActiveServicesCount); err != nil {
			h.fail(w, err)
			return
		}
		u.Name = first.String + " " + last.String
		u.Role = nullString(role)
		u.EmailVerified = verified.Valid
		u.TwoFactorEnabled = settings.Truthy(secret.String)
		u.CreatedAt = h.iso8601(created)
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": users, "meta": p.meta(total, len(users))})
}

type roleRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type property struct {
	Key   string  `json:"key"`
	Name  *string `json:"name"`
	Value string  `json:"value"`
}

type creditBalance struct {
	CurrencyCode string `json:"currency_code"`
	Amount       string `json:"amount"`
}

func (h *Handlers) User(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.users.viewAny") {
		return
	}
	raw := r.PathValue("user")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\User] `+raw, "")
		return
	}
	h.writeUser(w, r, id, http.StatusOK)
}

func (h *Handlers) writeUser(w http.ResponseWriter, r *http.Request, id int64, status int) {
	if !authorize(w, r, "admin.users.viewAny") {
		return
	}
	ctx := r.Context()
	var err error
	var first, last, secret, roleName sql.NullString
	var email string
	var verified, created sql.NullTime
	var roleID sql.NullInt64
	err = h.db.QueryRowContext(ctx,
		`SELECT u.first_name, u.last_name, u.email, u.email_verified_at, u.tfa_secret, u.created_at, r.id, r.name
		FROM users u LEFT JOIN roles r ON r.id = u.role_id WHERE u.id = ?`, id,
	).Scan(&first, &last, &email, &verified, &secret, &created, &roleID, &roleName)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\User] `+strconv.FormatInt(id, 10), "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}

	avatar, err := h.accounts.Avatar(ctx, id, email)
	if err != nil {
		h.fail(w, err)
		return
	}
	credits, balances, err := h.credits(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	properties, err := h.properties(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	currencyCodes, err := h.strings(ctx, `SELECT code FROM currencies ORDER BY code`)
	if err != nil {
		h.fail(w, err)
		return
	}
	outstanding, unpaid, err := h.outstanding(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}

	counts := map[string]any{"unpaid_invoices": unpaid}
	for key, q := range map[string]string{
		"services":        `SELECT COUNT(*) FROM services WHERE user_id = ?`,
		"active_services": `SELECT COUNT(*) FROM services WHERE user_id = ? AND status = 'active'`,
		"invoices":        `SELECT COUNT(*) FROM invoices WHERE user_id = ?`,
		"tickets":         `SELECT COUNT(*) FROM tickets WHERE user_id = ?`,
	} {
		var n int64
		if err := h.db.QueryRowContext(ctx, q, id).Scan(&n); err != nil {
			h.fail(w, err)
			return
		}
		counts[key] = n
	}

	var roles any
	if can(ctx, "admin.roles.update") {
		list := []roleRef{}
		rows, err := h.db.QueryContext(ctx, `SELECT id, name FROM roles ORDER BY name`)
		if err != nil {
			h.fail(w, err)
			return
		}
		for rows.Next() {
			var role roleRef
			if err := rows.Scan(&role.ID, &role.Name); err != nil {
				rows.Close()
				h.fail(w, err)
				return
			}
			list = append(list, role)
		}
		rows.Close()
		roles = list
	}

	var role any
	if roleID.Valid {
		role = roleRef{ID: roleID.Int64, Name: roleName.String}
	}
	current, _ := reqctx.UserID(ctx)
	laravel.WriteJSON(w, status, map[string]any{"data": map[string]any{
		"id":                 id,
		"name":               first.String + " " + last.String,
		"email":              email,
		"first_name":         nullString(first),
		"last_name":          nullString(last),
		"role":               role,
		"email_verified":     verified.Valid,
		"two_factor_enabled": settings.Truthy(secret.String),
		"avatar_url":         avatar,
		"created_at":         h.iso8601(created),
		"credits":            credits,
		"currencies":         currencyCodes,
		"properties":         properties,
		"counts":             counts,
		"outstanding":        outstanding,
		"roles":              roles,
		"credit_balances":    balances,
		"can": map[string]bool{
			"update":         can(ctx, "admin.users.update"),
			"delete":         can(ctx, "admin.users.delete") && id != current,
			"credits":        can(ctx, "admin.credits.update"),
			"create_service": can(ctx, "admin.services.create"),
			"create_invoice": can(ctx, "admin.invoices.create"),
			"create_ticket":  can(ctx, "admin.tickets.create"),
		},
	}})
}

func (h *Handlers) credits(ctx context.Context, user int64) ([]money.Money, []creditBalance, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT currency_code, amount FROM credits WHERE user_id = ? ORDER BY id`, user)
	if err != nil {
		return nil, nil, err
	}
	type credit struct {
		code, amount string
	}
	var list []credit
	var codes []string
	for rows.Next() {
		var c credit
		if err := rows.Scan(&c.code, &c.amount); err != nil {
			rows.Close()
			return nil, nil, err
		}
		list = append(list, c)
		codes = append(codes, c.code)
	}
	rows.Close()
	currencies, err := money.LoadCurrencies(ctx, h.db, codes)
	if err != nil {
		return nil, nil, err
	}
	positive := []money.Money{}
	balances := []creditBalance{}
	for _, c := range list {
		amount, _ := strconv.ParseFloat(c.amount, 64)
		if amount > 0 {
			positive = append(positive, money.Make(amount, currencies[c.code]))
		}
		balances = append(balances, creditBalance{CurrencyCode: c.code, Amount: c.amount})
	}
	return positive, balances, nil
}

func (h *Handlers) properties(ctx context.Context, user int64) ([]property, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT `+"`key`"+`, name, value FROM properties WHERE model_type = 'App\\Models\\User' AND model_id = ? ORDER BY id`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []property{}
	for rows.Next() {
		var p property
		var name sql.NullString
		if err := rows.Scan(&p.Key, &name, &p.Value); err != nil {
			return nil, err
		}
		p.Name = nullString(name)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (h *Handlers) strings(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := h.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (h *Handlers) outstanding(ctx context.Context, user int64) ([]money.Money, int, error) {
	rows, err := h.db.QueryContext(ctx,
		`SELECT i.id, i.currency_code,
			(SELECT COALESCE(GROUP_CONCAT(CONCAT(ii.price, '*', ii.quantity) ORDER BY ii.id SEPARATOR ','), '') FROM invoice_items ii WHERE ii.invoice_id = i.id),
			(SELECT COALESCE(GROUP_CONCAT(t.amount ORDER BY t.id SEPARATOR ','), '') FROM invoice_transactions t WHERE t.invoice_id = i.id AND t.status = 'succeeded')
		FROM invoices i WHERE i.user_id = ? AND i.status = 'pending' ORDER BY i.id`, user)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var order []string
	sums := map[string]float64{}
	count := 0
	for rows.Next() {
		var id int64
		var code, items, paid string
		if err := rows.Scan(&id, &code, &items, &paid); err != nil {
			return nil, 0, err
		}
		count++
		if _, ok := sums[code]; !ok {
			order = append(order, code)
		}
		sums[code] += invoiceTotal(items) - sumList(paid)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	currencies, err := money.LoadCurrencies(ctx, h.db, order)
	if err != nil {
		return nil, 0, err
	}
	out := []money.Money{}
	for _, code := range order {
		out = append(out, money.Make(sums[code], currencies[code]))
	}
	return out, count, nil
}

func invoiceTotal(items string) float64 {
	total := 0.0
	for _, part := range splitList(items) {
		price, qty, _ := cut(part, "*")
		p, _ := strconv.ParseFloat(price, 64)
		q, _ := strconv.ParseFloat(qty, 64)
		total += p * q
	}
	return total
}

func sumList(list string) float64 {
	total := 0.0
	for _, part := range splitList(list) {
		f, _ := strconv.ParseFloat(part, 64)
		total += f
	}
	return total
}
