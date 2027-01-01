package admin

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/richtext"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var (
	ticketStatuses   = []string{"open", "replied", "closed"}
	ticketPriorities = []string{"low", "medium", "high"}
)

type lastReply struct {
	Staff  bool    `json:"staff"`
	Author *string `json:"author"`
	At     *string `json:"at"`
}

type ticketSummary struct {
	ID           int64        `json:"id"`
	Subject      string       `json:"subject"`
	Status       string       `json:"status"`
	Priority     string       `json:"priority"`
	Department   *string      `json:"department"`
	User         *userSummary `json:"user"`
	AssignedTo   *userSummary `json:"assigned_to"`
	MessageCount int64        `json:"message_count"`
	LastReply    *lastReply   `json:"last_reply"`
	CreatedAt    *string      `json:"created_at"`
	UpdatedAt    *string      `json:"updated_at"`

	userID    int64
	serviceID sql.NullInt64
}

const ticketSelect = `SELECT t.id, t.subject, t.status, t.priority, t.department, t.created_at, t.updated_at, t.user_id, t.service_id,
	u.id, u.first_name, u.last_name, u.email, a.id, a.first_name, a.last_name, a.email,
	(SELECT COUNT(*) FROM ticket_messages m WHERE m.ticket_id = t.id)
	FROM tickets t LEFT JOIN users u ON u.id = t.user_id LEFT JOIN users a ON a.id = t.assigned_to`

func (h *Handlers) scanTickets(ctx context.Context, query string, args []any) ([]*ticketSummary, error) {
	var out []*ticketSummary
	err := h.each(ctx, query, args, func(rows *sql.Rows) error {
		t := &ticketSummary{}
		var department, uFirst, uLast, uEmail, aFirst, aLast, aEmail sql.NullString
		var created, updated sql.NullTime
		var uID, aID sql.NullInt64
		if err := rows.Scan(&t.ID, &t.Subject, &t.Status, &t.Priority, &department, &created, &updated, &t.userID, &t.serviceID,
			&uID, &uFirst, &uLast, &uEmail, &aID, &aFirst, &aLast, &aEmail, &t.MessageCount); err != nil {
			return err
		}
		t.Department = nullString(department)
		t.User = summaryOf(uID, uFirst, uLast, uEmail)
		t.AssignedTo = summaryOf(aID, aFirst, aLast, aEmail)
		t.CreatedAt, t.UpdatedAt = h.iso8601(created), h.iso8601(updated)
		out = append(out, t)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, t := range out {
		var userID sql.NullInt64
		var first, last sql.NullString
		var at sql.NullTime
		var authorExists sql.NullInt64
		err := h.db.QueryRowContext(ctx,
			`SELECT m.user_id, m.created_at, u.id, u.first_name, u.last_name FROM ticket_messages m LEFT JOIN users u ON u.id = m.user_id
			WHERE m.ticket_id = ? ORDER BY m.created_at DESC, m.id LIMIT 1`, t.ID).Scan(&userID, &at, &authorExists, &first, &last)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		reply := &lastReply{Staff: userID.Int64 != t.userID, At: h.iso8601(at)}
		if authorExists.Valid {
			name := first.String + " " + last.String
			reply.Author = &name
		}
		t.LastReply = reply
	}
	return out, nil
}

func (h *Handlers) Tickets(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tickets.viewAny") {
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	errs := validate.New(ctx)
	search, _ := errs.String("search", query, 255)
	status, _ := errs.In("status", query, ticketStatuses...)
	priority, _ := errs.In("priority", query, ticketPriorities...)
	department, _ := errs.String("department", query, 255)
	assigned, _ := errs.In("assigned", query, "me", "none")
	userID, hasUser := errs.Int("user_id", query, nil, nil)
	if errs.Failed() {
		errs.Write(w)
		return
	}

	where := ` WHERE 1 = 1`
	var args []any
	if settings.Truthy(status) {
		where += ` AND t.status = ?`
		args = append(args, status)
	}
	if settings.Truthy(priority) {
		where += ` AND t.priority = ?`
		args = append(args, priority)
	}
	if settings.Truthy(department) {
		where += ` AND t.department = ?`
		args = append(args, department)
	}
	if hasUser && userID != 0 {
		where += ` AND t.user_id = ?`
		args = append(args, userID)
	}
	switch assigned {
	case "me":
		me, _ := reqctx.UserID(ctx)
		where += ` AND t.assigned_to = ?`
		args = append(args, me)
	case "none":
		where += ` AND t.assigned_to IS NULL`
	}
	if settings.Truthy(search) {
		pattern := like(search)
		where += ` AND (t.subject LIKE ? OR EXISTS (SELECT 1 FROM users su WHERE su.id = t.user_id AND (su.email LIKE ? OR concat(su.first_name, ' ', su.last_name) LIKE ?))`
		args = append(args, pattern, pattern, pattern)
		if isDigits(search) {
			n, _ := strconv.ParseInt(search, 10, 64)
			where += ` OR t.id = ?`
			args = append(args, n)
		}
		where += `)`
	}

	p := newPager(r)
	var total int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tickets t`+where, args...).Scan(&total); err != nil {
		h.fail(w, err)
		return
	}
	tickets, err := h.scanTickets(ctx, ticketSelect+where+` ORDER BY CASE t.status WHEN 'open' THEN 0 WHEN 'replied' THEN 1 ELSE 2 END, t.updated_at DESC LIMIT ? OFFSET ?`,
		append(args, p.perPage, p.offset()))
	if err != nil {
		h.fail(w, err)
		return
	}
	if tickets == nil {
		tickets = []*ticketSummary{}
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": tickets, "meta": p.meta(total, len(tickets))})
}

func (h *Handlers) TicketOptions(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tickets.viewAny") {
		return
	}
	ctx := r.Context()
	staff := []userSummary{}
	if err := h.each(ctx, `SELECT id, first_name, last_name, email FROM users WHERE role_id IS NOT NULL ORDER BY first_name`, nil, func(rows *sql.Rows) error {
		var u userSummary
		var first, last sql.NullString
		if err := rows.Scan(&u.ID, &first, &last, &u.Email); err != nil {
			return err
		}
		u.Name = first.String + " " + last.String
		staff = append(staff, u)
		return nil
	}); err != nil {
		h.fail(w, err)
		return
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
		"statuses": ticketStatuses, "priorities": ticketPriorities, "departments": departments, "staff": staff,
	}})
}

type ticketMessage struct {
	ID           int64            `json:"id"`
	Staff        bool             `json:"staff"`
	Author       *string          `json:"author"`
	AuthorAvatar *string          `json:"author_avatar"`
	Message      string           `json:"message"`
	HTML         string           `json:"html"`
	Attachments  []map[string]any `json:"attachments"`
	CreatedAt    *string          `json:"created_at"`
}

func (h *Handlers) Ticket(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tickets.viewAny") {
		return
	}
	raw := r.PathValue("ticket")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Ticket] `+raw, "")
		return
	}
	h.writeTicket(w, r, id, http.StatusOK)
}

