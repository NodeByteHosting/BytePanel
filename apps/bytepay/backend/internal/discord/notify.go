package discord

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/cache"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/settings"
)

type Bot struct {
	db       *sql.DB
	settings *settings.Store
	cache    *cache.Cache
	location *time.Location
	appURL   string
	panelURL string
	appName  string
	log      *slog.Logger
	events   *bridge.Client
}

func New(db *sql.DB, store *settings.Store, shared *cache.Cache, location *time.Location, appURL, panelURL, appName string, log *slog.Logger) *Bot {
	return &Bot{db: db, settings: store, cache: shared, location: location, appURL: strings.TrimRight(appURL, "/"), panelURL: strings.TrimRight(panelURL, "/"), appName: appName, log: log}
}

func (b *Bot) config(ctx context.Context) (map[string]any, bool) {
	enabled, err := b.settings.ExtensionEnabled(ctx, "Discord")
	if err != nil || !enabled {
		return nil, false
	}
	cfg, err := b.settings.ExtensionSettings(ctx, "Discord")
	if err != nil {
		return nil, false
	}
	return cfg, true
}

func text(v any) string {
	s, _ := settings.PHPString(v)
	return s
}

func (b *Bot) api(ctx context.Context) *API {
	cfg, ok := b.config(ctx)
	if !ok || text(cfg["bot_token"]) == "" {
		return nil
	}
	return NewAPI(text(cfg["bot_token"]), text(cfg["application_id"]), text(cfg["client_secret"]))
}

func (b *Bot) linked(ctx context.Context, user int64) string {
	var id string
	if err := b.db.QueryRowContext(ctx, "SELECT discord_id FROM ext_discord_users WHERE user_id = ? ORDER BY id LIMIT 1", user).Scan(&id); err != nil {
		return ""
	}
	return id
}

func ucfirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

func limit(s string, n int) string {
	return phpstr.Limit(s, n)
}

func (b *Bot) footer() map[string]any { return map[string]any{"text": b.appName} }

func (b *Bot) invoiceTotal(ctx context.Context, id int64) float64 {
	var total float64
	b.db.QueryRowContext(ctx, "SELECT COALESCE(SUM(price * quantity), 0) FROM invoice_items WHERE invoice_id = ?", id).Scan(&total)
	return total
}

func (b *Bot) Notify(ctx context.Context, kind string, id int64) {
	api := b.api(ctx)
	if api == nil {
		return
	}
	var user int64
	var embed map[string]any
	switch kind {
	case "invoice_created", "invoice_paid":
		var number, status, currency sql.NullString
		var due sql.NullTime
		var owner sql.NullInt64
		if err := b.db.QueryRowContext(ctx, "SELECT user_id, number, status, currency_code, due_at FROM invoices WHERE id = ?", id).Scan(&owner, &number, &status, &currency, &due); err != nil || !owner.Valid {
			return
		}
		user = owner.Int64
		ref := number.String
		if ref == "" || ref == "0" {
			ref = strconv.FormatInt(id, 10)
		}
		total := money.NumberFormat(b.invoiceTotal(ctx, id), 2, ".", ",")
		link := b.appURL + "/invoices/" + strconv.FormatInt(id, 10)
		if kind == "invoice_created" {
			dueText := "N/A"
			if due.Valid {
				dueText = due.Time.In(b.location).Format("2006-01-02")
			}
			embed = map[string]any{"title": "📄 New Invoice", "description": "Invoice **#" + ref + "** has been created for **" + total + " " + strings.ToUpper(currency.String) + "**.",
				"color": 0xFEE75C, "fields": []any{
					map[string]any{"name": "Status", "value": ucfirst(status.String), "inline": true},
					map[string]any{"name": "Due", "value": dueText, "inline": true},
					map[string]any{"name": "Action", "value": "[Pay Now](" + link + ")", "inline": true},
				}, "footer": b.footer()}
		} else {
			embed = map[string]any{"title": "✅ Payment Received", "description": "Invoice **#" + ref + "** has been paid. Thank you!",
				"color": 0x57F287, "fields": []any{
					map[string]any{"name": "Amount", "value": total + " " + strings.ToUpper(currency.String), "inline": true},
					map[string]any{"name": "View", "value": "[🔗 View Invoice](" + link + ")", "inline": true},
				}, "footer": b.footer()}
		}
	case "ticket_reply":
		var ticket, owner int64
		var subject string
		if err := b.db.QueryRowContext(ctx, "SELECT t.id, t.user_id, t.subject FROM ticket_messages m JOIN tickets t ON t.id = m.ticket_id WHERE m.id = ?", id).Scan(&ticket, &owner, &subject); err != nil {
			return
		}
		user = owner
		embed = map[string]any{"title": "🎫 New Reply on Your Ticket", "color": 0xEB459E, "fields": []any{
			map[string]any{"name": "Ticket", "value": "#" + strconv.FormatInt(ticket, 10) + " — " + limit(subject, 50), "inline": false},
			map[string]any{"name": "View", "value": "[🔗 Open Ticket](" + b.appURL + "/tickets/" + strconv.FormatInt(ticket, 10) + ")", "inline": false},
		}, "footer": b.footer()}
	case "ticket_closed":
		var owner sql.NullInt64
		var subject string
		if err := b.db.QueryRowContext(ctx, "SELECT user_id, subject FROM tickets WHERE id = ?", id).Scan(&owner, &subject); err != nil || !owner.Valid {
			return
		}
		user = owner.Int64
		embed = map[string]any{"title": "🔒 Ticket Closed", "color": 0x99AAB5, "fields": []any{
			map[string]any{"name": "Ticket", "value": "#" + strconv.FormatInt(id, 10) + " — " + limit(subject, 50), "inline": false},
			map[string]any{"name": "View", "value": "[🔗 View Ticket](" + b.appURL + "/tickets/" + strconv.FormatInt(id, 10) + ")", "inline": false},
		}, "footer": b.footer()}
	case "service_suspended":
		var owner sql.NullInt64
		var product sql.NullString
		if err := b.db.QueryRowContext(ctx, "SELECT s.user_id, p.name FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.id = ?", id).Scan(&owner, &product); err != nil || !owner.Valid {
			return
		}
		user = owner.Int64
		name := product.String
		if !product.Valid {
			name = "Unknown"
		}
		embed = map[string]any{"title": "⚠️ Service Suspended", "description": "Your service **" + name + "** (#" + strconv.FormatInt(id, 10) + ") has been **suspended**.",
			"color": 0xED4245, "fields": []any{
				map[string]any{"name": "View", "value": "[🔗 View Service](" + b.appURL + "/services/" + strconv.FormatInt(id, 10) + ")", "inline": false},
			}, "footer": b.footer()}
	case "credit_added":
		var owner sql.NullInt64
		var amount float64
		var currency string
		if err := b.db.QueryRowContext(ctx, "SELECT user_id, amount, currency_code FROM credits WHERE id = ?", id).Scan(&owner, &amount, &currency); err != nil || !owner.Valid || amount <= 0 {
			return
		}
		user = owner.Int64
		embed = map[string]any{"title": "💰 Credit Added", "description": "**" + money.NumberFormat(amount, 2, ".", ",") + " " + strings.ToUpper(currency) + "** has been added to your account.",
			"color": 0x57F287, "footer": b.footer()}
	default:
		return
	}
	discordID := b.linked(ctx, user)
	if discordID == "" {
		return
	}
	api.SendDM(ctx, discordID, map[string]any{"embeds": []any{embed}})
}

