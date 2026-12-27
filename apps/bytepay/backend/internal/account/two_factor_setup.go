package account

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"

	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/totp"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const twoFactorSetupMinutes = 10

func (h *Handlers) WithTwoFactor(encrypter *laravel.Encrypter, issuer string) *Handlers {
	h.encrypter, h.issuer = encrypter, issuer
	return h
}

func twoFactorSetupKey(user int64) string {
	return "panel-2fa-setup:" + strconv.FormatInt(user, 10)
}

func rawURLEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)>>4, 16)) + strings.ToUpper(strconv.FormatInt(int64(c)&15, 16)))
		}
	}
	return b.String()
}

func (h *Handlers) SetupTwoFactor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.encrypter == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	user, _ := reqctx.UserID(ctx)
	var email string
	var secret *string
	if err := h.db.QueryRowContext(ctx, `SELECT email, tfa_secret FROM users WHERE id = ?`, user).Scan(&email, &secret); err != nil {
		h.fail(w, err)
		return
	}
	if secret != nil {
		if plain, err := h.encrypter.DecryptString(*secret); err == nil && plain != "" && plain != "0" {
			laravel.WriteError(w, http.StatusConflict, "Two-factor authentication is already enabled.", "two_factor_enabled")
			return
		}
	}
	var raw [10]byte
	if _, err := rand.Read(raw[:]); err != nil {
		h.fail(w, err)
		return
	}
	created := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw[:])
	if err := h.cache.Put(ctx, twoFactorSetupKey(user), created, twoFactorSetupMinutes*time.Minute); err != nil {
		h.fail(w, err)
		return
	}
	text := "otpauth://totp/" + rawURLEncode(email) + "?secret=" + rawURLEncode(created) + "&issuer=" + rawURLEncode(h.settings.String(ctx, "company_name", h.issuer)) + "&period=30&algorithm=SHA1&digits=6"
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		h.fail(w, err)
		return
	}
	code.Scale = 8
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"secret":     created,
		"qr_code":    "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()),
		"expires_in": twoFactorSetupMinutes * 60,
	}})
}

func (h *Handlers) EnableTwoFactor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.encrypter == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	value, _ := laravel.Field(input, "code")
	code := phpText(value)
	switch {
	case value == nil:
		errs.Add("code", "required", nil)
	case !isNumeric(value):
		errs.Add("code", "numeric", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	stored, ok, err := h.cache.Get(ctx, twoFactorSetupKey(user))
	if err != nil {
		h.fail(w, err)
		return
	}
	secret, _ := stored.(string)
	if !ok || secret == "" {
		laravel.WriteError(w, http.StatusGone, "The setup has expired. Please start again.", "setup_expired")
		return
	}
	if !totp.Verify(secret, code, time.Now()) {
		message := lang.T(ctx, "account.notifications.two_factor_code_incorrect", nil)
		laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": message, "errors": map[string][]string{"code": {message}}})
		return
	}
	encrypted, err := h.encrypter.EncryptString(secret)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !h.UpdateUser(w, r, &user, user, "tfa_secret", nil, encrypted) {
		return
	}
	if err := h.cache.Forget(ctx, twoFactorSetupKey(user)); err != nil {
		h.fail(w, err)
		return
	}
	query, args := `DELETE FROM user_sessions WHERE user_id = ?`, []any{user}
	if current, ok := reqctx.SessionID(ctx); ok {
		query, args = query+` AND id != ?`, append(args, current)
	}
	if _, err := h.db.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": lang.T(ctx, "account.notifications.two_factor_enabled", nil)})
}

func phpText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "1"
		}
		return ""
	}
	return fmt.Sprint(v)
}

func isNumeric(v any) bool {
	switch t := v.(type) {
	case json.Number:
		return true
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return false
		}
		_, err := strconv.ParseFloat(s, 64)
		return err == nil
	}
	return false
}
