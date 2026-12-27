package mail

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

type InvoicePDF func(ctx context.Context, invoiceID, owner int64) ([]byte, string, error)

func (n *Notifier) WithInvoicePDF(f InvoicePDF) *Notifier {
	n.invoicePDF = f
	return n
}

func toAny(list []any) Collection {
	return Collection(list)
}

func stringData(data map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range data {
		out[k] = v
	}
	return out
}

func (n *Notifier) InvoiceNotification(ctx context.Context, r *http.Request, key string, invoiceID int64) error {
	loader := NewLoader(ctx, n.db, n.location)
	invoice := loader.Find("invoices", invoiceID)
	if invoice == nil {
		return loader.Err()
	}
	items := toAny(loader.Where("invoice_items", "invoice_id = ? ORDER BY id", invoiceID))
	hasSubscription := false
	for _, it := range items {
		row := it.(*Record)
		if row.Get("reference_type") != `App\Models\Service` {
			continue
		}
		if svc := loader.Find("services", row.Get("reference_id")); svc != nil {
			if sub := svc.Get("subscription_id"); sub != nil && sub != "" {
				hasSubscription = true
			}
		}
	}
	total, _ := invoice.Prop("formattedTotal")
	data := map[string]any{"invoice": invoice, "items": items, "total": total, "has_subscription": hasSubscription}
	opts := DefaultOptions()
	owner := invoice.ID()
	userID := int64Of(invoice.Get("user_id"))
	if n.invoicePDF != nil {
		pdf, _, err := n.invoicePDF(ctx, owner, userID)
		if err != nil {
			return err
		}
		opts.Attachments = []Attachment{{Name: "invoice.pdf", ContentType: "application/pdf", Data: pdf}}
	}
	if err := loader.Err(); err != nil {
		return err
	}
	_, err := n.Send(ctx, r, key, userID, data, opts)
	return err
}

func (n *Notifier) OrderCreated(ctx context.Context, r *http.Request, orderID int64) error {
	loader := NewLoader(ctx, n.db, n.location)
	order := loader.Find("orders", orderID)
	if order == nil {
		return loader.Err()
	}
	services, _ := order.Prop("services")
	total, _ := order.Prop("formattedTotal")
	data := map[string]any{"order": order, "items": services, "total": total}
	if err := loader.Err(); err != nil {
		return err
	}
	_, err := n.Send(ctx, r, "new_order_created", int64Of(order.Get("user_id")), data, DefaultOptions())
	return err
}

func (n *Notifier) ServerNotice(ctx context.Context, r *http.Request, key string, serviceID int64, extra map[string]string) error {
	loader := NewLoader(ctx, n.db, n.location)
	service := loader.Find("services", serviceID)
	if service == nil {
		return loader.Err()
	}
	data := stringData(extra)
	data["service"] = service
	_, err := n.Send(ctx, r, key, int64Of(service.Get("user_id")), data, DefaultOptions())
	return err
}

func (n *Notifier) TicketMessage(ctx context.Context, r *http.Request, recipient, messageID int64) error {
	loader := NewLoader(ctx, n.db, n.location)
	message := loader.Find("ticket_messages", messageID)
	if message == nil {
		return loader.Err()
	}
	_, err := n.Send(ctx, r, "new_ticket_message", recipient, map[string]any{"ticketMessage": message}, DefaultOptions())
	return err
}

func (n *Notifier) StaffTicketMessage(ctx context.Context, r *http.Request, messageID int64) error {
	loader := NewLoader(ctx, n.db, n.location)
	message := loader.Find("ticket_messages", messageID)
	if message == nil {
		return loader.Err()
	}
	ticketID := int64Of(message.Get("ticket_id"))
	author := int64Of(message.Get("user_id"))
	var assigned sql.NullInt64
	var count int64
	if err := n.db.QueryRowContext(ctx, "SELECT assigned_to, (SELECT COUNT(*) FROM ticket_messages WHERE ticket_id = t.id) FROM tickets t WHERE t.id = ?", ticketID).Scan(&assigned, &count); err != nil {
		return err
	}
	staff, err := n.ticketStaff(ctx)
	if err != nil {
		return err
	}
	var recipients []int64
	if assigned.Valid && staff[assigned.Int64] {
		recipients = []int64{assigned.Int64}
	} else {
		rows, err := n.db.QueryContext(ctx, "SELECT id FROM users WHERE role_id IS NOT NULL ORDER BY id")
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			if staff[id] {
				recipients = append(recipients, id)
			}
		}
		rows.Close()
	}
	url := strings.TrimRight(n.panelURL, "/") + "/admin/tickets/" + strconv.FormatInt(ticketID, 10)
	var link any = url
	if n.panelURL == "" {
		link = nil
	}
	data := map[string]any{"ticketMessage": message, "is_new": count <= 1, "url": link}
	for _, id := range recipients {
		if id == author {
			continue
		}
		if _, err := n.Send(ctx, r, "staff_ticket_message", id, data, DefaultOptions()); err != nil {
			return err
		}
	}
	return nil
}

func (n *Notifier) ticketStaff(ctx context.Context) (map[int64]bool, error) {
	rows, err := n.db.QueryContext(ctx, "SELECT u.id, r.permissions FROM users u JOIN roles r ON r.id = u.role_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var raw sql.NullString
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var perms []string
		json.Unmarshal([]byte(raw.String), &perms)
		for _, p := range perms {
			if p == "*" || p == "admin.tickets.viewAny" {
				out[id] = true
			}
		}
	}
	return out, rows.Err()
}

func (n *Notifier) UserNotice(ctx context.Context, r *http.Request, key string, userID int64, extra map[string]string) error {
	loader := NewLoader(ctx, n.db, n.location)
	user := loader.Find("users", userID)
	if user == nil {
		return loader.Err()
	}
	data := stringData(extra)
	data["user"] = user
	_, err := n.Send(ctx, r, key, userID, data, DefaultOptions())
	return err
}

func (n *Notifier) LoginDetected(ctx context.Context, r *http.Request, userID int64, extra map[string]string) error {
	_, err := n.Send(ctx, r, "new_login_detected", userID, stringData(extra), DefaultOptions())
	return err
}

func (n *Notifier) CancellationReceived(ctx context.Context, r *http.Request, cancellationID int64) error {
	loader := NewLoader(ctx, n.db, n.location)
	cancellation := loader.Find("service_cancellations", cancellationID)
	if cancellation == nil {
		return loader.Err()
	}
	service := loader.Find("services", cancellation.Get("service_id"))
	if service == nil {
		return loader.Err()
	}
	data := map[string]any{"cancellation": cancellation, "service": service}
	_, err := n.Send(ctx, r, "service_cancellation_received", int64Of(service.Get("user_id")), data, DefaultOptions())
	return err
}

func int64Of(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case float64:
		return int64(t)
	case string:
		n, _ := strconv.ParseInt(t, 10, 64)
		return n
	}
	return 0
}
