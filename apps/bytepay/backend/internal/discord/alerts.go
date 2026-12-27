package discord

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/money"
)

const alertExtension = "DiscordNotifications"

const maxEmbedFields = 25

var safeColumn = regexp.MustCompile(`^[a-z0-9_]+$`)

var alertHTTP = &http.Client{Timeout: 10 * time.Second}

type alertModel struct {
	table, label, path string
}

var alertModels = map[string]alertModel{
	"Order":   {"orders", "Order", "orders"},
	"Invoice": {"invoices", "Invoice", "invoices"},
	"Ticket":  {"tickets", "Ticket", "tickets"},
	"Service": {"services", "Service", "services"},
	"User":    {"users", "User", "users"},
}

func (b *Bot) Alert(ctx context.Context, name string, id int64, old map[string]any) {
	ctx = context.WithoutCancel(ctx)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				b.log.Error("discord alert panicked", "event", name, "panic", p)
			}
		}()
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if err := b.sendAlert(ctx, name, id, old); err != nil {
			b.log.Warn("discord alert failed", "event", name, "id", id, "error", err)
		}
	}()
}

func alertEvents(v any) []string {
	var list []any
	switch t := v.(type) {
	case []any:
		list = t
	case string:
		if err := json.Unmarshal([]byte(t), &list); err != nil {
			return nil
		}
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func pingContent(kind, id string) string {
	if kind == "none" || id == "" {
		return " "
	}
	if kind == "user" {
		return "<@" + id + ">"
	}
	return "<@&" + id + ">"
}

func (b *Bot) sendAlert(ctx context.Context, name string, id int64, old map[string]any) error {
	enabled, err := b.settings.ExtensionEnabled(ctx, alertExtension)
	if err != nil || !enabled {
		return err
	}
	cfg, err := b.settings.ExtensionSettings(ctx, alertExtension)
	if err != nil {
		return err
	}
	webhook := text(cfg["webhook_url"])
	if webhook == "" || !slices.Contains(alertEvents(cfg["events"]), name) {
		return nil
	}
	fields, err := b.alertFields(ctx, name, id, old)
	if err != nil {
		return err
	}
	if len(fields) > maxEmbedFields {
		fields = fields[:maxEmbedFields]
	}
	raw, err := json.Marshal(map[string]any{
		"content": pingContent(text(cfg["ping_type"]), text(cfg["ping_id"])),
		"embeds": []any{map[string]any{
			"title":       name,
			"description": "A new event has occurred: " + name,
			"fields":      fields,
			"color":       0x00FF00,
			"footer":      map[string]any{"text": b.appName + " Notifications"},
			"timestamp":   time.Now().In(b.location).Format(time.RFC3339),
		}},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("invalid webhook url")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := alertHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("webhook request failed")
	}
	defer resp.Body.Close()
	if !ok(resp.StatusCode) {
		return fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}
	return nil
}

func (b *Bot) alertFields(ctx context.Context, name string, id int64, old map[string]any) ([]any, error) {
	switch name {
	case "User Created":
		return b.userCreatedFields(ctx, id)
	case "Order Created":
		return b.orderCreatedFields(ctx, id)
	case "Invoice Created":
		return b.invoiceCreatedFields(ctx, id)
	case "Service Created":
		return b.serviceCreatedFields(ctx, id)
	case "Invoice Paid":
		return []any{field("Id", b.adminLink("Invoice", id), true)}, nil
	case "Ticket Created":
		var owner sql.NullInt64
		if err := b.db.QueryRowContext(ctx, "SELECT user_id FROM tickets WHERE id = ?", id).Scan(&owner); err != nil {
			return nil, err
		}
		return []any{field("Id", b.adminLink("Ticket", id), true), field("User id", b.userLink(ctx, owner), true)}, nil
	case "Ticket Replied":
		var ticket int64
		var message sql.NullString
		if err := b.db.QueryRowContext(ctx, "SELECT ticket_id, message FROM ticket_messages WHERE id = ?", id).Scan(&ticket, &message); err != nil {
			return nil, err
		}
		return []any{field("Ticket id", b.adminLink("Ticket", ticket), true), field("Message", clip(message.String), true)}, nil
	}
	if model, found := strings.CutSuffix(name, " Updated"); found {
		if _, known := alertModels[model]; known {
			return b.updatedFields(ctx, model, id, old)
		}
	}
	return nil, fmt.Errorf("unknown alert %q", name)
}

func clip(s string) string {
	if s == "" {
		return "-"
	}
	if utf8.RuneCountInString(s) <= 1024 {
		return s
	}
	return string([]rune(s)[:1021]) + "..."
}

func valueText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "1"
		}
		return ""
	}
	return fmt.Sprint(v)
}

