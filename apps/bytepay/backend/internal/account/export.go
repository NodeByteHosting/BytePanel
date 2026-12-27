package account

import (
	"archive/zip"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
)

var secretName = regexp.MustCompile(`(?i)(password|secret|token|api_?key|private|remember|tfa|service_accounts|share_key|signature)`)

const exportReadme = `This archive contains the personal data we hold about your account, exported on %s.

account.json        your profile, contact details and custom profile fields
services.json       your services, their options and settings
invoices.json       your invoices with their line items and payments
orders.json         your orders
credits.json        your account credit balances
payment-methods.json  saved payment methods (name, type and expiry only)
tickets.json        your support tickets and their messages
cancellations.json  cancellation requests for your services
sessions.json       devices currently signed in to your account
notifications.json  in-panel notifications sent to you
emails.json         emails we have sent you (subject, status and date)
affiliate.json      your affiliate account, if you have one
activity.json       a log of changes made by or to your account

Passwords, two-factor secrets, session tokens and payment provider references are never included.
`

func (h *Handlers) rows(ctx context.Context, query string, args ...any) ([]map[string]any, error) {
	rows, err := h.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, col := range columns {
			if secretName.MatchString(col) {
				continue
			}
			switch v := values[i].(type) {
			case []byte:
				row[col] = string(v)
			case time.Time:
				row[col] = v.In(h.loc()).Format(time.RFC3339)
			default:
				row[col] = v
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (h *Handlers) properties(ctx context.Context, morph string, id any) ([]map[string]any, error) {
	list, err := h.rows(ctx, "SELECT `key`, name, value FROM properties WHERE model_type = ? AND model_id = ? ORDER BY id", morph, id)
	if err != nil {
		return nil, err
	}
	kept := []map[string]any{}
	for _, p := range list {
		key, _ := p["key"].(string)
		if secretName.MatchString(key) || key == "stripe_id" {
			continue
		}
		kept = append(kept, p)
	}
	return kept, nil
}

func (h *Handlers) exportData(ctx context.Context, user int64) (map[string]any, error) {
	data := map[string]any{}
	profile, err := h.rows(ctx, `SELECT u.id, u.first_name, u.last_name, u.email, u.email_verified_at, r.name AS role, u.created_at, u.updated_at
		FROM users u LEFT JOIN roles r ON r.id = u.role_id WHERE u.id = ?`, user)
	if err != nil {
		profile, err = h.rows(ctx, `SELECT u.*, r.name AS role FROM users u LEFT JOIN roles r ON r.id = u.role_id WHERE u.id = ?`, user)
		if err != nil {
			return nil, err
		}
	}
	account := map[string]any{}
	if len(profile) > 0 {
		account = profile[0]
	}
	if account["properties"], err = h.properties(ctx, `App\Models\User`, user); err != nil {
		return nil, err
	}
	data["account.json"] = account

	services, err := h.rows(ctx, `SELECT s.id, p.name AS product, pl.name AS plan, s.status, s.label, s.price, s.currency_code, s.quantity, s.expires_at, s.created_at, s.updated_at
		FROM services s LEFT JOIN products p ON p.id = s.product_id LEFT JOIN plans pl ON pl.id = s.plan_id WHERE s.user_id = ? ORDER BY s.id`, user)
	if err != nil {
		return nil, err
	}
	for _, s := range services {
		if s["options"], err = h.rows(ctx, `SELECT o.name AS option_name, v.name AS value FROM service_configs sc
			LEFT JOIN config_options o ON o.id = sc.config_option_id LEFT JOIN config_options v ON v.id = sc.config_value_id
			WHERE sc.configurable_type = ? AND sc.configurable_id = ? ORDER BY sc.id`, `App\Models\Service`, s["id"]); err != nil {
			return nil, err
		}
		if s["properties"], err = h.properties(ctx, `App\Models\Service`, s["id"]); err != nil {
			return nil, err
		}
	}
	data["services.json"] = services

	invoices, err := h.rows(ctx, `SELECT id, number, status, currency_code, due_at, created_at, updated_at FROM invoices WHERE user_id = ? ORDER BY id`, user)
	if err != nil {
		return nil, err
	}
	for _, inv := range invoices {
		if inv["items"], err = h.rows(ctx, `SELECT description, price, quantity FROM invoice_items WHERE invoice_id = ? ORDER BY id`, inv["id"]); err != nil {
			return nil, err
		}
		if inv["payments"], err = h.rows(ctx, `SELECT t.amount, t.fee, t.status, e.name AS gateway, t.is_credit_transaction AS paid_with_credit, t.created_at
			FROM invoice_transactions t LEFT JOIN extensions e ON e.id = t.gateway_id WHERE t.invoice_id = ? ORDER BY t.id`, inv["id"]); err != nil {
			return nil, err
		}
		snapshot, err := h.rows(ctx, `SELECT name, properties, bill_to, tax_name, tax_rate, tax_country FROM invoice_snapshots WHERE invoice_id = ? ORDER BY id LIMIT 1`, inv["id"])
		if err != nil {
			return nil, err
		}
		if len(snapshot) > 0 {
			inv["billing_snapshot"] = snapshot[0]
		}
	}
	data["invoices.json"] = invoices

	queries := []struct {
		file, query string
	}{
		{"orders.json", `SELECT id, currency_code, created_at, updated_at FROM orders WHERE user_id = ? ORDER BY id`},
		{"credits.json", `SELECT currency_code, amount, updated_at FROM credits WHERE user_id = ? ORDER BY id`},
		{"payment-methods.json", `SELECT b.name, b.type, b.expiry, e.name AS gateway, b.created_at FROM billing_agreements b LEFT JOIN extensions e ON e.id = b.gateway_id WHERE b.user_id = ? AND b.deleted_at IS NULL ORDER BY b.id`},
		{"cancellations.json", `SELECT c.service_id, c.reason, c.type, c.created_at FROM service_cancellations c JOIN services s ON s.id = c.service_id WHERE s.user_id = ? ORDER BY c.id`},
		{"sessions.json", `SELECT ip_address, user_agent, last_activity, expires_at FROM user_sessions WHERE user_id = ? ORDER BY id`},
		{"notifications.json", `SELECT title, body, url, read_at, created_at FROM notifications WHERE user_id = ? ORDER BY id`},
		{"emails.json", "SELECT subject, `to`, status, sent_at, created_at FROM email_logs WHERE user_id = ? ORDER BY id"},
		{"activity.json", `SELECT event, auditable_type, auditable_id, url, ip_address, created_at FROM audits WHERE user_type = 'App\\Models\\User' AND user_id = ? ORDER BY id`},
	}
	for _, q := range queries {
		list, err := h.rows(ctx, q.query, user)
		if err != nil {
			return nil, err
		}
		data[q.file] = list
	}

	tickets, err := h.rows(ctx, `SELECT id, subject, status, priority, department, created_at, updated_at FROM tickets WHERE user_id = ? ORDER BY id`, user)
	if err != nil {
		return nil, err
	}
	for _, t := range tickets {
		if t["messages"], err = h.rows(ctx, `SELECT m.message, m.user_id = ? AS from_you, m.created_at FROM ticket_messages m WHERE m.ticket_id = ? ORDER BY m.id`, user, t["id"]); err != nil {
			return nil, err
		}
	}
	data["tickets.json"] = tickets

	affiliate, err := h.rows(ctx, `SELECT code, visitors, enabled, created_at FROM ext_affiliates WHERE user_id = ? ORDER BY id`, user)
	if err != nil {
		affiliate = []map[string]any{}
	}
	data["affiliate.json"] = affiliate
	return data, nil
}

func (h *Handlers) ExportData(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	data, err := h.exportData(ctx, user)
	if err != nil {
		h.fail(w, err)
		return
	}
	trusted := h.settings.Strings(ctx, "trusted_proxies")
	query, args := audit.Row(r, trusted, h.loc(), audit.Entry{Event: "data_export", AuditableType: `App\Models\User`, AuditableID: user,
		New: phpstr.OrderedObject{{Key: "format", Value: "zip"}}})
	if _, err := h.db.ExecContext(ctx, query, args...); err != nil {
		h.fail(w, err)
		return
	}
	now := time.Now().In(h.loc())
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="account-data-`+strconv.FormatInt(user, 10)+"-"+now.Format("2006-01-02")+`.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	archive := zip.NewWriter(w)
	readme, err := archive.Create("README.txt")
	if err == nil {
		readme.Write([]byte(fmtReadme(now)))
	}
	for _, name := range []string{"account.json", "services.json", "invoices.json", "orders.json", "credits.json", "payment-methods.json", "tickets.json", "cancellations.json", "sessions.json", "notifications.json", "emails.json", "affiliate.json", "activity.json"} {
		f, err := archive.Create(name)
		if err != nil {
			h.log.Error("data export", "file", name, "error", err)
			return
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		if err := enc.Encode(data[name]); err != nil {
			h.log.Error("data export", "file", name, "error", err)
			return
		}
	}
	if err := archive.Close(); err != nil {
		h.log.Error("data export", "error", err)
	}
}

func fmtReadme(now time.Time) string {
	return strings.Replace(exportReadme, "%s", now.Format("2 January 2006 15:04 MST"), 1)
}
