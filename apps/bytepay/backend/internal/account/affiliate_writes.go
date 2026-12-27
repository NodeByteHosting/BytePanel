package account

import (
	"crypto/rand"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"math/big"
	"net/http"
	"regexp"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var (
	asciiAlphaNum = regexp.MustCompile(`^[a-zA-Z0-9]+$`)
	affiliateCode = regexp.MustCompile(`^[A-Za-z0-9]{5,25}\n?$`)
)

func randomCode(n int) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, n)
	for i := range out {
		v, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		out[i] = alphabet[v.Int64()]
	}
	return string(out)
}

func (h *Handlers) JoinAffiliates(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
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
	kind, _ := settings.PHPString(cfg["type"])
	custom := kind == "custom"

	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	codeValue, _ := laravel.Field(input, "code")
	code, isString := codeValue.(string)
	switch {
	case codeValue == nil:
		if custom {
			errs.Add("code", "required", nil)
		}
	case !isString:
		reqctx.ToLaravel(w, r)
		return
	default:
		if !asciiAlphaNum.MatchString(code) {
			errs.Add("code", "alpha_num", nil)
		}
		if n := utf8.RuneCountInString(code); n < 5 {
			errs.Add("code", "min.string", map[string]string{"min": "5"})
		} else if n > 25 {
			errs.Add("code", "max.string", map[string]string{"max": "25"})
		}
		var taken bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ext_affiliates WHERE code = ?)`, code).Scan(&taken); err != nil {
			h.fail(w, err)
			return
		}
		if taken {
			errs.Add("code", "unique", nil)
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	var existingID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM ext_affiliates WHERE user_id = ? LIMIT 1 FOR UPDATE`, user).Scan(&existingID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}
	if err == nil {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "You are already an affiliate.", "")
		return
	}
	if !custom {
		for {
			code = randomCode(10)
			var taken bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ext_affiliates WHERE code = ?)`, code).Scan(&taken); err != nil {
				h.fail(w, err)
				return
			}
			if !taken {
				break
			}
		}
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	if _, err := tx.ExecContext(ctx, `INSERT INTO ext_affiliates (user_id, code, visitors, reward, discount, updated_at, created_at) VALUES (?, ?, 0, NULL, NULL, ?, ?)`, user, code, now, now); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.Affiliate(laravel.WithStatus(w, http.StatusOK, http.StatusCreated), r)
}

func (h *Handlers) AffiliateVisit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	enabled, err := h.settings.ExtensionEnabled(ctx, "Affiliates")
	if err != nil {
		h.fail(w, err)
		return
	}
	if !enabled {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	codeValue, _ := laravel.Field(input, "code")
	code, isString := codeValue.(string)
	switch {
	case codeValue == nil:
		errs.Add("code", "required", nil)
	case !isString:
		errs.Add("code", "string", nil)
	case !affiliateCode.MatchString(code):
		errs.Add("code", "regex", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	var id, owner int64
	err = h.db.QueryRowContext(ctx, `SELECT id, user_id FROM ext_affiliates WHERE code = ? AND enabled = 1 ORDER BY id LIMIT 1`, code).Scan(&id, &owner)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}
	found := err == nil
	user, signedIn := reqctx.UserID(ctx)
	if found && (!signedIn || owner != user) {
		sum := sha1.Sum([]byte(reqctx.ClientIP(ctx)))
		added, err := h.cache.Add(ctx, "affiliate-visit:"+code+":"+hex.EncodeToString(sum[:]), true, 24*time.Hour)
		if err != nil {
			h.fail(w, err)
			return
		}
		if added {
			if _, err := h.db.ExecContext(ctx, `UPDATE ext_affiliates SET visitors = visitors + 1, updated_at = ? WHERE id = ?`, time.Now().In(h.location).Truncate(time.Second), id); err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"valid": found}})
}
