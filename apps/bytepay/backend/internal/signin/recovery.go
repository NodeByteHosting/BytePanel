package signin

import (
	"crypto/sha1"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/links"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const resetExpiry = 60 * time.Minute

func (h *Handlers) WithLinks(signer *laravel.Signer, l *links.Links) *Handlers {
	h.signer = signer
	h.links = l
	return h
}

func emailField(errs *validate.Errors, input phpstr.OrderedObject) string {
	value, _ := laravel.Field(input, "email")
	email, isString := value.(string)
	switch {
	case value == nil:
		errs.Add("email", "required", nil)
	case !isString || !laravel.ValidEmail(email):
		errs.Add("email", "email", nil)
	}
	return email
}

func captchaField(errs *validate.Errors, input phpstr.OrderedObject) string {
	value, _ := laravel.Field(input, "captcha")
	captcha, isString := value.(string)
	if value != nil && !isString {
		errs.Add("captcha", "string", nil)
	}
	return captcha
}

func (h *Handlers) origin(r *http.Request) bridge.Context {
	url, ip, agent, method := audit.Origin(r, h.settings.Strings(r.Context(), "trusted_proxies"))
	return bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}
}

func (h *Handlers) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.links.Base(r) == "" {
		reqctx.ToLaravel(w, r)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	email := emailField(errs, input)
	captcha := captchaField(errs, input)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if !h.captchaPasses(w, r, captcha) {
		return
	}

	key := "password-reset:" + reqctx.ClientIP(ctx)
	if h.attempts.tooMany(key, 3) {
		fieldError(w, "email", "Too many password reset attempts. Please try again later.")
		return
	}
	h.attempts.hitFor(key, time.Minute)

	var userID int64
	var userEmail string
	var staff bool
	err := h.db.QueryRowContext(ctx, `SELECT u.id, u.email, r.id IS NOT NULL FROM users u LEFT JOIN roles r ON r.id = u.role_id WHERE u.email = ? ORDER BY u.id LIMIT 1`, email).Scan(&userID, &userEmail, &staff)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}
	if err == nil && !staff {
		notice, err := h.accounts.PasswordResetNotice(r, userID, userEmail)
		if err != nil {
			h.fail(w, err)
			return
		}
		h.events.Deliver(ctx, h.origin(r), bridge.Message{Notify: []bridge.Notify{notice}})
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]string{
		"message": "If the email address is associated with an account, you will receive an email with instructions on how to reset your password.",
	})
}

func (h *Handlers) ResetPassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	tokenValue, _ := laravel.Field(input, "token")
	token, tokenIsString := tokenValue.(string)
	switch {
	case tokenValue == nil:
		errs.Add("token", "required", nil)
	case !tokenIsString:
		errs.Add("token", "string", nil)
	}
	email := emailField(errs, input)
	passwordValue, _ := laravel.Field(input, "password")
	password, passwordIsString := passwordValue.(string)
	if passwordValue == nil {
		errs.Add("password", "required", nil)
	} else {
		if confirmation, _ := laravel.Field(input, "password_confirmation"); confirmation != passwordValue {
			errs.Add("password", "confirmed", nil)
		}
		if !passwordIsString {
			errs.Add("password", "string", nil)
		} else if utf8.RuneCountInString(password) < 8 {
			errs.Add("password", "min.string", map[string]string{"min": "8"})
		}
	}
	captcha := captchaField(errs, input)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if !h.captchaPasses(w, r, captcha) {
		return
	}

	var userID int64
	var userEmail, oldHash string
	err := h.db.QueryRowContext(ctx, `SELECT id, email, password FROM users WHERE email = ? ORDER BY id LIMIT 1`, email).Scan(&userID, &userEmail, &oldHash)
	if errors.Is(err, sql.ErrNoRows) {
		fieldError(w, "email", lang.T(ctx, "passwords.user", nil))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	var stored string
	var created sql.NullTime
	err = h.db.QueryRowContext(ctx, `SELECT token, created_at FROM password_reset_tokens WHERE email = ?`, userEmail).Scan(&stored, &created)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}
	if err != nil || !created.Valid || !time.Now().Before(created.Time.Add(resetExpiry)) || !laravel.CheckPassword(stored, token) {
		fieldError(w, "email", lang.T(ctx, "passwords.token", nil))
		return
	}

	newHash, err := laravel.HashPassword(password)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !h.accounts.UpdateUser(w, r, nil, userID, "password", oldHash, newHash) {
		return
	}
	if _, err := h.db.ExecContext(ctx, `DELETE FROM user_sessions WHERE user_id = ?`, userID); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.db.ExecContext(ctx, `DELETE FROM password_reset_tokens WHERE email = ?`, userEmail); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": lang.T(ctx, "passwords.reset", nil)})
}

func (h *Handlers) ResendVerification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	if h.links.Base(r) == "" {
		reqctx.ToLaravel(w, r)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	captcha := captchaField(errs, input)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if !h.captchaPasses(w, r, captcha) {
		return
	}

	var email string
	var verified sql.NullTime
	if err := h.db.QueryRowContext(ctx, `SELECT email, email_verified_at FROM users WHERE id = ?`, user).Scan(&email, &verified); err != nil {
		h.fail(w, err)
		return
	}
	if verified.Valid {
		laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": "Your email address is already verified."})
		return
	}
	key := "email-verification" + strconv.FormatInt(user, 10)
	if h.attempts.tooMany(key, 1) {
		laravel.WriteError(w, http.StatusTooManyRequests, "Too many attempts. Try again later.", "rate_limited")
		return
	}
	h.events.Deliver(ctx, h.origin(r), bridge.Message{Notify: []bridge.Notify{h.accounts.VerificationNotice(r, user, email)}})
	h.attempts.hitFor(key, 120*time.Second)
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": "Verification email sent."})
}

func (h *Handlers) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !h.signer.Valid(r.URL.EscapedPath(), r.URL.RawQuery, time.Now()) {
		laravel.WriteError(w, http.StatusForbidden, "Invalid signature.", "")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		reqctx.ToLaravel(w, r)
		return
	}
	var email string
	var verified sql.NullTime
	err = h.db.QueryRowContext(ctx, `SELECT email, email_verified_at FROM users WHERE id = ?`, id).Scan(&email, &verified)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\User] `+strconv.FormatInt(id, 10), "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	sum := sha1.Sum([]byte(email))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(r.PathValue("hash"))) != 1 {
		laravel.WriteError(w, http.StatusForbidden, "Invalid verification link.", "")
		return
	}
	if !verified.Valid {
		now := time.Now().In(h.location).Format("2006-01-02 15:04:05")
		if !h.accounts.UpdateUser(w, r, nil, id, "email_verified_at", nil, now) {
			return
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": "Your email address has been verified."})
}
