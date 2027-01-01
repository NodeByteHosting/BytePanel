package ticketmail

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/provision"
	"nodebytehosting/bytepay-backend/internal/settings"
)

type Importer struct {
	db       *sql.DB
	settings *settings.Store
	location *time.Location
	events   *bridge.Client
	appRoot  string
	log      *slog.Logger
}

func New(db *sql.DB, store *settings.Store, location *time.Location, events *bridge.Client, appRoot string, log *slog.Logger) *Importer {
	return &Importer{db: db, settings: store, location: location, events: events, appRoot: appRoot, log: log}
}

type attachment struct {
	name string
	data []byte
}

type parsed struct {
	messageID, subject, from, to string
	inReplyTo                    []string
	text                         string
	attachments                  []attachment
}

var decoder = new(mime.WordDecoder)

func decodeHeader(s string) string {
	out, err := decoder.DecodeHeader(s)
	if err != nil {
		return s
	}
	return out
}

func stripID(s string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(s), "<"), ">")
}

func address(raw string) string {
	list, err := mail.ParseAddressList(raw)
	if err != nil || len(list) == 0 {
		return strings.TrimSpace(raw)
	}
	return list[0].Address
}

func decodeBody(data []byte, encoding string) []byte {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		out, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, bytes.NewReader(bytes.ReplaceAll(data, []byte("\r\n"), nil))))
		if err == nil {
			return out
		}
	case "quoted-printable":
		out, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(data)))
		if err == nil {
			return out
		}
	}
	return data
}

func (p *parsed) walk(header mail.Header, body []byte) {
	kind, params, _ := mime.ParseMediaType(header.Get("Content-Type"))
	if kind == "" {
		kind = "text/plain"
	}
	disposition, dparams, _ := mime.ParseMediaType(header.Get("Content-Disposition"))
	if strings.HasPrefix(kind, "multipart/") {
		reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		for {
			part, err := reader.NextRawPart()
			if err != nil {
				return
			}
			data, _ := io.ReadAll(part)
			p.walk(mail.Header(part.Header), data)
		}
	}
	data := decodeBody(body, header.Get("Content-Transfer-Encoding"))
	name := dparams["filename"]
	if name == "" {
		name = params["name"]
	}
	if disposition == "attachment" || (name != "" && !strings.HasPrefix(kind, "text/")) {
		p.attachments = append(p.attachments, attachment{name: decodeHeader(name), data: data})
		return
	}
	if kind == "text/plain" && p.text == "" {
		p.text = string(data)
	}
}

func parse(raw []byte) (*parsed, error) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	body, _ := io.ReadAll(msg.Body)
	p := &parsed{
		messageID: stripID(msg.Header.Get("Message-Id")),
		subject:   decodeHeader(msg.Header.Get("Subject")),
		from:      address(msg.Header.Get("From")),
		to:        address(msg.Header.Get("To")),
	}
	for _, id := range strings.Fields(msg.Header.Get("In-Reply-To")) {
		if v := stripID(id); v != "" {
			p.inReplyTo = append(p.inReplyTo, v)
		}
	}
	p.walk(msg.Header, body)
	return p, nil
}

var replyID = regexp.MustCompile(`^(\d+)@`)

func (im *Importer) text(ctx context.Context, key string) string {
	return im.settings.String(ctx, key, "")
}

func (im *Importer) Run(ctx context.Context) error {
	if !settings.Truthy(func() any { v, _ := im.settings.Get(ctx, "ticket_mail_piping"); return v }()) {
		return nil
	}
	raws, err := fetchSince(im.text(ctx, "ticket_mail_host"), im.text(ctx, "ticket_mail_port"), im.text(ctx, "ticket_mail_email"), im.text(ctx, "ticket_mail_password"), time.Now().In(im.location).AddDate(0, 0, -1))
	if err != nil {
		im.log.Error("FetchEmails failed: " + err.Error())
		return nil
	}
	r := provision.ConsoleRequest(ctx)
	for _, raw := range raws {
		p, err := parse(raw)
		if err != nil {
			im.log.Warn("ticket email could not be parsed", "error", err)
			continue
		}
		if err := im.handle(r, p); err != nil {
			im.log.Error("FetchEmails failed: " + err.Error())
			return nil
		}
	}
	return nil
}

func (im *Importer) logEmail(ctx context.Context, p *parsed, status string) (int64, error) {
	now := time.Now().In(im.location).Truncate(time.Second)
	res, err := im.db.ExecContext(ctx, "INSERT INTO ticket_mail_logs (message_id, subject, `from`, `to`, body, status, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		p.messageID, p.subject, p.from, p.to, p.text, status, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (im *Importer) handle(r *http.Request, p *parsed) error {
	ctx := r.Context()
	var seen bool
	if err := im.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM ticket_mail_logs WHERE message_id = ?)", p.messageID).Scan(&seen); err != nil || seen {
		return err
	}
	fail := func() error { _, err := im.logEmail(ctx, p, "unprocessed"); return err }
	if len(p.inReplyTo) == 0 {
		return fail()
	}
	m := replyID.FindStringSubmatch(p.inReplyTo[0])
	if m == nil {
		return fail()
	}
	var ticket, owner int64
	var email string
	err := im.db.QueryRowContext(ctx, "SELECT t.id, t.user_id, u.email FROM ticket_messages m JOIN tickets t ON t.id = m.ticket_id JOIN users u ON u.id = t.user_id WHERE m.id = ?", m[1]).Scan(&ticket, &owner, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return fail()
	}
	if err != nil {
		return err
	}
	if p.from != email {
		return fail()
	}
	logID, err := im.logEmail(ctx, p, "processed")
	if err != nil {
		return err
	}
	body := ParseReply(p.text)
	now := time.Now().In(im.location).Truncate(time.Second)
	tx, err := im.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "INSERT INTO ticket_messages (message, user_id, ticket_mail_log_id, ticket_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?)", body, owner, logID, ticket, now, now)
	if err != nil {
		return err
	}
	messageID, _ := res.LastInsertId()
	query, args := audit.Row(r, im.settings.Strings(ctx, "trusted_proxies"), im.location, audit.Entry{Event: "created", AuditableType: `App\Models\TicketMessage`, AuditableID: messageID, New: phpstr.OrderedObject{
		{Key: "message", Value: body}, {Key: "user_id", Value: owner}, {Key: "ticket_mail_log_id", Value: logID}, {Key: "ticket_id", Value: ticket}, {Key: "id", Value: messageID},
	}})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	for _, a := range p.attachments {
		ext := strings.TrimPrefix(filepath.Ext(a.name), ".")
		name := laravel.NewULID() + "." + ext
		rel := "tickets/uploads/" + name
		if im.appRoot == "" {
			return errors.New("STORAGE_PATH is not set, ticket email attachments cannot be saved")
		}
		full := filepath.Join(im.appRoot, "tickets", "uploads", name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, a.data, 0o644); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO ticket_message_attachments (uuid, path, filename, mime_type, filesize, ticket_message_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			uuidV4(), rel, a.name, http.DetectContentType(a.data), len(a.data), messageID, now, now); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	im.events.Fire(ctx, bridge.Context{URL: "http://localhost", Method: "GET"}, bridge.Event{Model: `App\Models\TicketMessage`, ID: messageID, Event: "created"})
	return nil
}

func uuidV4() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
