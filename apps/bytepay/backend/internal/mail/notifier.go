package mail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/blade"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/jobs"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/webpush"
)

const notificationMorph = `App\Models\Notification`

type Notifier struct {
	db         *sql.DB
	settings   *settings.Store
	location   *time.Location
	events     *bridge.Client
	queue      *jobs.Queue
	root       string
	panelURL   string
	mailer     string
	key        string
	log        *slog.Logger
	push       *webpush.Sender
	invoicePDF InvoicePDF
}

func NewNotifier(db *sql.DB, store *settings.Store, location *time.Location, events *bridge.Client, queue *jobs.Queue, root, panelURL, mailer, key string, log *slog.Logger) *Notifier {
	n := &Notifier{db: db, settings: store, location: location, events: events, queue: queue, root: root, panelURL: panelURL, mailer: mailer, key: key, log: log}
	queue.Register("mail.send", `App\Mail\Mail`, n.deliver)
	return n
}

func (n *Notifier) WithPush(sender *webpush.Sender) *Notifier {
	n.push = sender
	n.queue.Register("push.send", `App\Listeners\NotificationCreatedListener`, func(ctx context.Context, payload json.RawMessage) error {
		var job struct {
			NotificationID int64 `json:"notification_id"`
		}
		if err := json.Unmarshal(payload, &job); err != nil {
			return err
		}
		return sender.Notify(ctx, job.NotificationID)
	})
	return n
}

type template struct {
	id                int64
	subject, body     string
	enabled           bool
	mailMode, appMode string
	appTitle, appBody sql.NullString
	appURL            sql.NullString
	cc, bcc           []string
}

func (n *Notifier) template(ctx context.Context, key string) (*template, error) {
	t := &template{}
	var cc, bcc sql.NullString
	err := n.db.QueryRowContext(ctx, "SELECT id, subject, body, enabled, mail_enabled, in_app_enabled, in_app_title, in_app_body, in_app_url, cc, bcc FROM notification_templates WHERE `key` = ? ORDER BY id LIMIT 1", key).
		Scan(&t.id, &t.subject, &t.body, &t.enabled, &t.mailMode, &t.appMode, &t.appTitle, &t.appBody, &t.appURL, &cc, &bcc)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(cc.String), &t.cc)
	_ = json.Unmarshal([]byte(bcc.String), &t.bcc)
	return t, nil
}

func enabledFor(mode string, preference sql.NullBool) bool {
	switch mode {
	case "force":
		return true
	case "never":
		return false
	}
	if preference.Valid {
		return preference.Bool
	}
	return mode == "choice_on"
}

func (n *Notifier) site(r *http.Request, override string) Site {
	root := n.root
	if override != "" {
		root = override
	} else if r != nil && r.Host != "" && r.URL.Host != "localhost" {
		scheme := "http"
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			scheme = "https"
		}
		root = scheme + "://" + r.Host
	}
	return Site{Root: root, PanelURL: n.panelURL, Settings: func(key string) (any, bool) { return n.settings.Get(context.Background(), key) }}
}

type Options struct {
	ShowInApp   bool
	ShowAsPush  bool
	Attachments []Attachment
	Headers     map[string]string
	ReplyTo     string
	Root        string
	Deferred    bool
}

func DefaultOptions() Options {
	return Options{ShowInApp: true, ShowAsPush: true}
}

func (n *Notifier) Send(ctx context.Context, r *http.Request, key string, user int64, data map[string]any, opts Options) ([]int64, error) {
	t, err := n.template(ctx, key)
	if err != nil || t == nil || !t.enabled {
		return nil, err
	}
	var mailPref, appPref sql.NullBool
	err = n.db.QueryRowContext(ctx, `SELECT mail_enabled, in_app_enabled FROM notification_preferences WHERE user_id = ? AND notification_template_id = ? ORDER BY id LIMIT 1`, user, t.id).Scan(&mailPref, &appPref)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	site := n.site(r, opts.Root)
	disabled, _ := n.settings.Get(ctx, "mail_disable")
	if enabledFor(t.mailMode, mailPref) && !settings.Truthy(disabled) {
		if err := n.email(ctx, site, key, t, user, data, opts); err != nil {
			return nil, err
		}
	}
	var created []int64
	if enabledFor(t.appMode, appPref) {
		id, err := n.inApp(ctx, r, site, t, user, data, opts)
		if err != nil {
			return nil, err
		}
		if id != 0 {
			created = append(created, id)
		}
	}
	return created, nil
}