func columnLabel(column string) string {
	return ucfirst(strings.ReplaceAll(column, "_", " "))
}

func changeField(column string, old any, current sql.NullString) (map[string]any, bool) {
	switch column {
	case "created_at", "updated_at", "remember_token":
		return nil, false
	case "password", "tfa_secret":
		return field(columnLabel(column), "********", true), true
	}
	value := "null"
	if current.Valid {
		value = current.String
	}
	return field(columnLabel(column), clip(valueText(old)+" -> "+value), true), true
}

func (b *Bot) updatedFields(ctx context.Context, model string, id int64, old map[string]any) ([]any, error) {
	m := alertModels[model]
	first := b.adminLink(model, id)
	if model == "User" {
		first = b.userName(ctx, id)
	}
	fields := []any{field("ID", first, true)}
	columns := make([]string, 0, len(old))
	for column := range old {
		if safeColumn.MatchString(column) {
			columns = append(columns, column)
		}
	}
	if len(columns) == 0 {
		return fields, nil
	}
	slices.Sort(columns)
	values := make([]sql.NullString, len(columns))
	targets := make([]any, len(columns))
	for i := range values {
		targets[i] = &values[i]
	}
	query := "SELECT `" + strings.Join(columns, "`, `") + "` FROM `" + m.table + "` WHERE id = ?"
	if err := b.db.QueryRowContext(ctx, query, id).Scan(targets...); err != nil {
		return nil, err
	}
	for i, column := range columns {
		if f, keep := changeField(column, old[column], values[i]); keep {
			fields = append(fields, f)
		}
	}
	return fields, nil
}

func (b *Bot) adminBase() string {
	if b.panelURL != "" {
		return b.panelURL
	}
	return b.appURL
}

func (b *Bot) adminLink(model string, id int64) string {
	m := alertModels[model]
	n := strconv.FormatInt(id, 10)
	return "[" + m.label + " #" + n + "](" + b.adminBase() + "/admin/" + m.path + "/" + n + ")"
}

func (b *Bot) userName(ctx context.Context, id int64) string {
	var first, last sql.NullString
	if err := b.db.QueryRowContext(ctx, "SELECT first_name, last_name FROM users WHERE id = ?", id).Scan(&first, &last); err != nil {
		return "Unknown"
	}
	return first.String + " " + last.String
}

func (b *Bot) userLink(ctx context.Context, owner sql.NullInt64) string {
	if !owner.Valid {
		return "Unknown"
	}
	return "[User " + b.userName(ctx, owner.Int64) + "](" + b.adminBase() + "/admin/users/" + strconv.FormatInt(owner.Int64, 10) + ")"
}

func (b *Bot) price(ctx context.Context, amount float64, currency string) string {
	currencies, err := money.LoadCurrencies(ctx, b.db, []string{currency})
	if err != nil {
		return money.NumberFormat(amount, 2, ".", ",") + " " + strings.ToUpper(currency)
	}
	return money.Make(amount, currencies[currency]).Formatted
}

