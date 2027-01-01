package discord

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

const notLinked = "Your Discord account is not linked. Use `/link` to connect your BytePay account."

var configurableCommands = []string{"link", "unlink", "balance", "profile", "services", "invoices", "tickets", "createticket", "staffhelp", "credit", "seeservices", "seeinvoices", "seetickets"}

func (b *Bot) WithEvents(events *bridge.Client) *Bot {
	b.events = events
	return b
}

type interaction struct {
	b    *Bot
	ctx  context.Context
	r    *http.Request
	data map[string]any
	cfg  map[string]any
}

func get(v any, path ...string) any {
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "1"
		}
	}
	return ""
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func options(v any) map[string]any {
	out := map[string]any{}
	for _, item := range list(v) {
		if name := str(get(item, "name")); name != "" {
			out[name] = item
		}
	}
	return out
}

func optionValue(opts map[string]any, name string) any {
	return get(opts[name], "value")
}

func (b *Bot) publicKey(ctx context.Context) string {
	if b.cache != nil {
		if v, ok, _ := b.cache.Get(ctx, "discord_public_key"); ok {
			if s := text(v); s != "" {
				return s
			}
		}
	}
	cfg, err := b.settings.ExtensionSettings(ctx, "Discord")
	if err != nil {
		return ""
	}
	key := text(cfg["public_key"])
	if key != "" && b.cache != nil {
		b.cache.Put(ctx, "discord_public_key", key, 10*time.Minute)
	}
	return key
}

func jsonReply(w http.ResponseWriter, body any) {
	laravel.WriteJSON(w, http.StatusOK, body)
}

func (b *Bot) Interactions(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	ctx := r.Context()
	key := b.publicKey(ctx)
	if key == "" {
		b.log.Error("discord interaction rejected", "reason", "public key not configured")
		laravel.WriteError(w, http.StatusInternalServerError, "Discord public key not configured.", "")
		return
	}
	signature, timestamp := r.Header.Get("X-Signature-Ed25519"), r.Header.Get("X-Signature-Timestamp")
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if signature == "" || timestamp == "" {
		b.log.Warn("discord interaction rejected", "reason", "missing signature headers")
		laravel.WriteError(w, http.StatusUnauthorized, "Missing Discord signature headers.", "")
		return
	}
	sig, err1 := hex.DecodeString(signature)
	pub, err2 := hex.DecodeString(key)
	if err1 != nil || err2 != nil || len(pub) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		b.log.Warn("discord interaction rejected", "reason", "malformed signature or public key")
		laravel.WriteError(w, http.StatusUnauthorized, "Invalid signature format.", "")
		return
	}
	if !ed25519.Verify(pub, append([]byte(timestamp), body...), sig) {
		b.log.Warn("discord interaction rejected", "reason", "signature does not match public key")
		laravel.WriteError(w, http.StatusUnauthorized, "Invalid request signature.", "")
		return
	}
	var data map[string]any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&data); err != nil {
		laravel.WriteError(w, http.StatusBadRequest, "Invalid interaction.", "")
		return
	}
	cfg, _ := b.settings.ExtensionSettings(ctx, "Discord")
	if cfg == nil {
		cfg = map[string]any{}
	}
	x := &interaction{b: b, ctx: ctx, r: r, data: data, cfg: cfg}
	var out any
	switch str(data["type"]) {
	case "1":
		out = map[string]any{"type": 1}
	case "2":
		out = x.command()
	case "3":
		out = x.component()
	case "5":
		out = x.modal()
	default:
		out = map[string]any{"type": 1}
	}
	jsonReply(w, out)
	action := str(get(data, "data", "name"))
	if action == "" {
		action = str(get(data, "data", "custom_id"))
	}
	b.log.Info("discord interaction", "type", str(data["type"]), "action", action, "ms", time.Since(started).Milliseconds())
}

func (x *interaction) config(key string) string { return text(x.cfg[key]) }

func (x *interaction) discordUser() string {
	if id := str(get(x.data, "member", "user", "id")); id != "" {
		return id
	}
	return str(get(x.data, "user", "id"))
}

type account struct {
	id                 int64
	first, last, email string
	discordUsername    string
}

func (a *account) name() string {
	n := a.first + " " + a.last
	if n == "" {
		return a.email
	}
	return n
}

func (x *interaction) userByDiscord(discordID string) *account {
	var a account
	var first, last, username sql.NullString
	err := x.b.db.QueryRowContext(x.ctx, `SELECT u.id, u.first_name, u.last_name, u.email, d.discord_username FROM ext_discord_users d JOIN users u ON u.id = d.user_id WHERE d.discord_id = ? ORDER BY d.id LIMIT 1`, discordID).
		Scan(&a.id, &first, &last, &a.email, &username)
	if err != nil {
		return nil
	}
	a.first, a.last, a.discordUsername = first.String, last.String, username.String
	return &a
}

