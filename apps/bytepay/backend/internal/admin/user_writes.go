package admin

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const creditMorph = `App\Models\Credit`

func (h *Handlers) uniqueEmail(w http.ResponseWriter, r *http.Request, errs *validate.Errors, input phpstr.OrderedObject, ignore int64) (field, bool) {
	f := lookup(input, "email")
	switch v := f.value.(type) {
	case nil:
		errs.Add("email", "required", nil)
	case string:
		if !laravel.ValidEmail(v) {
			errs.Add("email", "email", nil)
		}
		if utf8.RuneCountInString(v) > 255 {
			errs.Add("email", "max.string", map[string]string{"max": "255"})
		}
		var taken bool
		if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM users WHERE email = ? AND id != ?)`, v, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return f, false
		}
		if taken {
			errs.Add("email", "unique", nil)
		}
	default:
		errs.Add("email", "email", nil)
	}
	return f, true
}

func (h *Handlers) userAudit(r *http.Request, tx *sql.Tx, e audit.Entry) error {
	query, args := audit.Row(r, h.settings.Strings(r.Context(), "trusted_proxies"), h.location, e)
	_, err := tx.ExecContext(r.Context(), query, args...)
	return err
}

func randomPassword() string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, 40)
	for i := range out {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		out[i] = alphabet[n.Int64()]
	}
	return string(out)
}

func (h *Handlers) StoreUser(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.users.create") {
		return
	}
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	first := requiredString(errs, input, "first_name", 255)
	last := requiredString(errs, input, "last_name", 255)
	email, ok := h.uniqueEmail(w, r, errs, input, 0)
	if !ok {
		return
	}
	password := lookup(input, "password")
	switch v := password.value.(type) {
	case nil:
	case string:
		if n := utf8.RuneCountInString(v); n < 8 {
			errs.Add("password", "min.string", map[string]string{"min": "8"})
		} else if n > 255 {
			errs.Add("password", "max.string", map[string]string{"max": "255"})
		}
	default:
		errs.Add("password", "string", nil)
	}
	verified := booleanField(errs, input, "email_verified", false)
	sendReset := booleanField(errs, input, "send_reset", false)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if !h.accounts.CanLink(r) {
		reqctx.ToLaravel(w, r)
		return
	}

	plain := password.text()
	if plain == "" {
		plain = randomPassword()
	}
	hash, err := laravel.HashPassword(plain)
	if err != nil {
		h.fail(w, err)
		return
	}
	now := nowIn(h.location)
	var verifiedAt any
	if b, _ := laravelBool(verified); b {
		verifiedAt = now.Format("2006-01-02 15:04:05")
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO users (first_name, last_name, email, password, email_verified_at, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		first.text(), last.text(), email.text(), hash, verifiedAt, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.userAudit(r, tx, audit.Entry{Event: "created", AuditableType: userMorph, AuditableID: id, New: phpstr.OrderedObject{
		{Key: "first_name", Value: first.text()}, {Key: "last_name", Value: last.text()}, {Key: "email", Value: email.text()},
		{Key: "password", Value: hash}, {Key: "email_verified_at", Value: verifiedAt}, {Key: "id", Value: id},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	actor, _ := reqctx.UserID(ctx)
	message := bridge.Message{Events: []bridge.Event{{Model: userMorph, ID: id, Event: "created", UserID: &actor}}}
	if b, _ := laravelBool(sendReset); b || password.text() == "" {
		notice, err := h.accounts.PasswordResetNotice(r, id, email.text())
		if err != nil {
			h.fail(w, err)
			return
		}
		message.Notify = append(message.Notify, notice)
	}
	h.events.Deliver(ctx, h.origin(r), message)
	h.writeUser(w, r, id, http.StatusCreated)
}

func rolePermissions(raw sql.NullString) []string {
	var out []string
	if !raw.Valid {
		return out
	}
	var decoded []any
	if json.Unmarshal([]byte(raw.String), &decoded) == nil {
		for _, item := range decoded {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func (h *Handlers) UpdateUser(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.users.update") {
		return
	}
	id, ok := h.findID(w, r, "user", "users", userMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	first := requiredString(errs, input, "first_name", 255)
	last := requiredString(errs, input, "last_name", 255)
	email, ok := h.uniqueEmail(w, r, errs, input, id)
	if !ok {
		return
	}
	verifiedField := lookup(input, "email_verified")
	verified := booleanField(errs, input, "email_verified", false)
	role, ok := nullableInteger(errs, input, "role_id", noLimit, noLimit)
	if !ok {
		reqctx.ToLaravel(w, r)
		return
	}
	if !h.existingID(w, r, errs, role, "role_id", "roles") {
		return
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	var curFirst, curLast sql.NullString
	var curEmail string
	var curRole sql.NullInt64
	var curVerified, rolePerms sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT u.first_name, u.last_name, u.email, u.role_id, DATE_FORMAT(u.email_verified_at, '%Y-%m-%d %H:%i:%s'), r.permissions
		FROM users u LEFT JOIN roles r ON r.id = u.role_id WHERE u.id = ?`, id).Scan(&curFirst, &curLast, &curEmail, &curRole, &curVerified, &rolePerms); err != nil {
		h.fail(w, err)
		return
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	current := map[string]any{"first_name": str(curFirst), "last_name": str(curLast), "email": curEmail, "role_id": nil, "email_verified_at": str(curVerified)}
	if curRole.Valid {
		current["role_id"] = curRole.Int64
	}
	next := map[string]any{"first_name": first.text(), "last_name": last.text(), "email": email.text()}
	if verifiedField.present {
		if b, _ := laravelBool(verified); b {
			if curVerified.Valid {
				next["email_verified_at"] = curVerified.String
			} else {
				next["email_verified_at"] = nowIn(h.location).Format("2006-01-02 15:04:05")
			}
		} else {
			next["email_verified_at"] = nil
		}
	}
	if role.present {
		wanted, _ := integerValue(role.value)
		if wanted != curRole.Int64 {
			if !authorize(w, r, "admin.roles.update") {
				return
			}
			actor, _ := reqctx.UserID(ctx)
			if actor == id {
				laravel.WriteError(w, http.StatusUnprocessableEntity, "You cannot change your own role.", "")
				return
			}
			affected := rolePermissions(rolePerms)
			if role.value != nil {
				var target sql.NullString
				err := h.db.QueryRowContext(ctx, `SELECT permissions FROM roles WHERE id = ?`, wanted).Scan(&target)
				if err != nil && err != sql.ErrNoRows {
					h.fail(w, err)
					return
				}
				affected = append(affected, rolePermissions(target)...)
			}
			allowed := can(ctx, "*")
			if !allowed {
				allowed = true
				for _, p := range affected {
					if !can(ctx, p) {
						allowed = false
						break
					}
				}
			}
			if !allowed {
				laravel.WriteError(w, http.StatusUnprocessableEntity, "You can only assign or remove roles whose permissions you have yourself.", "")
				return
			}
			next["role_id"] = phpValue(role.value)
		}
	}

	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	old := map[string]any{}
	var sets []string
	var args []any
	for _, column := range []string{"first_name", "last_name", "email", "role_id", "email_verified_at"} {
		value, given := next[column]
		if !given || sameRaw(value, current[column]) {
			continue
		}
		oldValues = append(oldValues, phpstr.KeyValue{Key: column, Value: current[column]})
		newValues = append(newValues, phpstr.KeyValue{Key: column, Value: value})
		old[column] = current[column]
		sets = append(sets, "`"+column+"` = ?")
		args = append(args, value)
	}
	if len(sets) > 0 {
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		var updated sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM users WHERE id = ?`, id).Scan(&updated); err != nil {
			h.fail(w, err)
			return
		}
		sets = append(sets, "updated_at = ?")
		args = append(args, nowIn(h.location), id)
		if _, err := tx.ExecContext(ctx, "UPDATE users SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := h.userAudit(r, tx, audit.Entry{Event: "updated", AuditableType: userMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
		if updated.Valid {
			old["updated_at"] = updated.String
		}
		actor, _ := reqctx.UserID(ctx)
		h.events.Fire(ctx, h.origin(r), bridge.Event{Model: userMorph, ID: id, Event: "updated", Old: old, UserID: &actor})
	}
	h.writeUser(w, r, id, http.StatusOK)
}

func (h *Handlers) ResetUserTwoFactor(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.users.update") {
		return
	}
	id, ok := h.findID(w, r, "user", "users", userMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	var secret, updated sql.NullString
	if err := h.db.QueryRowContext(ctx, `SELECT tfa_secret, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM users WHERE id = ?`, id).Scan(&secret, &updated); err != nil {
		h.fail(w, err)
		return
	}
	if secret.Valid {
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE users SET tfa_secret = NULL, updated_at = ? WHERE id = ?`, nowIn(h.location), id); err != nil {
			h.fail(w, err)
			return
		}
		if err := h.userAudit(r, tx, audit.Entry{Event: "updated", AuditableType: userMorph, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "tfa_secret", Value: secret.String}}, New: phpstr.OrderedObject{{Key: "tfa_secret", Value: nil}}}); err != nil {
			h.fail(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			h.fail(w, err)
			return
		}
		old := map[string]any{"tfa_secret": secret.String}
		if updated.Valid {
			old["updated_at"] = updated.String
		}
		actor, _ := reqctx.UserID(ctx)
		h.events.Fire(ctx, h.origin(r), bridge.Event{Model: userMorph, ID: id, Event: "updated", Old: old, UserID: &actor})
	}
	h.writeUser(w, r, id, http.StatusOK)
}

