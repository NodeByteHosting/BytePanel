package webpush

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const ttl = 2419200

type Sender struct {
	db       *sql.DB
	settings *settings.Store
	appURL   string
	http     *http.Client
	log      *slog.Logger
}

func New(db *sql.DB, store *settings.Store, appURL string, log *slog.Logger) *Sender {
	return &Sender{db: db, settings: store, appURL: appURL, http: &http.Client{Timeout: 30 * time.Second}, log: log}
}

func (s *Sender) setting(ctx context.Context, key string) string {
	v, _ := s.settings.Get(ctx, key)
	text, _ := settings.PHPString(v)
	return text
}

func (s *Sender) Ready(ctx context.Context) bool {
	public, private := s.setting(ctx, "vapid_public_key"), s.setting(ctx, "vapid_private_key")
	return len(public) > 80 && len(private) > 40
}

type Subscription struct {
	ID       int64
	Endpoint string
	P256dh   string
	Auth     string
}

type Result struct {
	OK      bool
	Expired bool
	Reason  string
}

func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte) Result {
	return s.sendWith(ctx, sub, payload, s.setting(ctx, "vapid_public_key"), s.setting(ctx, "vapid_private_key"))
}

func (s *Sender) sendWith(ctx context.Context, sub Subscription, payload []byte, public, private string) Result {
	res, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth}}, &webpush.Options{
		HTTPClient:      s.http,
		Subscriber:      s.appURL,
		VAPIDPublicKey:  public,
		VAPIDPrivateKey: private,
		TTL:             ttl,
	})
	if err != nil {
		return Result{Reason: err.Error()}
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return Result{OK: true}
	}
	reason := strings.TrimSpace(res.Status + " " + string(body))
	return Result{Expired: res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone, Reason: reason}
}

func PanelURL(link, appURL string) any {
	if link == "" {
		return nil
	}
	parts, err := url.Parse(link)
	if err != nil {
		return nil
	}
	if parts.Host == "" {
		if strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "//") {
			return link
		}
		return nil
	}
	app, _ := url.Parse(appURL)
	if app != nil && app.Hostname() != "" && strings.EqualFold(parts.Hostname(), app.Hostname()) {
		path := parts.EscapedPath()
		if path == "" {
			path = "/"
		}
		if parts.RawQuery != "" {
			path += "?" + parts.RawQuery
		}
		if strings.HasPrefix(path, "/admin") {
			return link
		}
		return path
	}
	if parts.Scheme == "http" || parts.Scheme == "https" {
		return link
	}
	return nil
}

func (s *Sender) Notify(ctx context.Context, notificationID int64) error {
	var user int64
	var title, body, link sql.NullString
	var showInApp, showAsPush bool
	err := s.db.QueryRowContext(ctx, `SELECT user_id, title, body, url, show_in_app, show_as_push FROM notifications WHERE id = ?`, notificationID).
		Scan(&user, &title, &body, &link, &showInApp, &showAsPush)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, endpoint, p256dh_key, auth_key FROM notification_subscriptions WHERE user_id = ? ORDER BY id`, user)
	if err != nil {
		return err
	}
	var subs []Subscription
	for rows.Next() {
		var sub Subscription
		if err := rows.Scan(&sub.ID, &sub.Endpoint, &sub.P256dh, &sub.Auth); err != nil {
			rows.Close()
			return err
		}
		subs = append(subs, sub)
	}
	rows.Close()
	if len(subs) == 0 {
		return nil
	}
	icon := laravel.StorageURL(s.setting(ctx, "logo"))
	nullable := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	payload, err := json.Marshal(map[string]any{
		"title": nullable(title), "body": nullable(body), "icon": icon, "badge": icon,
		"url": PanelURL(link.String, s.appURL), "show_in_app": showInApp, "show_as_push": showAsPush,
	})
	if err != nil {
		return err
	}
	for _, sub := range subs {
		result := s.Send(ctx, sub, payload)
		if !result.OK && result.Expired {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM notification_subscriptions WHERE id = ?`, sub.ID); err != nil {
				return err
			}
		}
		if !result.OK && !result.Expired {
			s.log.Warn("web push failed", "notification", notificationID, "subscription", sub.ID, "reason", result.Reason)
		}
	}
	return nil
}