type delivery struct {
	LogID   int64             `json:"email_log_id"`
	To      []string          `json:"to"`
	Cc      []string          `json:"cc,omitempty"`
	Bcc     []string          `json:"bcc,omitempty"`
	ReplyTo string            `json:"reply_to,omitempty"`
	Subject string            `json:"subject"`
	HTML    string            `json:"html"`
	Headers map[string]string `json:"headers,omitempty"`
	Files   []Attachment      `json:"attachments,omitempty"`
}

func (n *Notifier) email(ctx context.Context, site Site, key string, t *template, user int64, data map[string]any, opts Options) error {
	var email string
	if err := n.db.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, user).Scan(&email); err != nil {
		return err
	}
	subject, html, err := site.Render(Template{Subject: t.subject, Body: t.body}, data)
	if err != nil {
		return err
	}
	now := time.Now().In(n.location).Truncate(time.Second)
	res, err := n.db.ExecContext(ctx, "INSERT INTO email_logs (user_id, subject, `to`, body, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?)", user, subject, email, html, now, now)
	if err != nil {
		return err
	}
	logID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	headers, replyTo := opts.Headers, opts.ReplyTo
	if key == "new_ticket_message" {
		headers, replyTo = n.ticketHeaders(ctx, data, headers, replyTo)
	}
	return n.queue.Dispatch(ctx, "mail.send", delivery{LogID: logID, To: []string{email}, Cc: t.cc, Bcc: t.bcc, ReplyTo: replyTo, Subject: subject, HTML: html, Headers: headers, Files: opts.Attachments})
}

func (n *Notifier) ticketHeaders(ctx context.Context, data map[string]any, headers map[string]string, replyTo string) (map[string]string, string) {
	message, ok := data["ticketMessage"].(*Record)
	if !ok {
		return headers, replyTo
	}
	host := n.root
	if u, err := url.Parse(n.root); err == nil {
		host = u.Hostname()
	}
	out := map[string]string{}
	for k, v := range headers {
		out[k] = v
	}
	ticketID := message.Get("ticket_id")
	out["Message-ID"] = "<" + strconv.FormatInt(message.ID(), 10) + "@" + host + ">"
	var previous int64
	err := n.db.QueryRowContext(ctx, `SELECT m.id FROM ticket_messages m JOIN tickets t ON t.id = m.ticket_id WHERE m.ticket_id = ? AND m.user_id != t.user_id ORDER BY m.id DESC LIMIT 1 OFFSET 1`, ticketID).Scan(&previous)
	if err == nil {
		out["In-Reply-To"] = "<" + strconv.FormatInt(previous, 10) + "@" + host + ">"
	}
	out["References"] = "<" + fmt.Sprint(ticketID) + "@" + host + ">"
	piping, _ := n.settings.Get(ctx, "ticket_mail_piping")
	if settings.Truthy(piping) {
		address, _ := n.settings.Get(ctx, "ticket_mail_email")
		replyTo, _ = settings.PHPString(address)
	}
	return out, replyTo
}

func (n *Notifier) server(ctx context.Context) Server {
	text := func(key string) string {
		v, _ := n.settings.Get(ctx, key)
		s, _ := settings.PHPString(v)
		return s
	}
	return Server{Host: text("mail_host"), Port: text("mail_port"), Username: text("mail_username"), Password: text("mail_password"), Encryption: text("mail_encryption"),
		FromEmail: text("mail_from_address"), FromName: text("mail_from_name")}
}

