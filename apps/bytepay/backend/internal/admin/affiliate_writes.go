package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var affiliateCode = regexp.MustCompile(`^[A-Za-z0-9]{5,25}\n?$`)

type affiliateInput struct {
	code    string
	reward  any
	enabled any
	given   bool
}

func (h *Handlers) readAffiliate(w http.ResponseWriter, r *http.Request, errs *validate.Errors, input phpstr.OrderedObject, ignore int64) (*affiliateInput, bool) {
	code := requiredString(errs, input, "code", 0)
	if s, ok := code.value.(string); ok {
		if !affiliateCode.MatchString(s) {
			errs.Add("code", "regex", nil)
		}
		var taken bool
		if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM ext_affiliates WHERE code = ? AND id != ?)`, s, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return nil, false
		}
		if taken {
			errs.Add("code", "unique", nil)
		}
	}
	reward, ok := nullableInteger(errs, input, "reward", 0, 100)
	if !ok {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	enabled := lookup(input, "enabled")
	in := &affiliateInput{code: code.text(), reward: phpValue(reward.value)}
	if enabled.present {
		in.enabled = booleanField(errs, input, "enabled", true)
		in.given = enabled.value != nil
	}
	return in, true
}

func (h *Handlers) respondAffiliate(w http.ResponseWriter, r *http.Request, id int64, status int) {
	ctx := r.Context()
	defaultReward, err := h.defaultReward(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	rows, err := h.scanAffiliates(ctx, affiliateSelect+` WHERE a.id = ?`, []any{id}, defaultReward)
	if err != nil || len(rows) == 0 {
		h.fail(w, errors.Join(err, sql.ErrNoRows))
		return
	}
	laravel.WriteJSON(w, status, map[string]any{"data": rows[0].data})
}

func (h *Handlers) StoreAffiliate(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Affiliates") || !authorize(w, r, "admin.affiliates.create") {
		return
	}
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	email := lookup(input, "user_email")
	switch v := email.value.(type) {
	case nil:
		errs.Add("user_email", "required", nil)
	case string:
		if !laravel.ValidEmail(v) {
			errs.Add("user_email", "email", nil)
		}
		if utf8.RuneCountInString(v) > 255 {
			errs.Add("user_email", "max.string", map[string]string{"max": "255"})
		}
	default:
		errs.Add("user_email", "email", nil)
	}
	in, ok := h.readAffiliate(w, r, errs, input, 0)
	if !ok {
		return
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	var userID int64
	err := h.db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = ? ORDER BY id LIMIT 1`, email.text()).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteValidation(w, "user_email", "No customer has this email address.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	var exists bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ext_affiliates WHERE user_id = ?)`, userID).Scan(&exists); err != nil {
		h.fail(w, err)
		return
	}
	if exists {
		laravel.WriteValidation(w, "user_email", "This customer is already an affiliate.")
		return
	}
	enabled := true
	if in.given {
		enabled, _ = laravelBool(in.enabled)
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	res, err := h.db.ExecContext(ctx, `INSERT INTO ext_affiliates (user_id, code, reward, visitors, enabled, updated_at, created_at) VALUES (?, ?, ?, 0, ?, ?, ?)`,
		userID, in.code, in.reward, enabled, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	h.respondAffiliate(w, r, id, http.StatusCreated)
}

func (h *Handlers) UpdateAffiliate(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Affiliates") || !authorize(w, r, "admin.affiliates.update") {
		return
	}
	id, ok := h.findID(w, r, "affiliate", "ext_affiliates", affiliateModel)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	in, ok := h.readAffiliate(w, r, errs, input, id)
	if !ok {
		return
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	var code string
	var reward sql.NullInt64
	var enabled sql.NullInt64
	if err := h.db.QueryRowContext(ctx, `SELECT code, reward, enabled FROM ext_affiliates WHERE id = ?`, id).Scan(&code, &reward, &enabled); err != nil {
		h.fail(w, err)
		return
	}
	var oldReward, oldEnabled any
	if reward.Valid {
		oldReward = reward.Int64
	}
	if enabled.Valid {
		oldEnabled = enabled.Int64
	}
	nextEnabled := oldEnabled
	if in.given {
		nextEnabled = in.enabled
	}
	if code != in.code || !sameRaw(in.reward, oldReward) || !sameRaw(nextEnabled, oldEnabled) {
		stored := nextEnabled
		if s, ok := nextEnabled.(string); ok {
			stored, _ = laravelBool(s)
		}
		now := time.Now().In(h.location).Truncate(time.Second)
		if _, err := h.db.ExecContext(ctx, `UPDATE ext_affiliates SET code = ?, reward = ?, enabled = ?, updated_at = ? WHERE id = ?`, in.code, in.reward, stored, now, id); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.respondAffiliate(w, r, id, http.StatusOK)
}

func (h *Handlers) DestroyAffiliate(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Affiliates") || !authorize(w, r, "admin.affiliates.delete") {
		return
	}
	id, ok := h.findID(w, r, "affiliate", "ext_affiliates", affiliateModel)
	if !ok {
		return
	}
	if _, err := h.db.ExecContext(r.Context(), `DELETE FROM ext_affiliates WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}