func (b *Bot) ExpiryReminders(ctx context.Context) error {
	api := b.api(ctx)
	if api == nil {
		return nil
	}
	now := time.Now().In(b.location)
	rows, err := b.db.QueryContext(ctx, `SELECT s.id, s.user_id, s.expires_at, p.name FROM services s LEFT JOIN products p ON p.id = s.product_id
		WHERE s.status = 'active' AND s.expires_at BETWEEN ? AND ? ORDER BY s.id`, now, now.AddDate(0, 0, 3))
	if err != nil {
		return err
	}
	type due struct {
		id, user int64
		expires  time.Time
		product  sql.NullString
	}
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.user, &d.expires, &d.product); err != nil {
			rows.Close()
			return err
		}
		list = append(list, d)
	}
	rows.Close()
	for _, d := range list {
		key := "discord_expiry_notified:" + strconv.FormatInt(d.id, 10)
		if b.cache != nil {
			if seen, _ := b.cache.Has(ctx, key); seen {
				continue
			}
		}
		discordID := b.linked(ctx, d.user)
		if discordID == "" {
			continue
		}
		name := d.product.String
		if !d.product.Valid {
			name = "Unknown"
		}
		sent := api.SendDM(ctx, discordID, map[string]any{"embeds": []any{map[string]any{
			"title":       "⚠️ Service Expiring Soon",
			"description": "Your service **" + name + "** (#" + strconv.FormatInt(d.id, 10) + ") expires <t:" + strconv.FormatInt(d.expires.Unix(), 10) + ":R>.",
			"color":       0xED4245,
			"fields":      []any{map[string]any{"name": "View", "value": "[🔗 View Service](" + b.appURL + "/services/" + strconv.FormatInt(d.id, 10) + ")", "inline": false}},
			"footer":      b.footer(),
		}}})
		if sent && b.cache != nil {
			b.cache.Put(ctx, key, true, 48*time.Hour)
		}
	}
	return nil
}

//go:embed commands.json
var commandsJSON []byte

func (b *Bot) RegisterCommands(ctx context.Context) error {
	cfg, err := b.settings.ExtensionSettings(ctx, "Discord")
	if err != nil {
		return err
	}
	app, token := text(cfg["application_id"]), text(cfg["bot_token"])
	if app == "" || token == "" {
		return nil
	}
	var commands []any
	if err := json.Unmarshal(commandsJSON, &commands); err != nil {
		return err
	}
	api := NewAPI(token, app, text(cfg["client_secret"]))
	if guild := text(cfg["guild_id"]); guild != "" {
		if err := api.PutCommands(ctx, "/applications/"+app+"/guilds/"+guild+"/commands", commands); err != nil {
			return err
		}
		return api.PutCommands(ctx, "/applications/"+app+"/commands", []any{})
	}
	return api.PutCommands(ctx, "/applications/"+app+"/commands", commands)
}

func (b *Bot) Uninstall(ctx context.Context) error {
	cfg, err := b.settings.ExtensionSettings(ctx, "Discord")
	if err != nil {
		return err
	}
	app, token := text(cfg["application_id"]), text(cfg["bot_token"])
	if app != "" && token != "" {
		api := NewAPI(token, app, text(cfg["client_secret"]))
		if err := api.PutCommands(ctx, "/applications/"+app+"/commands", []any{}); err != nil {
			b.log.Warn("clearing discord commands failed", "error", err)
		}
		if guild := text(cfg["guild_id"]); guild != "" {
			if err := api.PutCommands(ctx, "/applications/"+app+"/guilds/"+guild+"/commands", []any{}); err != nil {
				b.log.Warn("clearing discord guild commands failed", "error", err)
			}
		}
	}
	if _, err := b.db.ExecContext(ctx, "DROP TABLE IF EXISTS `ext_discord_users`"); err != nil {
		return err
	}
	_, err = b.db.ExecContext(ctx, "DELETE FROM migrations WHERE migration = '2024_01_01_000000_create_ext_discord_users_table'")
	return err
}
