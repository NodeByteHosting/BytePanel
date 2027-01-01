package account

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) now() time.Time { return time.Now().In(h.location).Truncate(time.Second) }

func (h *Handlers) ReadAllNotifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := reqctx.UserID(ctx)
	if _, err := h.db.ExecContext(ctx, `UPDATE notifications SET read_at = ?, updated_at = ? WHERE user_id = ? AND read_at IS NULL`, h.now(), h.now(), id); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) ReadNotification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	raw := r.PathValue("notification")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Notification] `+raw, "")
		return
	}
	var n Notification
	var link sql.NullString
	var readAt sql.NullTime
	err = h.db.QueryRowContext(ctx, `SELECT id, title, body, url, read_at, created_at FROM notifications WHERE user_id = ? AND id = ?`, user, id).
		Scan(&n.ID, &n.Title, &n.Body, &link, &readAt, &n.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Notification] `+strconv.FormatInt(id, 10), "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if !readAt.Valid {
		now := h.now()
		if _, err := h.db.ExecContext(ctx, `UPDATE notifications SET read_at = ?, updated_at = ? WHERE id = ?`, now, now, id); err != nil {
			h.fail(w, err)
			return
		}
		readAt = sql.NullTime{Time: now, Valid: true}
	}
	n.Read = readAt.Valid
	n.URL = h.panelURL(link)
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": n})
}

func phpBool(value any) (bool, bool) {
	switch v := value.(type) {
	case bool:
		return v, true
	case json.Number:
		switch v.String() {
		case "1":
			return true, true
		case "0":
			return false, true
		}
	case string:
		switch v {
		case "1":
			return true, true
		case "0":
			return false, true
		}
	}
	return false, false
}

func (h *Handlers) UpdateNotificationPreferences(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)

	raw, present := laravel.Field(input, "preferences")
	prefs, isObject := raw.(phpstr.OrderedObject)
	list, isList := raw.([]any)
	if isList {
		prefs = phpstr.OrderedObject{}
		for i, item := range list {
			prefs = append(prefs, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
		}
		isObject = true
	}
	switch {
	case !present || raw == nil || (isObject && len(prefs) == 0):
		errs.Add("preferences", "required", nil)
	case !isObject:
		errs.Add("preferences", "array", nil)
	}
	if isObject {
		for _, kv := range prefs {
			if _, ok := kv.Value.(phpstr.OrderedObject); !ok {
				if _, isArray := kv.Value.([]any); !isArray {
					errs.AddWildcard("preferences."+kv.Key, "array", nil)
				}
			}
		}
		for _, field := range []string{"mail_enabled", "in_app_enabled"} {
			for _, kv := range prefs {
				values, ok := kv.Value.(phpstr.OrderedObject)
				if !ok {
					continue
				}
				if value, has := laravel.Field(values, field); has {
					if _, valid := phpBool(value); !valid {
						errs.AddWildcard("preferences."+kv.Key+"."+field, "boolean", nil)
					}
				}
			}
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	templates, err := h.preferenceRows(ctx, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, t := range templates {
		if !(t.MailControllable || t.InAppControllable) {
			continue
		}
		value, ok := laravel.Field(prefs, t.Key)
		if !ok || value == nil {
			continue
		}
		values, _ := value.(phpstr.OrderedObject)
		_, hasMail := laravel.Field(values, "mail_enabled")
		_, hasApp := laravel.Field(values, "in_app_enabled")
		if !hasMail && !hasApp {
			continue
		}
		mail, app := t.MailEnabled, t.InAppEnabled
		if v, has := laravel.Field(values, "mail_enabled"); has && v != nil {
			mail, _ = phpBool(v)
		}
		if v, has := laravel.Field(values, "in_app_enabled"); has && v != nil {
			app, _ = phpBool(v)
		}
		var existing int64
		var curMail, curApp bool
		err := h.db.QueryRowContext(ctx, `SELECT id, mail_enabled, in_app_enabled FROM notification_preferences WHERE user_id = ? AND notification_template_id = ? ORDER BY id LIMIT 1`, user, t.templateID).
			Scan(&existing, &curMail, &curApp)
		now := h.now()
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = h.db.ExecContext(ctx, `INSERT INTO notification_preferences (user_id, notification_template_id, mail_enabled, in_app_enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
				user, t.templateID, mail, app, now, now)
		case err == nil && (curMail != mail || curApp != app):
			_, err = h.db.ExecContext(ctx, `UPDATE notification_preferences SET mail_enabled = ?, in_app_enabled = ?, updated_at = ? WHERE id = ?`, mail, app, now, existing)
		}
		if err != nil {
			h.fail(w, err)
			return
		}
	}
	h.NotificationPreferences(w, r)
}

func (h *Handlers) DestroySession(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	current, _ := reqctx.SessionID(ctx)
	var id int64
	err := h.db.QueryRowContext(ctx, `SELECT id FROM user_sessions WHERE user_id = ? AND ulid = ? ORDER BY id LIMIT 1`, user, r.PathValue("session")).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\UserSession].`, "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if id == current {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Use log out to end the current session.", "current_session")
		return
	}
	if _, err := h.db.ExecContext(ctx, `DELETE FROM user_sessions WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) DestroyOtherSessions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	current, hasCurrent := reqctx.SessionID(ctx)
	query, args := `DELETE FROM user_sessions WHERE user_id = ?`, []any{user}
	if hasCurrent {
		query += ` AND id != ?`
		args = append(args, current)
	}
	if _, err := h.db.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	value, _ := laravel.Field(input, "endpoint")
	endpoint, isString := value.(string)
	switch {
	case value == nil:
		errs.Add("endpoint", "required", nil)
	case !isString:
		errs.Add("endpoint", "string", nil)
	case len([]rune(endpoint)) > 500:
		errs.Add("endpoint", "max.string", map[string]string{"max": "500"})
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if _, err := h.db.ExecContext(ctx, `DELETE FROM notification_subscriptions WHERE user_id = ? AND endpoint = ?`, user, endpoint); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
