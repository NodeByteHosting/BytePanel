package support

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/account"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/paginate"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/richtext"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type Handlers struct {
	db        *sql.DB
	settings  *settings.Store
	accounts  *account.Handlers
	events    *bridge.Client
	creations creationLimiter
	location  *time.Location
	log       *slog.Logger

	attachments string
}

func New(db *sql.DB, store *settings.Store, accounts *account.Handlers, log *slog.Logger) *Handlers {
	return &Handlers{db: db, settings: store, accounts: accounts, log: log}
}

type serviceRef struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

type ticketSummary struct {
	ID           int64             `json:"id"`
	Subject      string            `json:"subject"`
	Status       string            `json:"status"`
	Priority     string            `json:"priority"`
	Department   *string           `json:"department"`
	Service      *serviceRef       `json:"service"`
	MessageCount int64             `json:"message_count"`
	LastReplyAt  laravel.Timestamp `json:"last_reply_at"`
	CreatedAt    laravel.Timestamp `json:"created_at"`

	userID int64
}

const summarySelect = `SELECT t.id, t.user_id, t.subject, t.status, t.priority, t.department, t.created_at, t.updated_at,
	s.id, s.label, p.name,
	(SELECT COUNT(*) FROM ticket_messages m WHERE m.ticket_id = t.id),
	(SELECT m.created_at FROM ticket_messages m WHERE m.ticket_id = t.id ORDER BY m.created_at DESC, m.id LIMIT 1)
	FROM tickets t
	LEFT JOIN services s ON s.id = t.service_id
	LEFT JOIN products p ON p.id = s.product_id`

func (h *Handlers) enabled(w http.ResponseWriter, r *http.Request) bool {
	value, _ := h.settings.Get(r.Context(), "tickets_disabled")
	if settings.Truthy(value) {
		laravel.WriteError(w, http.StatusForbidden, "Support tickets are disabled.", "")
		return false
	}
	return true
}

func (h *Handlers) Tickets(w http.ResponseWriter, r *http.Request) {
	if !h.enabled(w, r) {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	status, _ := errs.In("status", query, "open", "replied", "closed")
	perPage, hasPerPage := errs.Int("per_page", query, validate.Ptr(1), validate.Ptr(100))
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if !hasPerPage {
		perPage = 25
		if value, ok := h.settings.Get(ctx, "pagination"); ok && value != nil {
			s, _ := settings.PHPString(value)
			perPage, _ = strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		}
	}
	page := paginate.CurrentPage(query.Get("page"))
	user, _ := reqctx.UserID(ctx)

	where := ` WHERE t.user_id = ?`
	args := []any{user}
	if status != "" {
		where += ` AND t.status = ?`
		args = append(args, status)
	}
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tickets t`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	tickets, err := h.summaries(ctx, summarySelect+where+` ORDER BY t.updated_at DESC LIMIT ? OFFSET ?`, append(args, perPage, (int64(page)-1)*perPage)...)
	if err != nil {
		h.fail(w, err)
		return
	}

	lastPage := 1
	if perPage > 0 {
		lastPage = max((total+int(perPage)-1)/int(perPage), 1)
	}
	var from, to *int
	if len(tickets) > 0 {
		f := (page-1)*int(perPage) + 1
		t := f + len(tickets) - 1
		from, to = &f, &t
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{
		"data": tickets,
		"meta": map[string]any{"current_page": page, "last_page": lastPage, "per_page": perPage, "total": total, "from": from, "to": to},
	})
}

func (h *Handlers) summaries(ctx context.Context, query string, args ...any) ([]ticketSummary, error) {
	rows, err := h.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ticketSummary{}
	for rows.Next() {
		var t ticketSummary
		var department, label, productName sql.NullString
		var serviceID sql.NullInt64
		var updated, lastReply laravel.Timestamp
		if err := rows.Scan(&t.ID, &t.userID, &t.Subject, &t.Status, &t.Priority, &department, &t.CreatedAt, &updated,
			&serviceID, &label, &productName, &t.MessageCount, &lastReply); err != nil {
			return nil, err
		}
		if department.Valid {
			t.Department = &department.String
		}
		if serviceID.Valid {
			t.Service = &serviceRef{ID: serviceID.Int64, Label: serviceLabel(serviceID.Int64, label, productName)}
		}
		t.LastReplyAt = updated
		if lastReply.Valid {
			t.LastReplyAt = lastReply
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func serviceLabel(id int64, label, product sql.NullString) string {
	if label.Valid && label.String != "" && label.String != "0" {
		return label.String
	}
	return product.String + " #" + strconv.FormatInt(id, 10)
}

type serviceOption struct {
	ID     int64  `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

func (h *Handlers) Options(w http.ResponseWriter, r *http.Request) {
	if !h.enabled(w, r) {
		return
	}
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)

	rows, err := h.db.QueryContext(ctx,
		`SELECT s.id, s.label, s.status, p.name FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.user_id = ? ORDER BY s.id DESC`, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer rows.Close()
	services := []serviceOption{}
	for rows.Next() {
		var s serviceOption
		var label, product sql.NullString
		if err := rows.Scan(&s.ID, &label, &s.Status, &product); err != nil {
			h.fail(w, err)
			return
		}
		s.Label = serviceLabel(s.ID, label, product)
		services = append(services, s)
	}

	departments := []any{}
	switch v := h.setting(ctx, "ticket_departments").(type) {
	case nil:
	case []any:
		departments = v
	case map[string]any:
		for _, item := range v {
			departments = append(departments, item)
		}
	default:
		departments = []any{v}
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"departments":            departments,
		"priorities":             []string{"low", "medium", "high"},
		"services":               services,
		"client_closing_enabled": !settings.Truthy(h.setting(ctx, "ticket_client_closing_disabled")),
		"max_attachments":        5,
		"max_attachment_kb":      10240,
	}})
}

