package account

import (
	"net/http"
	"regexp"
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

var (
	hasLetter = regexp.MustCompile(`\pL`)
	hasNumber = regexp.MustCompile(`\pN`)
)

func (h *Handlers) WithEvents(events *bridge.Client, l *links.Links) *Handlers {
	h.events = events
	h.links = l
	return h
}

func stringField(input phpstr.OrderedObject, key string) (string, any) {
	value, _ := laravel.Field(input, key)
	s, _ := value.(string)
	return s, value
}

func requirePassword(errs *validate.Errors, input phpstr.OrderedObject, field string) string {
	value, raw := stringField(input, field)
	switch raw.(type) {
	case nil:
		errs.Add(field, "required", nil)
	case string:
	default:
		errs.Add(field, "string", nil)
	}
	return value
}

func newPassword(errs *validate.Errors, input phpstr.OrderedObject) string {
	value, raw := stringField(input, "password")
	if raw == nil {
		errs.Add("password", "required", nil)
		return ""
	}
	confirmation, _ := laravel.Field(input, "password_confirmation")
	if confirmation != raw {
		errs.Add("password", "confirmed", nil)
	}
	if _, isString := raw.(string); !isString {
		errs.Add("password", "string", nil)
		return ""
	}
	if utf8.RuneCountInString(value) < 8 {
		errs.Add("password", "min.string", map[string]string{"min": "8"})
	}
	if !hasLetter.MatchString(value) {
		errs.Add("password", "password.letters", nil)
	}
	if !hasNumber.MatchString(value) {
		errs.Add("password", "password.numbers", nil)
	}
	return value
}

func (h *Handlers) UpdateUser(w http.ResponseWriter, r *http.Request, actor *int64, user int64, column string, oldValue, newValue any) bool {
	ctx := r.Context()
	now := time.Now().In(h.location).Truncate(time.Second)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return false
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE users SET `"+column+"` = ?, updated_at = ? WHERE id = ?", newValue, now, user); err != nil {
		h.fail(w, err)
		return false
	}
	query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{
		Event: "updated", AuditableType: userType, AuditableID: user,
		Old: phpstr.OrderedObject{{Key: column, Value: oldValue}},
		New: phpstr.OrderedObject{{Key: column, Value: newValue}},
	})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return false
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return false
	}
	url, ip, agent, method := audit.Origin(r, h.settings.Strings(ctx, "trusted_proxies"))
	h.events.Fire(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method},
		bridge.Event{Model: userType, ID: user, Event: "updated", Old: map[string]any{column: oldValue}, UserID: actor})
	return true
}

func (h *Handlers) UpdatePassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	current := requirePassword(errs, input, "current_password")
	password := newPassword(errs, input)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	var hash string
	if err := h.db.QueryRowContext(ctx, `SELECT password FROM users WHERE id = ?`, user).Scan(&hash); err != nil {
		h.fail(w, err)
		return
	}
	if !laravel.CheckPassword(hash, current) {
		message := lang.T(ctx, "account.notifications.password_incorrect", nil)
		laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": message, "errors": map[string][]string{"current_password": {message}}})
		return
	}
	newHash, err := laravel.HashPassword(password)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !h.UpdateUser(w, r, &user, user, "password", hash, newHash) {
		return
	}
	query, args := `DELETE FROM user_sessions WHERE user_id = ?`, []any{user}
	if session, ok := reqctx.SessionID(ctx); ok {
		query += ` AND id != ?`
		args = append(args, session)
	}
	if _, err := h.db.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": lang.T(ctx, "account.notifications.password_changed", nil)})
}

func (h *Handlers) DisableTwoFactor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	password := requirePassword(errs, input, "password")
	if errs.Failed() {
		errs.Write(w)
		return
	}
	var hash string
	var secret *string
	if err := h.db.QueryRowContext(ctx, `SELECT password, tfa_secret FROM users WHERE id = ?`, user).Scan(&hash, &secret); err != nil {
		h.fail(w, err)
		return
	}
	if !laravel.CheckPassword(hash, password) {
		message := lang.T(ctx, "account.notifications.password_incorrect", nil)
		laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": message, "errors": map[string][]string{"password": {message}}})
		return
	}
	if secret != nil {
		if !h.UpdateUser(w, r, &user, user, "tfa_secret", *secret, nil) {
			return
		}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": lang.T(ctx, "account.notifications.two_factor_disabled", nil)})
}

func ValidateNewPassword(errs *validate.Errors, input phpstr.OrderedObject) string {
	return newPassword(errs, input)
}
