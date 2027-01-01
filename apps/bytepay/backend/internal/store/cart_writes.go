package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type activeCart struct {
	id       int64
	ulid     string
	couponID sql.NullInt64
	currency string
}

func (h *Handlers) currentCart(ctx context.Context, header string) (*activeCart, error) {
	if header == "" || !cartULID.MatchString(header) {
		return nil, nil
	}
	c := &activeCart{}
	var owner sql.NullInt64
	err := h.db.QueryRowContext(ctx, `SELECT id, ulid, user_id, coupon_id, currency_code FROM carts WHERE ulid = ? ORDER BY id LIMIT 1`, strings.ToLower(header)).
		Scan(&c.id, &c.ulid, &owner, &c.couponID, &c.currency)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if user, signedIn := reqctx.UserID(ctx); owner.Valid && signedIn && owner.Int64 != user {
		return nil, nil
	}
	return c, nil
}

func (h *Handlers) now() time.Time { return time.Now().In(h.location).Truncate(time.Second) }

func (h *Handlers) cartItemProduct(ctx context.Context, cart *activeCart, item int64) (string, bool, error) {
	if cart == nil {
		return "", false, nil
	}
	var allow string
	err := h.db.QueryRowContext(ctx, `SELECT p.allow_quantity FROM cart_items ci JOIN products p ON p.id = ci.product_id WHERE ci.cart_id = ? AND ci.id = ?`, cart.id, item).Scan(&allow)
	if errors.Is(err, sql.ErrNoRows) {
		var exists bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cart_items WHERE cart_id = ? AND id = ?)`, cart.id, item).Scan(&exists); err != nil {
			return "", false, err
		}
		return "", exists, nil
	}
	return allow, err == nil, err
}

func intField(value any) (int64, bool) {
	switch v := value.(type) {
	case json.Number:
		n, err := strconv.ParseInt(v.String(), 10, 64)
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n, err == nil && strings.TrimSpace(v) != "" && !strings.HasPrefix(strings.TrimSpace(v), "+")
	case bool:
		if v {
			return 1, true
		}
	}
	return 0, false
}

func (h *Handlers) UpdateCartItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	raw, present := laravel.Field(input, "quantity")
	quantity, isInt := intField(raw)
	switch {
	case !present || raw == nil:
		errs.Add("quantity", "required", nil)
	case !isInt:
		errs.Add("quantity", "integer", nil)
	case quantity < 0:
		errs.Add("quantity", "min.numeric", map[string]string{"min": "0"})
	case quantity > 100:
		errs.Add("quantity", "max.numeric", map[string]string{"max": "100"})
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	item, _ := strconv.ParseInt(r.PathValue("item"), 10, 64)
	header := r.Header.Get("X-Panel-Cart")
	cart, err := h.currentCart(ctx, header)
	if err != nil {
		h.fail(w, err)
		return
	}
	allow, found, err := h.cartItemProduct(ctx, cart, item)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !found {
		laravel.WriteError(w, http.StatusNotFound, "Cart item not found.", "")
		return
	}
	if allow == "combined" {
		if quantity < 1 {
			_, err = h.db.ExecContext(ctx, `DELETE FROM cart_items WHERE id = ?`, item)
		} else {
			_, err = h.db.ExecContext(ctx, `UPDATE cart_items SET quantity = ?, updated_at = IF(quantity = ?, updated_at, ?) WHERE id = ?`, quantity, quantity, h.now(), item)
		}
		if err != nil {
			h.fail(w, err)
			return
		}
	}
	h.renderCart(w, r, header, http.StatusOK)
}

func (h *Handlers) RemoveCartItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	item, _ := strconv.ParseInt(r.PathValue("item"), 10, 64)
	header := r.Header.Get("X-Panel-Cart")
	cart, err := h.currentCart(ctx, header)
	if err != nil {
		h.fail(w, err)
		return
	}
	_, found, err := h.cartItemProduct(ctx, cart, item)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !found {
		laravel.WriteError(w, http.StatusNotFound, "Cart item not found.", "")
		return
	}
	if _, err := h.db.ExecContext(ctx, `DELETE FROM cart_items WHERE id = ?`, item); err != nil {
		h.fail(w, err)
		return
	}
	h.renderCart(w, r, header, http.StatusOK)
}

func (h *Handlers) RemoveCoupon(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	header := r.Header.Get("X-Panel-Cart")
	cart, err := h.currentCart(ctx, header)
	if err != nil {
		h.fail(w, err)
		return
	}
	if cart != nil && cart.couponID.Valid {
		if _, err := h.db.ExecContext(ctx, `UPDATE carts SET coupon_id = NULL, updated_at = ? WHERE id = ?`, h.now(), cart.id); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.renderCart(w, r, header, http.StatusOK)
}

type attemptLimiter struct {
	mu      sync.Mutex
	windows map[string]*attemptWindow
}

type attemptWindow struct {
	hits    int
	resetAt time.Time
}

func (l *attemptLimiter) tooMany(key string, max int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.windows[key]
	return ok && time.Now().Before(w.resetAt) && w.hits >= max
}

func (l *attemptLimiter) hit(key string, decay time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.windows == nil {
		l.windows = map[string]*attemptWindow{}
	}
	w, ok := l.windows[key]
	if !ok || !time.Now().Before(w.resetAt) {
		w = &attemptWindow{resetAt: time.Now().Add(decay)}
		l.windows[key] = w
	}
	w.hits++
}

func codeError(w http.ResponseWriter, message string) {
	laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": message, "errors": map[string][]string{"code": {message}}})
}

func (h *Handlers) ApplyCoupon(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	raw, _ := laravel.Field(input, "code")
	code, isString := raw.(string)
	switch {
	case raw == nil:
		errs.Add("code", "required", nil)
	case !isString:
		errs.Add("code", "string", nil)
	case len([]rune(code)) > 255:
		errs.Add("code", "max.string", map[string]string{"max": "255"})
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	key := "apply_coupon_" + reqctx.ClientIP(ctx)
	if h.couponAttempts.tooMany(key, 5) {
		codeError(w, "Too many attempts. Please try again later.")
		return
	}
	h.couponAttempts.hit(key, time.Minute)

	header := r.Header.Get("X-Panel-Cart")
	cart, err := h.currentCart(ctx, header)
	if err != nil {
		h.fail(w, err)
		return
	}
	if cart != nil && cart.couponID.Valid {
		codeError(w, "Coupon code already applied")
		return
	}

	couponID, message, err := h.checkCoupon(ctx, cart, code)
	if err != nil {
		h.fail(w, err)
		return
	}
	if message != "" {
		codeError(w, message)
		return
	}
	user, signedIn := reqctx.UserID(ctx)

	if cart == nil {
		cart = &activeCart{ulid: laravel.NewULID()}
		currency, _ := settings.PHPString(h.setting(ctx, "default_currency"))
		cart.currency = currency
		var owner any
		if signedIn {
			owner = user
		}
		res, err := h.db.ExecContext(ctx, `INSERT INTO carts (ulid, user_id, currency_code, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, cart.ulid, owner, nullIfEmpty(currency), h.now(), h.now())
		if err != nil {
			h.fail(w, err)
			return
		}
		if cart.id, err = res.LastInsertId(); err != nil {
			h.fail(w, err)
			return
		}
		header = cart.ulid
	}

	rules, err := h.rules(ctx, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	cpn, err := h.coupon(ctx, couponID)
	if err != nil {
		h.fail(w, err)
		return
	}
	items, _, err := h.cartItems(ctx, cart.id, cart.currency, rules, cpn)
	if err != nil {
		h.fail(w, err)
		return
	}
	discounted := len(items) == 0
	for _, item := range items {
		if item.Discount != nil {
			discounted = true
			break
		}
	}
	if !discounted {
		codeError(w, "Coupon code is not valid for any items in your cart")
		return
	}
	if _, err := h.db.ExecContext(ctx, `UPDATE carts SET coupon_id = ?, updated_at = ? WHERE id = ?`, couponID, h.now(), cart.id); err != nil {
		h.fail(w, err)
		return
	}
	h.renderCart(w, r, header, http.StatusOK)
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (h *Handlers) checkCoupon(ctx context.Context, cart *activeCart, code string) (int64, string, error) {
	var couponID int64
	var expires, starts sql.NullTime
	var maxUses, maxPerUser sql.NullInt64
	err := h.db.QueryRowContext(ctx, `SELECT id, expires_at, starts_at, max_uses, max_uses_per_user FROM coupons WHERE code = ? ORDER BY id LIMIT 1`, code).
		Scan(&couponID, &expires, &starts, &maxUses, &maxPerUser)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "Coupon code not found", nil
	}
	if err != nil {
		return 0, "", err
	}
	now := time.Now().In(h.location)
	if expires.Valid && expires.Time.Before(now) {
		return 0, "Coupon code has expired", nil
	}
	if starts.Valid && starts.Time.After(now) {
		return 0, "Coupon code is not active yet", nil
	}
	if maxUses.Valid && maxUses.Int64 != 0 {
		var uses int64
		if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM services WHERE coupon_id = ?`, couponID).Scan(&uses); err != nil {
			return 0, "", err
		}
		if uses >= maxUses.Int64 {
			return 0, "Coupon code has reached its maximum uses", nil
		}
	}
	user, signedIn := reqctx.UserID(ctx)
	if signedIn && maxPerUser.Valid && maxPerUser.Int64 != 0 {
		var uses int64
		if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM services WHERE coupon_id = ? AND user_id = ?`, couponID, user).Scan(&uses); err != nil {
			return 0, "", err
		}
		if uses >= maxPerUser.Int64 {
			return 0, "You have already used this coupon the maximum number of times allowed", nil
		}
	}
	var restricted, applicable bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM coupon_products WHERE coupon_id = ?)`, couponID).Scan(&restricted); err != nil {
		return 0, "", err
	}
	if restricted {
		if cart != nil {
			if err := h.db.QueryRowContext(ctx,
				`SELECT EXISTS (SELECT 1 FROM cart_items ci JOIN coupon_products cp ON cp.product_id = ci.product_id WHERE ci.cart_id = ? AND cp.coupon_id = ?)`,
				cart.id, couponID).Scan(&applicable); err != nil {
				return 0, "", err
			}
		}
		if !applicable {
			return 0, "Coupon code is not valid for any items in your cart", nil
		}
	}
	return couponID, "", nil
}