func (x *interaction) linkedUser() *account { return x.userByDiscord(x.discordUser()) }

func (x *interaction) hasRole(key string) bool {
	raw := x.config(key)
	if raw == "" {
		return false
	}
	member := list(get(x.data, "member", "roles"))
	for _, role := range strings.Split(raw, ",") {
		role = strings.TrimSpace(role)
		for _, m := range member {
			if str(m) == role {
				return true
			}
		}
	}
	return false
}

func (x *interaction) isAdmin() bool     { return x.hasRole("admin_role_id") }
func (x *interaction) isSupporter() bool { return x.isAdmin() || x.hasRole("supporter_role_id") }

func (x *interaction) disabledCommands() []string {
	var out []string
	for _, c := range strings.Split(x.config("disabled_commands"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

func reply(content string) map[string]any {
	return map[string]any{"type": 4, "data": map[string]any{"content": content, "flags": 64}}
}

func replyEmbed(embed map[string]any, components ...any) map[string]any {
	data := map[string]any{"embeds": []any{embed}, "flags": 64}
	if len(components) > 0 {
		data["components"] = components
	}
	return map[string]any{"type": 4, "data": data}
}

func updateEmbed(embed map[string]any, components []any) map[string]any {
	if components == nil {
		components = []any{}
	}
	return map[string]any{"type": 7, "data": map[string]any{"embeds": []any{embed}, "components": components}}
}

func field(name, value string, inline bool) map[string]any {
	return map[string]any{"name": name, "value": value, "inline": inline}
}

func (x *interaction) footer(suffix string) map[string]any {
	return map[string]any{"text": x.b.appName + suffix}
}

func (x *interaction) panelLink(path string) string {
	if x.b.panelURL != "" {
		return x.b.panelURL + path
	}
	return x.b.appURL + path
}

func numberFormat(f float64) string { return money.NumberFormat(f, 2, ".", ",") }

func today(loc *time.Location) string { return time.Now().In(loc).Format("2006-01-02") }

func (x *interaction) command() any {
	name := str(get(x.data, "data", "name"))
	if name != "help" && name != "config" && slices.Contains(x.disabledCommands(), name) {
		return reply("❌ This command is currently disabled.")
	}
	switch name {
	case "help":
		return x.help()
	case "staffhelp":
		return x.staffHelp()
	case "link":
		return x.link()
	case "unlink":
		return x.unlink()
	case "balance":
		return x.balance()
	case "profile":
		return x.profile()
	case "services":
		return x.services(0, false)
	case "invoices":
		return x.invoices()
	case "tickets":
		return x.tickets()
	case "createticket":
		return x.createTicket()
	case "credit":
		return x.credit()
	case "seeservices":
		return x.seeServices()
	case "seeinvoices":
		return x.seeInvoices()
	case "seetickets":
		return x.seeTickets()
	case "config":
		return x.configCommand()
	case "eventcreate":
		return x.eventCreate()
	}
	return reply("Unknown command.")
}

func (x *interaction) component() any {
	id := str(get(x.data, "data", "custom_id"))
	if rest, ok := strings.CutPrefix(id, "services_page_"); ok {
		page, _ := strconv.Atoi(rest)
		return x.services(page, true)
	}
	if strings.HasPrefix(id, "set_") || strings.HasPrefix(id, "add_") || strings.HasPrefix(id, "remove_") || slices.Contains([]string{"load_template", "save_template", "delete_template", "post_embed", "send_event"}, id) {
		return x.eventComponent()
	}
	return map[string]any{"type": 1}
}

func (x *interaction) modal() any {
	id := str(get(x.data, "data", "custom_id"))
	if strings.HasPrefix(id, "modal_set_") || strings.HasPrefix(id, "modal_add_") || slices.Contains([]string{"modal_save_template", "modal_delete_template", "modal_remove_field", "modal_remove_link"}, id) {
		if strings.HasPrefix(id, "modal_remove_") {
			return x.modalRemove()
		}
		return x.modalSubmit()
	}
	return reply("❌ Unknown modal interaction.")
}

func (x *interaction) help() any {
	return replyEmbed(map[string]any{
		"title": "📖 Available Commands", "description": "Here is a list of all commands you can use:", "color": 0x5865F2,
		"fields": []any{
			field("🔗 `/link`", "Link your BytePay account to your Discord account.", false),
			field("🔓 `/unlink`", "Unlink your BytePay account from Discord.", false),
			field("👤 `/profile`", "View your account summary: credits, services, tickets, and invoices.", false),
			field("💰 `/balance`", "View your current credit balance.", false),
			field("🖥️ `/services [page]`", "View your BytePay services. Use the optional `page` number to browse through multiple pages.", false),
			field("📄 `/invoices`", "View your pending invoices.", false),
			field("🎫 `/tickets`", "View your open support tickets.", false),
			field("🎫 `/createticket <subject> <message> [priority]`", "Create a support ticket directly from Discord.", false),
			field("🔔 Automatic DM Notifications", strings.Join([]string{"• New invoice created", "• Invoice paid", "• Credits added to your account", "• Staff reply on your ticket", "• Ticket closed", "• Service suspended", "• Service expiring within 3 days"}, "\n"), false),
		},
		"footer": x.footer(" · Use /link to get started"),
	})
}

func (x *interaction) staffHelp() any {
	if !x.isSupporter() {
		return reply("❌ You do not have permission to use this command.")
	}
	fields := []any{field("🎧 Supporter Commands", strings.Join([]string{
		"`/seeservices @user` — View services of a linked user",
		"`/seeinvoices @user` — View invoices of a linked user",
		"`/seetickets @user` — View tickets of a linked user",
	}, "\n"), false)}
	if x.isAdmin() {
		fields = append(fields, field("🛡️ Admin Commands", strings.Join([]string{
			"`/credit add @user <amount>` — Add credits to a user",
			"`/credit remove @user <amount>` — Remove credits from a user",
		}, "\n"), false))
	}
	return replyEmbed(map[string]any{"title": "🛡️ Staff Commands", "description": "Commands available to staff members:", "color": 0xEB459E, "fields": fields, "footer": x.footer(" · Staff only")})
}

func (x *interaction) link() any {
	discordID := x.discordUser()
	var exists bool
	x.b.db.QueryRowContext(x.ctx, "SELECT EXISTS (SELECT 1 FROM ext_discord_users WHERE discord_id = ?)", discordID).Scan(&exists)
	if exists {
		return reply("Your account is already linked. Use `/unlink` first if you want to re-link.")
	}
	token := randomToken(32)
	if x.b.cache != nil {
		x.b.cache.Put(x.ctx, "discord_link:"+token, discordID, 10*time.Minute)
	}
	link := x.b.appURL + "/discord/oauth/redirect?state=" + token
	if x.b.panelURL != "" {
		link = x.b.panelURL + "/account/discord?state=" + token
	}
	return reply("Click the link below to connect your BytePay account:\n🔗 " + link + "\n\n*This link expires in 10 minutes.*")
}

func (x *interaction) removeLinkedRole(discordID string) {
	guild, role, token := x.config("guild_id"), x.config("linked_role_id"), x.config("bot_token")
	if guild != "" && role != "" && token != "" {
		NewAPI(token, x.config("application_id"), x.config("client_secret")).RemoveRole(x.ctx, guild, discordID, role)
	}
}

func (x *interaction) unlink() any {
	discordID := x.discordUser()
	res, err := x.b.db.ExecContext(x.ctx, "DELETE FROM ext_discord_users WHERE discord_id = ? ORDER BY id LIMIT 1", discordID)
	if err != nil {
		return reply("Your Discord account is not linked to any BytePay account.")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return reply("Your Discord account is not linked to any BytePay account.")
	}
	x.removeLinkedRole(discordID)
	return reply("Your account has been successfully unlinked.")
}

func (x *interaction) balance() any {
	user := x.linkedUser()
	if user == nil {
		return reply(notLinked)
	}
	rows, err := x.b.db.QueryContext(x.ctx, "SELECT currency_code, SUM(amount) FROM credits WHERE user_id = ? GROUP BY currency_code", user.id)
	if err != nil {
		return reply("❌ Something went wrong.")
	}
	defer rows.Close()
	var fields []any
	for rows.Next() {
		var code string
		var total float64
		rows.Scan(&code, &total)
		fields = append(fields, field(strings.ToUpper(code), numberFormat(total), true))
	}
	if len(fields) == 0 {
		return replyEmbed(map[string]any{"title": "💰 Credit Balance", "description": "You have no credits on your account.", "color": 0x57F287, "footer": x.footer("")})
	}
	return replyEmbed(map[string]any{"title": "💰 Credit Balance", "color": 0x57F287, "fields": fields, "footer": x.footer("")})
}

func (x *interaction) count(query string, args ...any) int64 {
	var n int64
	x.b.db.QueryRowContext(x.ctx, query, args...).Scan(&n)
	return n
}

func (x *interaction) profile() any {
	user := x.linkedUser()
	if user == nil {
		return reply(notLinked)
	}
	active := x.count("SELECT COUNT(*) FROM services WHERE user_id = ? AND status = 'active'", user.id)
	tickets := x.count("SELECT COUNT(*) FROM tickets WHERE user_id = ? AND status IN ('open', 'replied')", user.id)
	invoices := x.count("SELECT COUNT(*) FROM invoices WHERE user_id = ? AND status = 'pending'", user.id)
	currency := x.config("currency_code")
	if currency == "" {
		currency = "USD"
	}
	var credits float64
	x.b.db.QueryRowContext(x.ctx, "SELECT COALESCE(SUM(amount), 0) FROM credits WHERE user_id = ? AND currency_code = ?", user.id, currency).Scan(&credits)
	at := strings.Index(user.email, "@")
	masked := user.email
	if at >= 0 {
		masked = user.email[:min(2, at)] + strings.Repeat("*", max(0, at-2)) + user.email[at:]
	}
	return replyEmbed(map[string]any{"title": "👤 Your Profile", "color": 0x5865F2, "fields": []any{
		field("📧 Email", masked, true),
		field("🎮 Discord", user.discordUsername, true),
		field("💰 Credits", numberFormat(credits)+" "+strings.ToUpper(currency), true),
		field("🖥️ Active Services", strconv.FormatInt(active, 10), true),
		field("🎫 Open Tickets", strconv.FormatInt(tickets, 10), true),
		field("📄 Pending Invoices", strconv.FormatInt(invoices, 10), true),
	}, "footer": x.footer(" · Account #" + strconv.FormatInt(user.id, 10))})
}

func (x *interaction) auditRow(tx *sql.Tx, e audit.Entry) error {
	query, args := audit.Row(x.r, x.b.settings.Strings(x.ctx, "trusted_proxies"), x.b.location, e)
	_, err := tx.ExecContext(x.ctx, query, args...)
	return err
}

func (x *interaction) fire(events ...bridge.Event) {
	if x.b.events == nil {
		return
	}
	url, ip, agent, method := audit.Origin(x.r, x.b.settings.Strings(x.ctx, "trusted_proxies"))
	ctx := context.WithoutCancel(x.ctx)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				x.b.log.Error("discord interaction events panicked", "panic", p)
			}
		}()
		x.b.events.Fire(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}, events...)
	}()
}