func (h *Handlers) writeTicket(w http.ResponseWriter, r *http.Request, id int64, status int) {
	ctx := r.Context()
	found, err := h.scanTickets(ctx, ticketSelect+` WHERE t.id = ?`, []any{id})
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(found) == 0 {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Ticket] `+strconv.FormatInt(id, 10), "")
		return
	}
	t := found[0]

	var service any
	if t.serviceID.Valid {
		var sid int64
		var label, product sql.NullString
		var status string
		err := h.db.QueryRowContext(ctx, `SELECT s.id, s.label, s.status, p.name FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.id = ?`, t.serviceID.Int64).Scan(&sid, &label, &status, &product)
		switch {
		case err == nil:
			name := product.String + " #" + strconv.FormatInt(sid, 10)
			if settings.Truthy(label.String) {
				name = label.String
			}
			service = map[string]any{"id": sid, "label": name, "status": status}
		case !errors.Is(err, sql.ErrNoRows):
			h.fail(w, err)
			return
		}
	}

	type authorRow struct {
		id    sql.NullInt64
		email string
	}
	var messages []*ticketMessage
	var authors []authorRow
	index := map[int64]int{}
	if err := h.each(ctx,
		`SELECT m.id, m.user_id, m.message, m.created_at, u.id, u.first_name, u.last_name, u.email
		FROM ticket_messages m LEFT JOIN users u ON u.id = m.user_id WHERE m.ticket_id = ? ORDER BY m.created_at, m.id`, []any{id}, func(rows *sql.Rows) error {
			m := &ticketMessage{Attachments: []map[string]any{}}
			var userID int64
			var created sql.NullTime
			var authorID sql.NullInt64
			var first, last, email sql.NullString
			if err := rows.Scan(&m.ID, &userID, &m.Message, &created, &authorID, &first, &last, &email); err != nil {
				return err
			}
			m.Staff = userID != t.userID
			m.HTML = richtext.TicketHTML(m.Message)
			m.CreatedAt = h.iso8601(created)
			if authorID.Valid {
				name := first.String + " " + last.String
				m.Author = &name
			}
			index[m.ID] = len(messages)
			messages = append(messages, m)
			authors = append(authors, authorRow{id: authorID, email: email.String})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}

	if len(messages) > 0 {
		ids := make([]any, len(messages))
		for i, m := range messages {
			ids[i] = m.ID
		}
		if err := h.each(ctx, `SELECT ticket_message_id, uuid, filename, filesize, mime_type FROM ticket_message_attachments WHERE ticket_message_id IN (`+placeholders(len(ids))+`) ORDER BY id`, ids, func(rows *sql.Rows) error {
			var messageID, size int64
			var uuid, filename, mime string
			if err := rows.Scan(&messageID, &uuid, &filename, &size, &mime); err != nil {
				return err
			}
			m := messages[index[messageID]]
			m.Attachments = append(m.Attachments, map[string]any{"id": uuid, "filename": filename, "size": size, "mime_type": mime, "image": strings.HasPrefix(mime, "image/")})
			return nil
		}); err != nil {
			h.fail(w, err)
			return
		}
	}
	avatars := map[int64]string{}
	for i, m := range messages {
		a := authors[i]
		if !a.id.Valid {
			continue
		}
		avatar, ok := avatars[a.id.Int64]
		if !ok {
			if avatar, err = h.accounts.Avatar(ctx, a.id.Int64, a.email); err != nil {
				h.fail(w, err)
				return
			}
			avatars[a.id.Int64] = avatar
		}
		m.AuthorAvatar = &avatar
	}
	if messages == nil {
		messages = []*ticketMessage{}
	}

	data := structMap(t)
	out := map[string]any{}
	for key, value := range data {
		out[key] = value
	}
	if len(messages) > 0 {
		latest := messages[0]
		for _, m := range messages[1:] {
			if m.CreatedAt != nil && (latest.CreatedAt == nil || *m.CreatedAt > *latest.CreatedAt) {
				latest = m
			}
		}
		out["last_reply"] = lastReply{Staff: latest.Staff, Author: latest.Author, At: latest.CreatedAt}
	}
	out["service"] = service
	out["can_update"] = can(ctx, "admin.tickets.update")
	out["can_delete"] = can(ctx, "admin.tickets.delete")
	out["messages"] = messages
	laravel.WriteJSON(w, status, map[string]any{"data": out})
}