func (n *Notifier) deliver(ctx context.Context, payload json.RawMessage) error {
	var d delivery
	if err := json.Unmarshal(payload, &d); err != nil {
		return err
	}
	var err error
	if n.mailer != "array" && n.mailer != "log" {
		err = n.server(ctx).Send(Message{To: d.To, Cc: d.Cc, Bcc: d.Bcc, ReplyTo: d.ReplyTo, Subject: d.Subject, HTML: d.HTML, Headers: d.Headers, Attachments: d.Files})
	}
	now := time.Now().In(n.location).Truncate(time.Second)
	if err != nil {
		if _, dbErr := n.db.ExecContext(ctx, `UPDATE email_logs SET status = 'failed', error = ?, updated_at = ? WHERE id = ?`, err.Error(), now, d.LogID); dbErr != nil {
			n.log.Error("recording failed email", "email_log", d.LogID, "error", dbErr)
		}
		return err
	}
	_, dbErr := n.db.ExecContext(ctx, `UPDATE email_logs SET status = 'sent', sent_at = ?, updated_at = ? WHERE id = ?`, now, now, d.LogID)
	return dbErr
}

func (n *Notifier) inApp(ctx context.Context, r *http.Request, site Site, t *template, user int64, data map[string]any, opts Options) (int64, error) {
	render := func(src sql.NullString) (any, error) {
		if !src.Valid {
			return nil, nil
		}
		return blade.Render(src.String, &blade.Env{Vars: copyVars(data), Funcs: site.funcs()})
	}
	title, err := render(t.appTitle)
	if err != nil {
		return 0, err
	}
	body, err := render(t.appBody)
	if err != nil {
		return 0, err
	}
	link, err := render(t.appURL)
	if err != nil {
		return 0, err
	}
	now := time.Now().In(n.location).Truncate(time.Second)
	res, err := n.db.ExecContext(ctx, `INSERT INTO notifications (user_id, title, body, url, show_in_app, show_as_push, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user, title, body, link, opts.ShowInApp, opts.ShowAsPush, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if n.push != nil {
		return 0, n.queue.Dispatch(ctx, "push.send", map[string]int64{"notification_id": id})
	}
	if opts.Deferred {
		return id, nil
	}
	if r != nil {
		trusted := n.settings.Strings(ctx, "trusted_proxies")
		origin, ip, agent, method := audit.Origin(r, trusted)
		n.events.Fire(ctx, bridge.Context{URL: origin, IP: ip, UserAgent: agent, Method: method}, bridge.Event{Model: notificationMorph, ID: id, Event: "created"})
	} else {
		n.events.Fire(ctx, bridge.Context{}, bridge.Event{Model: notificationMorph, ID: id, Event: "created"})
	}
	return id, nil
}

func copyVars(data map[string]any) map[string]any {
	out := make(map[string]any, len(data))
	for k, v := range data {
		out[k] = v
	}
	return out
}

func (n *Notifier) SendSystemNotice(ctx context.Context, r *http.Request, appName, subject, body string) error {
	disabled, _ := n.settings.Get(ctx, "mail_disable")
	if settings.Truthy(disabled) {
		return nil
	}
	address, _ := n.settings.Get(ctx, "system_email_address")
	to, _ := settings.PHPString(address)
	if to == "" {
		return nil
	}
	return n.SendSystem(ctx, r, appName, to, subject, body)
}

func (n *Notifier) SendSystem(ctx context.Context, r *http.Request, appName, to, subject, body string) error {
	full := "<p>Hi,</p>\n\n" + body + "\n\n<small>This is an automated message sent from " + appName + "</small>"
	_, html, err := n.site(r, "").Render(Template{Body: full}, map[string]any{})
	if err != nil {
		return err
	}
	if n.mailer == "array" || n.mailer == "log" {
		return nil
	}
	return n.server(ctx).Send(Message{To: []string{to}, Subject: subject, HTML: html})
}