func (x *interaction) createTicket() any {
	user := x.linkedUser()
	if user == nil {
		return reply(notLinked)
	}
	opts := options(get(x.data, "data", "options"))
	subject, message := str(optionValue(opts, "subject")), str(optionValue(opts, "message"))
	priority := str(optionValue(opts, "priority"))
	if priority == "" {
		priority = "medium"
	}
	if subject == "" || message == "" {
		return reply("❌ Subject and message are required.")
	}
	now := time.Now().In(x.b.location).Truncate(time.Second)
	tx, err := x.b.db.BeginTx(x.ctx, nil)
	if err != nil {
		return reply("❌ Something went wrong.")
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(x.ctx, "INSERT INTO tickets (subject, status, priority, department, user_id, updated_at, created_at) VALUES (?, 'open', ?, 'Support', ?, ?, ?)", subject, priority, user.id, now, now)
	if err != nil {
		return reply("❌ Something went wrong.")
	}
	ticket, _ := res.LastInsertId()
	if err := x.auditRow(tx, audit.Entry{Event: "created", AuditableType: `App\Models\Ticket`, AuditableID: ticket, New: phpstr.OrderedObject{
		{Key: "subject", Value: subject}, {Key: "status", Value: "open"}, {Key: "priority", Value: priority}, {Key: "department", Value: "Support"}, {Key: "user_id", Value: user.id}, {Key: "id", Value: ticket},
	}}); err != nil {
		return reply("❌ Something went wrong.")
	}
	res, err = tx.ExecContext(x.ctx, "INSERT INTO ticket_messages (ticket_id, user_id, message, updated_at, created_at) VALUES (?, ?, ?, ?, ?)", ticket, user.id, message, now, now)
	if err != nil {
		return reply("❌ Something went wrong.")
	}
	messageID, _ := res.LastInsertId()
	if err := x.auditRow(tx, audit.Entry{Event: "created", AuditableType: `App\Models\TicketMessage`, AuditableID: messageID, New: phpstr.OrderedObject{
		{Key: "ticket_id", Value: ticket}, {Key: "user_id", Value: user.id}, {Key: "message", Value: message}, {Key: "id", Value: messageID},
	}}); err != nil {
		return reply("❌ Something went wrong.")
	}
	if err := tx.Commit(); err != nil {
		return reply("❌ Something went wrong.")
	}
	x.fire(bridge.Event{Model: `App\Models\Ticket`, ID: ticket, Event: "created"}, bridge.Event{Model: `App\Models\TicketMessage`, ID: messageID, Event: "created"})
	return replyEmbed(map[string]any{"title": "✅ Ticket Created", "description": "[🔗 View Ticket](" + x.panelLink("/tickets/"+strconv.FormatInt(ticket, 10)) + ")", "color": 0x57F287,
		"fields": []any{
			field("🎫 Ticket ID", "#"+strconv.FormatInt(ticket, 10), true),
			field("📋 Subject", subject, true),
			field("⚡ Priority", ucfirst(priority), true),
		}, "footer": x.footer("")})
}

func formatStatus(s string) string {
	switch s {
	case "active":
		return "🟢 Active"
	case "suspended":
		return "🟡 Suspended"
	case "cancelled":
		return "🔴 Cancelled"
	case "pending":
		return "🔵 Pending"
	}
	return ucfirst(s)
}

func billingCycle(kind sql.NullString, period sql.NullInt64, unit sql.NullString) string {
	if !kind.Valid {
		return "Unknown"
	}
	switch kind.String {
	case "free":
		return "Free"
	case "one-time":
		return "One-time"
	}
	p := period.Int64
	switch unit.String {
	case "month":
		switch p {
		case 1:
			return "Monthly"
		case 3:
			return "Quarterly"
		case 6:
			return "Semi-annually"
		case 12:
			return "Annually"
		}
		return "Every " + strconv.FormatInt(p, 10) + " months"
	case "year":
		if p == 1 {
			return "Annually"
		}
		return "Every " + strconv.FormatInt(p, 10) + " years"
	}
	return ucfirst(unit.String) + "ly"
}

func (x *interaction) services(forcePage int, update bool) any {
	user := x.linkedUser()
	if user == nil {
		return reply(notLinked)
	}
	page := forcePage
	if page <= 0 {
		opts := options(get(x.data, "data", "options"))
		page, _ = strconv.Atoi(str(optionValue(opts, "page")))
		if page < 1 {
			page = 1
		}
	}
	rows, err := x.b.db.QueryContext(x.ctx, `SELECT s.id, p.name, s.status, s.price, s.quantity, s.currency_code, s.expires_at, pl.type, pl.billing_period, pl.billing_unit
		FROM services s LEFT JOIN products p ON p.id = s.product_id LEFT JOIN plans pl ON pl.id = s.plan_id
		WHERE s.user_id = ? AND s.status != 'cancelled' ORDER BY s.created_at DESC`, user.id)
	if err != nil {
		return reply("❌ Something went wrong.")
	}
	type svc struct {
		id         int64
		product    sql.NullString
		status     string
		price      float64
		quantity   sql.NullInt64
		currency   sql.NullString
		expires    sql.NullTime
		kind, unit sql.NullString
		period     sql.NullInt64
	}
	var all []svc
	for rows.Next() {
		var s svc
		rows.Scan(&s.id, &s.product, &s.status, &s.price, &s.quantity, &s.currency, &s.expires, &s.kind, &s.period, &s.unit)
		all = append(all, s)
	}
	rows.Close()
	if len(all) == 0 {
		return reply("You have no services.")
	}
	perPage := 6
	total := max(1, int(math.Ceil(float64(len(all))/float64(perPage))))
	page = min(max(1, page), total)
	var fields []any
	for _, s := range all[(page-1)*perPage : min(len(all), page*perPage)] {
		name := s.product.String
		if !s.product.Valid {
			name = "Unknown Product"
		}
		qty := float64(1)
		if s.quantity.Valid {
			qty = float64(s.quantity.Int64)
		}
		amount := s.price * qty
		lines := []string{"🔘 **Status:** " + formatStatus(s.status)}
		if amount <= 0 {
			lines = append(lines, "💸 **Price:** Free")
		} else {
			lines = append(lines, "💸 **Price:** "+numberFormat(amount)+" "+strings.ToUpper(s.currency.String)+" / "+billingCycle(s.kind, s.period, s.unit))
		}
		if s.expires.Valid {
			lines = append(lines, "📅 **Expires:** <t:"+strconv.FormatInt(s.expires.Time.Unix(), 10)+":D>")
		}
		lines = append(lines, "[🔗 View Service]("+x.panelLink("/services/"+strconv.FormatInt(s.id, 10))+")")
		fields = append(fields, field("`#"+strconv.FormatInt(s.id, 10)+"` "+name, strings.Join(lines, "\n"), false))
	}
	embed := map[string]any{"title": "🖥️ Your Services", "color": 0x5865F2, "fields": fields,
		"footer": map[string]any{"text": x.b.appName + " · Page " + strconv.Itoa(page) + " of " + strconv.Itoa(total)}}
	var buttons []any
	if page > 1 {
		buttons = append(buttons, map[string]any{"type": 2, "label": "← Previous", "style": 2, "custom_id": "services_page_" + strconv.Itoa(page-1)})
	}
	if page < total {
		buttons = append(buttons, map[string]any{"type": 2, "label": "Next →", "style": 1, "custom_id": "services_page_" + strconv.Itoa(page+1)})
	}
	var components []any
	if len(buttons) > 0 {
		components = []any{map[string]any{"type": 1, "components": buttons}}
	}
	if update {
		return updateEmbed(embed, components)
	}
	return replyEmbed(embed, components...)
}

func (x *interaction) formattedTotal(id int64, currency string) string {
	var total float64
	x.b.db.QueryRowContext(x.ctx, "SELECT COALESCE(SUM(price * quantity), 0) FROM invoice_items WHERE invoice_id = ?", id).Scan(&total)
	currencies, _ := money.LoadCurrencies(x.ctx, x.b.db, []string{currency})
	return money.Make(total, currencies[currency]).Formatted
}

type invoiceRow struct {
	id       int64
	number   sql.NullString
	status   string
	currency string
	due      sql.NullTime
}

func (x *interaction) invoiceRows(query string, args ...any) []invoiceRow {
	rows, err := x.b.db.QueryContext(x.ctx, query, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []invoiceRow
	for rows.Next() {
		var i invoiceRow
		rows.Scan(&i.id, &i.number, &i.status, &i.currency, &i.due)
		out = append(out, i)
	}
	return out
}

func (x *interaction) dueText(due sql.NullTime) string {
	if !due.Valid {
		return "N/A"
	}
	return due.Time.In(x.b.location).Format("2006-01-02")
}

func (x *interaction) invoices() any {
	user := x.linkedUser()
	if user == nil {
		return reply(notLinked)
	}
	list := x.invoiceRows("SELECT id, number, status, currency_code, due_at FROM invoices WHERE user_id = ? AND status = 'pending' ORDER BY created_at DESC LIMIT 10", user.id)
	if len(list) == 0 {
		return replyEmbed(map[string]any{"title": "✅ No Pending Invoices", "description": "You have no pending invoices. You're all caught up!", "color": 0x57F287})
	}
	var fields []any
	for _, inv := range list {
		fields = append(fields, field("Invoice #"+inv.number.String, "Amount: **"+x.formattedTotal(inv.id, inv.currency)+"**\nDue: "+x.dueText(inv.due)+"\n[Pay Now]("+x.panelLink("/invoices/"+strconv.FormatInt(inv.id, 10))+")", true))
	}
	return replyEmbed(map[string]any{"title": "📄 Pending Invoices", "color": 0xFEE75C, "fields": fields, "footer": x.footer(" · " + today(x.b.location))})
}

type ticketRow struct {
	id                   int64
	subject, status      string
	priority, department sql.NullString
	created, updated     sql.NullTime
}

func (x *interaction) ticketRows(query string, args ...any) []ticketRow {
	rows, err := x.b.db.QueryContext(x.ctx, query, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ticketRow
	for rows.Next() {
		var t ticketRow
		rows.Scan(&t.id, &t.subject, &t.status, &t.priority, &t.department, &t.created, &t.updated)
		out = append(out, t)
	}
	return out
}

func priorityText(p sql.NullString) string {
	if !p.Valid {
		return "Normal"
	}
	return ucfirst(p.String)
}

func (x *interaction) tickets() any {
	user := x.linkedUser()
	if user == nil {
		return reply(notLinked)
	}
	list := x.ticketRows("SELECT id, subject, status, priority, department, created_at, updated_at FROM tickets WHERE user_id = ? AND status IN ('open', 'replied') ORDER BY created_at DESC LIMIT 10", user.id)
	if len(list) == 0 {
		return replyEmbed(map[string]any{"title": "✅ No Open Tickets", "description": "You have no open support tickets.", "color": 0x57F287})
	}
	var fields []any
	for _, t := range list {
		lines := []string{"🔘 **Status:** " + ucfirst(t.status), "⚡ **Priority:** " + priorityText(t.priority)}
		if t.department.Valid && t.department.String != "" && t.department.String != "0" {
			lines = append(lines, "📂 **Department:** "+t.department.String)
		}
		lines = append(lines, "📅 **Created:** <t:"+strconv.FormatInt(t.created.Time.Unix(), 10)+":f>", "🔄 **Last Update:** <t:"+strconv.FormatInt(t.updated.Time.Unix(), 10)+":R>",
			"[🔗 View Ticket]("+x.panelLink("/tickets/"+strconv.FormatInt(t.id, 10))+")")
		fields = append(fields, field("🎫 #"+strconv.FormatInt(t.id, 10)+" — "+limit(t.subject, 40), strings.Join(lines, "\n"), false))
	}
	return replyEmbed(map[string]any{"title": "🎫 Open Support Tickets", "color": 0xEB459E, "fields": fields, "footer": x.footer(" · " + today(x.b.location))})
}

func (x *interaction) target() *account {
	opts := options(get(x.data, "data", "options"))
	id := str(optionValue(opts, "user"))
	if id == "" {
		return nil
	}
	return x.userByDiscord(id)
}

func (x *interaction) seeServices() any {
	if !x.isSupporter() {
		return reply("❌ You do not have permission to use this command.")
	}
	user := x.target()
	if user == nil {
		return reply("❌ That Discord user has not linked their BytePay account.")
	}
	rows, err := x.b.db.QueryContext(x.ctx, `SELECT s.id, p.name, s.status, s.expires_at FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.user_id = ? AND s.status = 'active' ORDER BY s.created_at DESC LIMIT 10`, user.id)
	if err != nil {
		return reply("❌ Something went wrong.")
	}
	var fields []any
	for rows.Next() {
		var id int64
		var product sql.NullString
		var status string
		var expires sql.NullTime
		rows.Scan(&id, &product, &status, &expires)
		name := product.String
		if !product.Valid {
			name = "Unknown Product"
		}
		value := "Status: **" + ucfirst(status) + "**"
		if expires.Valid {
			value += "\nExpires: " + expires.Time.In(x.b.location).Format("2006-01-02")
		}
		fields = append(fields, field("#"+strconv.FormatInt(id, 10)+" — "+name, value, true))
	}
	rows.Close()
	title := "🖥️ Services — " + user.name()
	if len(fields) == 0 {
		return replyEmbed(map[string]any{"title": title, "description": "This user has no active services.", "color": 0x57F287})
	}
	return replyEmbed(map[string]any{"title": title, "color": 0x5865F2, "fields": fields, "footer": map[string]any{"text": "BytePay User #" + strconv.FormatInt(user.id, 10) + " · " + today(x.b.location)}})
}

func (x *interaction) seeInvoices() any {
	if !x.isSupporter() {
		return reply("❌ You do not have permission to use this command.")
	}
	user := x.target()
	if user == nil {
		return reply("❌ That Discord user has not linked their BytePay account.")
	}
	list := x.invoiceRows("SELECT id, number, status, currency_code, due_at FROM invoices WHERE user_id = ? AND status IN ('pending', 'paid') ORDER BY created_at DESC LIMIT 10", user.id)
	title := "📄 Invoices — " + user.name()
	if len(list) == 0 {
		return replyEmbed(map[string]any{"title": title, "description": "This user has no invoices.", "color": 0x57F287})
	}
	var fields []any
	for _, inv := range list {
		fields = append(fields, field("Invoice #"+inv.number.String, "Status: **"+ucfirst(inv.status)+"**\nAmount: "+x.formattedTotal(inv.id, inv.currency)+"\nDue: "+x.dueText(inv.due), true))
	}
	return replyEmbed(map[string]any{"title": title, "color": 0xFEE75C, "fields": fields, "footer": map[string]any{"text": "BytePay User #" + strconv.FormatInt(user.id, 10) + " · " + today(x.b.location)}})
}

func (x *interaction) seeTickets() any {
	if !x.isSupporter() {
		return reply("❌ You do not have permission to use this command.")
	}
	user := x.target()
	if user == nil {
		return reply("❌ That Discord user has not linked their BytePay account.")
	}
	list := x.ticketRows("SELECT id, subject, status, priority, department, created_at, updated_at FROM tickets WHERE user_id = ? ORDER BY created_at DESC LIMIT 10", user.id)
	title := "🎫 Tickets — " + user.name()
	if len(list) == 0 {
		return replyEmbed(map[string]any{"title": title, "description": "This user has no support tickets.", "color": 0x57F287})
	}
	var fields []any
	for _, t := range list {
		fields = append(fields, field("#"+strconv.FormatInt(t.id, 10)+" — "+limit(t.subject, 35), "Status: **"+ucfirst(t.status)+"**\nPriority: "+priorityText(t.priority), true))
	}
	return replyEmbed(map[string]any{"title": title, "color": 0xEB459E, "fields": fields, "footer": map[string]any{"text": "BytePay User #" + strconv.FormatInt(user.id, 10) + " · " + today(x.b.location)}})
}

func phpFloatString(f float64) string { return phpstr.Float(f).JSON() }

func (x *interaction) credit() any {
	if !x.isAdmin() {
		return reply("❌ You do not have permission to use this command.")
	}
	sub := list(get(x.data, "data", "options"))
	if len(sub) == 0 {
		return reply("Invalid subcommand.")
	}
	opts := options(get(sub[0], "options"))
	target := str(optionValue(opts, "user"))
	amount, _ := strconv.ParseFloat(str(optionValue(opts, "amount")), 64)
	action := str(get(sub[0], "name"))
	if amount <= 0 {
		return reply("❌ Amount must be greater than 0.")
	}
	if target == "" {
		return reply("❌ Could not resolve target user.")
	}
	user := x.userByDiscord(target)
	if user == nil {
		return reply("❌ That Discord user has not linked their BytePay account.")
	}
	currency := x.config("currency_code")
	if currency == "" {
		currency = "USD"
	}
	value := amount
	if action != "add" {
		value = -amount
	}
	now := time.Now().In(x.b.location).Truncate(time.Second)
	tx, err := x.b.db.BeginTx(x.ctx, nil)
	if err != nil {
		return reply("❌ Something went wrong.")
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(x.ctx, "INSERT INTO credits (user_id, amount, currency_code, updated_at, created_at) VALUES (?, ?, ?, ?, ?)", user.id, value, currency, now, now)
	if err != nil {
		return reply("❌ Something went wrong.")
	}
	id, _ := res.LastInsertId()
	if err := x.auditRow(tx, audit.Entry{Event: "created", AuditableType: `App\Models\Credit`, AuditableID: id, New: phpstr.OrderedObject{
		{Key: "user_id", Value: user.id}, {Key: "amount", Value: phpstr.Float(value)}, {Key: "currency_code", Value: currency}, {Key: "id", Value: id},
	}}); err != nil || tx.Commit() != nil {
		return reply("❌ Something went wrong.")
	}
	x.fire(bridge.Event{Model: `App\Models\Credit`, ID: id, Event: "created"})
	if action == "add" {
		return reply("✅ Added **" + phpFloatString(amount) + " " + currency + "** credit to **" + user.name() + "**")
	}
	return reply("✅ Removed **" + phpFloatString(amount) + " " + currency + "** credit from **" + user.name() + "**")
}

func (x *interaction) configCommand() any {
	if !x.isAdmin() {
		return reply("❌ You do not have permission to use this command.")
	}
	sub := list(get(x.data, "data", "options"))
	if len(sub) == 0 {
		return reply("Invalid subcommand.")
	}
	switch str(get(sub[0], "name")) {
	case "list":
		disabled := x.disabledCommands()
		var fields []any
		for _, c := range configurableCommands {
			state := "🟢 Enabled"
			if slices.Contains(disabled, c) {
				state = "🔴 Disabled"
			}
			fields = append(fields, field("/"+c, state, true))
		}
		return replyEmbed(map[string]any{"title": "⚙️ Command Configuration", "color": 0x5865F2, "fields": fields, "footer": x.footer(" · Admin only")})
	case "enable", "disable":
		enable := str(get(sub[0], "name")) == "enable"
		opts := options(get(sub[0], "options"))
		command := str(optionValue(opts, "command"))
		if command == "" || !slices.Contains(configurableCommands, command) {
			return reply("❌ Invalid command name.")
		}
		disabled := x.disabledCommands()
		if enable {
			disabled = slices.DeleteFunc(disabled, func(c string) bool { return c == command })
		} else if !slices.Contains(disabled, command) {
			disabled = append(disabled, command)
		}
		if err := x.setConfig("disabled_commands", strings.Join(disabled, ",")); err != nil {
			return reply("❌ Something went wrong.")
		}
		if enable {
			return reply("🟢 Command `/" + command + "` has been enabled.")
		}
		return reply("🔴 Command `/" + command + "` has been disabled.")
	}
	return reply("Unknown subcommand.")
}

var errNoExtension = errors.New("discord extension not installed")

func (x *interaction) setConfig(key, value string) error {
	var ext int64
	if err := x.b.db.QueryRowContext(x.ctx, "SELECT id FROM extensions WHERE extension = 'Discord' AND type = 'other' AND deleted_at IS NULL ORDER BY id LIMIT 1").Scan(&ext); err != nil {
		return errNoExtension
	}
	morph := `App\Models\Extension`
	now := time.Now().In(x.b.location).Truncate(time.Second)
	tx, err := x.b.db.BeginTx(x.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	var old sql.NullString
	var kind sql.NullString
	err = tx.QueryRowContext(x.ctx, "SELECT id, value, type FROM settings WHERE `key` = ? AND settingable_type = ? AND settingable_id = ? ORDER BY id LIMIT 1", key, morph, ext).Scan(&id, &old, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		res, err := tx.ExecContext(x.ctx, "INSERT INTO settings (`key`, settingable_id, settingable_type, value, type, updated_at, created_at) VALUES (?, ?, ?, ?, 'text', ?, ?)", key, ext, morph, value, now, now)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		if err := x.auditRow(tx, audit.Entry{Event: "created", AuditableType: `App\Models\Setting`, AuditableID: id, New: phpstr.OrderedObject{
			{Key: "key", Value: key}, {Key: "settingable_id", Value: ext}, {Key: "settingable_type", Value: morph}, {Key: "value", Value: value}, {Key: "type", Value: "text"}, {Key: "id", Value: id},
		}}); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if old.String != value || kind.String != "text" {
		oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
		if old.String != value || !old.Valid {
			oldValues = append(oldValues, phpstr.KeyValue{Key: "value", Value: nullable(old)})
			newValues = append(newValues, phpstr.KeyValue{Key: "value", Value: value})
		}
		if kind.String != "text" {
			oldValues = append(oldValues, phpstr.KeyValue{Key: "type", Value: nullable(kind)})
			newValues = append(newValues, phpstr.KeyValue{Key: "type", Value: "text"})
		}
		if _, err := tx.ExecContext(x.ctx, "UPDATE settings SET value = ?, type = 'text', updated_at = ? WHERE id = ?", value, now, id); err != nil {
			return err
		}
		if err := x.auditRow(tx, audit.Entry{Event: "updated", AuditableType: `App\Models\Setting`, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	x.cfg[key] = value
	return nil
}

func nullable(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}
