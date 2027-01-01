package account

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
	"nodebytehosting/bytepay-backend/internal/webpush"
)

func (h *Handlers) WithPush(sender *webpush.Sender) *Handlers {
	h.push = sender
	return h
}

func (h *Handlers) Subscribe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.push == nil || !h.push.Ready(ctx) {
		reqctx.ToLaravel(w, r)
		return
	}
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)

	endpointValue, _ := laravel.Field(input, "endpoint")
	endpoint, isString := endpointValue.(string)
	switch {
	case endpointValue == nil:
		errs.Add("endpoint", "required", nil)
	case !isString:
		reqctx.ToLaravel(w, r)
		return
	default:
		if !laravel.IsURL(endpoint) {
			errs.Add("endpoint", "url", nil)
		}
		if utf8.RuneCountInString(endpoint) > 500 {
			errs.Add("endpoint", "max.string", map[string]string{"max": "500"})
		}
		if !strings.HasPrefix(endpoint, "https://") {
			errs.Add("endpoint", "starts_with", map[string]string{"values": "https://"})
		}
	}
	keysValue, _ := laravel.Field(input, "keys")
	keyField := func(name string) string {
		var value any
		if obj, ok := keysValue.(phpstr.OrderedObject); ok {
			value, _ = laravel.Field(obj, name)
		}
		text, isText := value.(string)
		field := "keys." + name
		switch {
		case value == nil:
			errs.Add(field, "required", nil)
		case !isText:
			errs.Add(field, "string", nil)
		case utf8.RuneCountInString(text) > 255:
			errs.Add(field, "max.string", map[string]string{"max": "255"})
		}
		return text
	}
	p256dh := keyField("p256dh")
	auth := keyField("auth")
	if errs.Failed() {
		errs.Write(w)
		return
	}

	now := time.Now().In(h.location).Truncate(time.Second)
	var id int64
	err := h.db.QueryRowContext(ctx, `SELECT id FROM notification_subscriptions WHERE user_id = ? AND endpoint = ? ORDER BY id LIMIT 1`, user, endpoint).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := h.db.ExecContext(ctx, `INSERT INTO notification_subscriptions (user_id, endpoint, p256dh_key, auth_key, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`, user, endpoint, p256dh, auth, now, now)
		if err != nil {
			h.fail(w, err)
			return
		}
		if id, err = res.LastInsertId(); err != nil {
			h.fail(w, err)
			return
		}
	case err != nil:
		h.fail(w, err)
		return
	default:
		if _, err := h.db.ExecContext(ctx, `UPDATE notification_subscriptions SET p256dh_key = ?, auth_key = ?, updated_at = ? WHERE id = ? AND (p256dh_key <> ? OR auth_key <> ?)`, p256dh, auth, now, id, p256dh, auth); err != nil {
			h.fail(w, err)
			return
		}
	}

	var icon any
	if cdn := phpText(h.setting(ctx, "logo_cdn_url")); cdn != "" {
		icon = cdn
	} else if logo := phpText(h.setting(ctx, "logo")); logo != "" {
		icon = laravel.StorageURL(logo)
	}
	name := h.settings.String(ctx, "company_name", h.issuer)
	payload, err := json.Marshal(map[string]any{
		"title": "Push notifications are on", "body": "You will now get notifications from " + name + " on this device.",
		"icon": icon, "url": "/account/notifications", "show_in_app": false, "show_as_push": true,
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	result := h.push.Send(ctx, webpush.Subscription{ID: id, Endpoint: endpoint, P256dh: p256dh, Auth: auth}, payload)
	var reason any
	if !result.OK {
		reason = result.Reason
	}
	laravel.WriteJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"subscribed": true, "test_sent": result.OK, "reason": reason}})
}