func (h *Handlers) SendUserPasswordReset(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.users.update") {
		return
	}
	id, ok := h.findID(w, r, "user", "users", userMorph)
	if !ok {
		return
	}
	if !h.accounts.CanLink(r) {
		reqctx.ToLaravel(w, r)
		return
	}
	ctx := r.Context()
	var email string
	if err := h.db.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, id).Scan(&email); err != nil {
		h.fail(w, err)
		return
	}
	notice, err := h.accounts.PasswordResetNotice(r, id, email)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.events.Deliver(ctx, h.origin(r), bridge.Message{Notify: []bridge.Notify{notice}})
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": "Password reset email sent."})
}

func (h *Handlers) UpdateUserCredits(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.credits.update") {
		return
	}
	id, ok := h.findID(w, r, "user", "users", userMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	currency := requiredString(errs, input, "currency_code", 0)
	if code, isString := currency.value.(string); isString {
		if utf8.RuneCountInString(code) != 3 {
			errs.Add("currency_code", "size.string", map[string]string{"size": "3"})
		}
		var exists bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM currencies WHERE code = ?)`, code).Scan(&exists); err != nil {
			h.fail(w, err)
			return
		}
		if !exists {
			errs.Add("currency_code", "exists", nil)
		}
	}
	amountField := lookup(input, "amount")
	var amount float64
	switch v := amountField.value.(type) {
	case nil:
		errs.Add("amount", "required", nil)
	case json.Number:
		amount, _ = v.Float64()
	case string:
		if phpNumeric.MatchString(v) {
			amount, _ = strconv.ParseFloat(v, 64)
		} else {
			errs.Add("amount", "numeric", nil)
			amountField.value = nil
		}
	default:
		reqctx.ToLaravel(w, r)
		return
	}
	if amountField.value != nil {
		if amount < 0 {
			errs.Add("amount", "min.numeric", map[string]string{"min": "0"})
		}
		if amount > 99999999 {
			errs.Add("amount", "max.numeric", map[string]string{"max": "99999999"})
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	value := phpValue(amountField.value)
	actor, _ := reqctx.UserID(ctx)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	var creditID int64
	var current string
	var updated sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id, amount, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM credits WHERE user_id = ? AND currency_code = ? ORDER BY id LIMIT 1 FOR UPDATE`, id, currency.text()).Scan(&creditID, &current, &updated)
	var event *bridge.Event
	now := nowIn(h.location)
	switch {
	case err == nil:
		if !sameRaw(value, current) {
			if _, err := tx.ExecContext(ctx, `UPDATE credits SET amount = ?, updated_at = ? WHERE id = ?`, value, now, creditID); err != nil {
				h.fail(w, err)
				return
			}
			if err := h.userAudit(r, tx, audit.Entry{Event: "updated", AuditableType: creditMorph, AuditableID: creditID,
				Old: phpstr.OrderedObject{{Key: "amount", Value: current}}, New: phpstr.OrderedObject{{Key: "amount", Value: value}}}); err != nil {
				h.fail(w, err)
				return
			}
			old := map[string]any{"amount": current}
			if updated.Valid {
				old["updated_at"] = updated.String
			}
			event = &bridge.Event{Model: creditMorph, ID: creditID, Event: "updated", Old: old, UserID: &actor}
		}
	case err == sql.ErrNoRows:
		if amount > 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO credits (user_id, currency_code, amount, updated_at, created_at) VALUES (?, ?, ?, ?, ?)`, id, currency.text(), value, now, now)
			if err != nil {
				h.fail(w, err)
				return
			}
			creditID, err = res.LastInsertId()
			if err != nil {
				h.fail(w, err)
				return
			}
			if err := h.userAudit(r, tx, audit.Entry{Event: "created", AuditableType: creditMorph, AuditableID: creditID, New: phpstr.OrderedObject{
				{Key: "user_id", Value: id}, {Key: "currency_code", Value: currency.text()}, {Key: "amount", Value: value}, {Key: "id", Value: creditID},
			}}); err != nil {
				h.fail(w, err)
				return
			}
			event = &bridge.Event{Model: creditMorph, ID: creditID, Event: "created", UserID: &actor}
		}
	default:
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	if event != nil {
		h.events.Fire(ctx, h.origin(r), *event)
	}
	h.writeUser(w, r, id, http.StatusOK)
}

func (h *Handlers) DestroyUser(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.users.delete") {
		return
	}
	id, ok := h.findID(w, r, "user", "users", userMorph)
	if !ok {
		return
	}
	ctx := r.Context()
	actor, _ := reqctx.UserID(ctx)
	if actor == id {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "You cannot delete your own account.", "")
		return
	}
	var first, last, verified, password, secret, created, updated sql.NullString
	var email string
	var role sql.NullInt64
	if err := h.db.QueryRowContext(ctx, `SELECT first_name, last_name, email, role_id, DATE_FORMAT(email_verified_at, '%Y-%m-%d %H:%i:%s'), password, tfa_secret,
		DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM users WHERE id = ?`, id).
		Scan(&first, &last, &email, &role, &verified, &password, &secret, &created, &updated); err != nil {
		h.fail(w, err)
		return
	}
	if role.Valid && role.Int64 != 0 && !can(ctx, "*") {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Only full administrators can delete staff accounts.", "")
		return
	}
	var busy bool
	if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE user_id = ? AND status IN ('active', 'suspended', 'pending'))`, id).Scan(&busy); err != nil {
		h.fail(w, err)
		return
	}
	if busy {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Cancel or terminate this customer's services before deleting the account.", "")
		return
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	var roleValue any
	if role.Valid {
		roleValue = role.Int64
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.userAudit(r, tx, audit.Entry{Event: "deleted", AuditableType: userMorph, AuditableID: id, Old: phpstr.OrderedObject{
		{Key: "id", Value: id}, {Key: "first_name", Value: str(first)}, {Key: "last_name", Value: str(last)}, {Key: "email", Value: email},
		{Key: "role_id", Value: roleValue}, {Key: "email_verified_at", Value: str(verified)}, {Key: "password", Value: str(password)}, {Key: "tfa_secret", Value: str(secret)},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.events.Fire(ctx, h.origin(r), bridge.Event{Model: userMorph, ID: id, Event: "deleted", UserID: &actor, Old: map[string]any{
		"first_name": str(first), "last_name": str(last), "email": email, "role_id": roleValue, "email_verified_at": str(verified),
		"created_at": str(created), "updated_at": str(updated),
	}})
	noContent(w)
}