func (b *Bot) userCreatedFields(ctx context.Context, id int64) ([]any, error) {
	var email string
	if err := b.db.QueryRowContext(ctx, "SELECT email FROM users WHERE id = ?", id).Scan(&email); err != nil {
		return nil, err
	}
	fields := []any{
		field("ID", strconv.FormatInt(id, 10), true),
		field("Name", b.userName(ctx, id), true),
		field("Email", email, true),
	}
	rows, err := b.db.QueryContext(ctx, "SELECT `key`, value FROM properties WHERE model_type = 'App\\\\Models\\\\User' AND model_id = ? ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var value sql.NullString
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		fields = append(fields, field(columnLabel(key), clip(value.String), true))
	}
	return fields, rows.Err()
}

func (b *Bot) orderCreatedFields(ctx context.Context, id int64) ([]any, error) {
	var owner sql.NullInt64
	var currency string
	if err := b.db.QueryRowContext(ctx, "SELECT user_id, currency_code FROM orders WHERE id = ?", id).Scan(&owner, &currency); err != nil {
		return nil, err
	}
	rows, err := b.db.QueryContext(ctx, `SELECT s.id, p.name, s.price * s.quantity, s.currency_code FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.order_id = ? ORDER BY s.id`, id)
	if err != nil {
		return nil, err
	}
	type line struct {
		id       int64
		product  sql.NullString
		amount   float64
		currency string
	}
	var lines []line
	var total float64
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.id, &l.product, &l.amount, &l.currency); err != nil {
			rows.Close()
			return nil, err
		}
		total += l.amount
		lines = append(lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	fields := []any{
		field("ID", b.adminLink("Order", id), true),
		field("User", b.userLink(ctx, owner), true),
		field("Total", b.price(ctx, total, currency), true),
	}
	for _, l := range lines {
		name := l.product.String
		if name == "" {
			name = "Unknown Product"
		}
		fields = append(fields, field(name, b.adminLink("Service", l.id)+" ("+b.price(ctx, l.amount, l.currency)+")", true))
	}
	return fields, nil
}

func (b *Bot) invoiceCreatedFields(ctx context.Context, id int64) ([]any, error) {
	var owner sql.NullInt64
	var currency string
	if err := b.db.QueryRowContext(ctx, "SELECT user_id, currency_code FROM invoices WHERE id = ?", id).Scan(&owner, &currency); err != nil {
		return nil, err
	}
	fields := []any{
		field("ID", b.adminLink("Invoice", id), true),
		field("User", b.userLink(ctx, owner), true),
		field("Total", b.price(ctx, b.invoiceTotal(ctx, id), currency), true),
	}
	rows, err := b.db.QueryContext(ctx, "SELECT description, quantity, price FROM invoice_items WHERE invoice_id = ? ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	type item struct {
		description sql.NullString
		quantity    float64
		price       float64
	}
	var items []item
	for rows.Next() {
		var i item
		if err := rows.Scan(&i.description, &i.quantity, &i.price); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, i)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, i := range items {
		name := i.description.String
		if name == "" {
			name = "Item"
		}
		quantity := strconv.FormatFloat(i.quantity, 'f', -1, 64)
		fields = append(fields, field(limit(name, 250), quantity+" x "+b.price(ctx, i.price, currency), true))
	}
	return fields, nil
}

func (b *Bot) serviceCreatedFields(ctx context.Context, id int64) ([]any, error) {
	var owner sql.NullInt64
	var product sql.NullString
	var amount float64
	var currency string
	err := b.db.QueryRowContext(ctx, `SELECT s.user_id, p.name, s.price * s.quantity, s.currency_code FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.id = ?`, id).Scan(&owner, &product, &amount, &currency)
	if err != nil {
		return nil, err
	}
	name := product.String
	if name == "" {
		name = "Unknown Product"
	}
	return []any{
		field("ID", b.adminLink("Service", id), true),
		field("User", b.userLink(ctx, owner), true),
		field("Product", name, true),
		field("Price", b.price(ctx, amount, currency), true),
	}, nil
}