type message struct {
	ID           int64             `json:"id"`
	Staff        bool              `json:"staff"`
	Author       *string           `json:"author"`
	AuthorAvatar *string           `json:"author_avatar"`
	Message      string            `json:"message"`
	HTML         string            `json:"html"`
	Attachments  []attachment      `json:"attachments"`
	CreatedAt    laravel.Timestamp `json:"created_at"`
}

type attachment struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type"`
	Image    bool   `json:"image"`
}

func (h *Handlers) Ticket(w http.ResponseWriter, r *http.Request) {
	if !h.enabled(w, r) {
		return
	}
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	raw := r.PathValue("ticket")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Ticket] `+raw, "")
		return
	}

	h.renderTicket(w, r, user, id, http.StatusOK)
}

func (h *Handlers) renderTicket(w http.ResponseWriter, r *http.Request, user, id int64, status int) {
	ctx := r.Context()
	found, err := h.summaries(ctx, summarySelect+` WHERE t.user_id = ? AND t.id = ?`, user, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(found) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Ticket] `+strconv.FormatInt(id, 10), "")
		return
	}
	ticket := found[0]

	messages, err := h.messages(ctx, ticket)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(messages) > 0 && messages[0].CreatedAt.Valid {
		ticket.LastReplyAt = messages[0].CreatedAt
	}
	laravel.WriteJSON(w, status, map[string]any{"data": map[string]any{
		"id":                     ticket.ID,
		"subject":                ticket.Subject,
		"status":                 ticket.Status,
		"priority":               ticket.Priority,
		"department":             ticket.Department,
		"service":                ticket.Service,
		"message_count":          ticket.MessageCount,
		"last_reply_at":          ticket.LastReplyAt,
		"created_at":             ticket.CreatedAt,
		"client_closing_enabled": !settings.Truthy(h.setting(ctx, "ticket_client_closing_disabled")),
		"messages":               messages,
	}})
}

func (h *Handlers) messages(ctx context.Context, ticket ticketSummary) ([]message, error) {
	rows, err := h.db.QueryContext(ctx,
		`SELECT m.id, m.user_id, m.message, m.created_at, u.id, u.first_name, u.last_name, u.email
		FROM ticket_messages m LEFT JOIN users u ON u.id = m.user_id
		WHERE m.ticket_id = ? ORDER BY m.created_at, m.id`, ticket.ID)
	if err != nil {
		return nil, err
	}
	type row struct {
		msg      message
		authorID sql.NullInt64
		email    string
	}
	var list []row
	index := map[int64]int{}
	for rows.Next() {
		var item row
		var userID int64
		var first, last, email sql.NullString
		if err := rows.Scan(&item.msg.ID, &userID, &item.msg.Message, &item.msg.CreatedAt, &item.authorID, &first, &last, &email); err != nil {
			rows.Close()
			return nil, err
		}
		item.msg.Staff = userID != ticket.userID
		item.msg.HTML = richtext.TicketHTML(item.msg.Message)
		item.msg.Attachments = []attachment{}
		if item.authorID.Valid {
			name := first.String + " " + last.String
			item.msg.Author = &name
			item.email = email.String
		}
		index[item.msg.ID] = len(list)
		list = append(list, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(list) > 0 {
		ids := make([]any, 0, len(list))
		for _, item := range list {
			ids = append(ids, item.msg.ID)
		}
		rows, err = h.db.QueryContext(ctx,
			`SELECT ticket_message_id, uuid, filename, filesize, mime_type FROM ticket_message_attachments
			WHERE ticket_message_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`) ORDER BY id`, ids...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var messageID int64
			var a attachment
			if err := rows.Scan(&messageID, &a.ID, &a.Filename, &a.Size, &a.MimeType); err != nil {
				rows.Close()
				return nil, err
			}
			a.Image = strings.HasPrefix(a.MimeType, "image/")
			item := &list[index[messageID]]
			item.msg.Attachments = append(item.msg.Attachments, a)
		}
		rows.Close()
	}

	out := make([]message, 0, len(list))
	avatars := map[int64]string{}
	for _, item := range list {
		if item.authorID.Valid {
			avatar, ok := avatars[item.authorID.Int64]
			if !ok {
				if avatar, err = h.accounts.Avatar(ctx, item.authorID.Int64, item.email); err != nil {
					return nil, err
				}
				avatars[item.authorID.Int64] = avatar
			}
			item.msg.AuthorAvatar = &avatar
		}
		out = append(out, item.msg)
	}
	return out, nil
}

func (h *Handlers) setting(ctx context.Context, key string) any {
	value, _ := h.settings.Get(ctx, key)
	return value
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	h.log.Error("support request failed", "error", err)
	laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
}
