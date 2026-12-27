package cron

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/gateways"
	"nodebytehosting/bytepay-backend/internal/invoicing"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/provision"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const (
	serviceMorph     = `App\Models\Service`
	invoiceMorph     = `App\Models\Invoice`
	invoiceItemMorph = `App\Models\InvoiceItem`
	creditMorph      = `App\Models\Credit`
	productMorph     = `App\Models\Product`
	upgradeMorph     = `App\Models\ServiceUpgrade`
	ticketMorph      = `App\Models\Ticket`
	settingMorph     = `App\Models\Setting`
	cronStatMorph    = `App\Models\CronStat`
)

type Pricing interface {
	ServicePrice(ctx context.Context, id int64) (string, error)
	StoredUpgradePrice(ctx context.Context, upgradeID int64) (float64, error)
}

type Runner struct {
	db          *sql.DB
	settings    *settings.Store
	location    *time.Location
	events      *bridge.Client
	provisioner *provision.Provisioner
	payments    *payments.Recorder
	pricing     Pricing
	stripe      *gateways.Stripe
	paypal      *gateways.PayPal
	log         *slog.Logger
	fiveMinutes func(ctx context.Context) error
	midnight    []func(ctx context.Context) error
	failure     func(ctx context.Context, req *http.Request, subject, body string) error
}

func New(db *sql.DB, store *settings.Store, location *time.Location, events *bridge.Client, provisioner *provision.Provisioner, recorder *payments.Recorder, pricing Pricing, stripe *gateways.Stripe, paypal *gateways.PayPal, log *slog.Logger) *Runner {
	return &Runner{db: db, settings: store, location: location, events: events, provisioner: provisioner, payments: recorder, pricing: pricing, stripe: stripe, paypal: paypal, log: log}
}

type run struct {
	*Runner
	ctx      context.Context
	r        *http.Request
	trusted  []string
	now      time.Time
	deferred []bridge.Event
	charges  []charge
	charged  int64
}

type charge struct {
	invoice, user, agreement int64
}

func (c *run) setting(key string, fallback int64) int64 {
	value, ok := c.settings.Get(c.ctx, key)
	if !ok || value == nil {
		return fallback
	}
	s, _ := settings.PHPString(value)
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int64(n)
}

func (c *run) stamp() time.Time {
	return time.Now().In(c.location).Truncate(time.Second)
}

func (c *run) audit(tx *sql.Tx, e audit.Entry) error {
	query, args := audit.Row(c.r, c.trusted, c.location, e)
	if tx != nil {
		_, err := tx.ExecContext(c.ctx, query, args...)
		return err
	}
	_, err := c.db.ExecContext(c.ctx, query, args...)
	return err
}

func (c *run) origin() bridge.Context {
	link, ip, agent, method := audit.Origin(c.r, c.trusted)
	return bridge.Context{URL: link, IP: ip, UserAgent: agent, Method: method}
}

func (c *run) fire(events ...bridge.Event) {
	c.events.Fire(c.ctx, c.origin(), events...)
}

func (c *run) stat(key string, value int64) error {
	now := c.stamp()
	_, err := c.db.ExecContext(c.ctx, "INSERT INTO cron_stats (`key`, value, date, updated_at, created_at) VALUES (?, ?, ?, ?, ?)", key, value, now.Format("2006-01-02"), now, now)
	return err
}

func (r *Runner) WithFailureNotice(notice func(ctx context.Context, req *http.Request, subject, body string) error) *Runner {
	r.failure = notice
	return r
}

func failureBody(err error) string {
	message := html.EscapeString(err.Error())
	message = strings.NewReplacer("{", "&#123;", "}", "&#125;", "@", "&#64;").Replace(message)
	return "An error occurred while running the cron job:<br>\n<pre>" + message + ".</pre><br>\nPlease check the system and application logs for more details."
}

func (r *Runner) Run(ctx context.Context) error {
	err := r.execute(ctx)
	if err != nil && r.failure != nil {
		notice := context.WithoutCancel(ctx)
		if sendErr := r.failure(notice, provision.ConsoleRequest(notice), "Cron Job Error", failureBody(err)); sendErr != nil {
			r.log.Error("cron failure email", "error", sendErr)
		}
	}
	return err
}

func (r *Runner) execute(ctx context.Context) error {
	c := &run{Runner: r, ctx: ctx, r: provision.ConsoleRequest(ctx)}
	c.ctx = c.r.Context()
	c.trusted = r.settings.Strings(ctx, "trusted_proxies")
	c.now = c.stamp()
	steps := []struct {
		key string
		fn  func() (int64, error)
	}{
		{"invoices_created", c.invoicesCreated},
		{"orders_cancelled", c.ordersCancelled},
		{"upgrade_invoices_updated", c.upgradeInvoices},
		{"services_suspended", c.servicesSuspended},
		{"services_terminated", c.servicesTerminated},
		{"tickets_closed", c.ticketsClosed},
		{"email_logs_deleted", c.notificationsDeleted},
	}
	for _, step := range steps {
		n, err := step.fn()
		if err != nil {
			r.log.Error("cron job failed", "task", step.key, "error", err)
			return fmt.Errorf("%s: %w", step.key, err)
		}
		if err := c.stat(step.key, n); err != nil {
			return err
		}
		r.log.Info("cron task completed", "task", step.key, "items", n)
	}
	c.runCharges()
	if err := c.lastRun(); err != nil {
		return err
	}
	if err := c.stat("invoice_charged", c.charged); err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx, `DELETE FROM debug_logs WHERE created_at < ?`, c.stamp().AddDate(0, 0, -30)); err != nil {
		return err
	}
	if len(c.deferred) > 0 {
		c.fire(c.deferred...)
	}
	r.log.Info("cron finished", "charged", c.charged)
	return nil
}

func (c *run) ids(query string, args ...any) ([]int64, error) {
	rows, err := c.db.QueryContext(c.ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (c *run) exists(query string, args ...any) (bool, error) {
	var found bool
	err := c.db.QueryRowContext(c.ctx, "SELECT EXISTS ("+query+")", args...).Scan(&found)
	return found, err
}

type service struct {
	id, user, product, quantity int64
	status, currency, price     string
	expires, updated, created   sql.NullString
	coupon, agreement, period   sql.NullInt64
	planType, productName       string
	unit                        sql.NullString
	stock                       sql.NullInt64
	productUpdated              sql.NullString
}

func (c *run) service(id int64) (*service, error) {
	s := &service{id: id}
	err := c.db.QueryRowContext(c.ctx, `SELECT s.user_id, s.product_id, s.quantity, s.status, s.currency_code, s.price,
		DATE_FORMAT(s.expires_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(s.updated_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(s.created_at, '%Y-%m-%d %H:%i:%s'),
		s.coupon_id, s.billing_agreement_id, pl.billing_period, pl.type, pr.name, pl.billing_unit, pr.stock, DATE_FORMAT(pr.updated_at, '%Y-%m-%d %H:%i:%s')
		FROM services s JOIN plans pl ON pl.id = s.plan_id JOIN products pr ON pr.id = s.product_id WHERE s.id = ?`, id).
		Scan(&s.user, &s.product, &s.quantity, &s.status, &s.currency, &s.price, &s.expires, &s.updated, &s.created,
			&s.coupon, &s.agreement, &s.period, &s.planType, &s.productName, &s.unit, &s.stock, &s.productUpdated)
	return s, err
}

func nullable(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func (c *run) setServiceStatus(s *service, status string) error {
	tx, err := c.db.BeginTx(c.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current string
	var updated sql.NullString
	if err := tx.QueryRowContext(c.ctx, `SELECT status, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM services WHERE id = ? FOR UPDATE`, s.id).Scan(&current, &updated); err != nil {
		return err
	}
	if current == status {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(c.ctx, `UPDATE services SET status = ?, updated_at = ? WHERE id = ?`, status, c.stamp(), s.id); err != nil {
		return err
	}
	if err := c.audit(tx, audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: s.id,
		Old: phpstr.OrderedObject{{Key: "status", Value: current}}, New: phpstr.OrderedObject{{Key: "status", Value: status}}}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	c.fire(bridge.Event{Model: serviceMorph, ID: s.id, Event: "updated", Old: map[string]any{"status": current, "updated_at": nullable(updated)}})
	return nil
}

func (c *run) cancelPendingInvoices(serviceID int64) error {
	_, err := c.db.ExecContext(c.ctx, `UPDATE invoices i JOIN invoice_items ii ON ii.invoice_id = i.id SET i.status = 'cancelled', i.updated_at = ?
		WHERE ii.reference_id = ? AND ii.reference_type = ? AND i.status = 'pending'`, c.stamp(), serviceID, serviceMorph)
	return err
}

func (c *run) returnStock(s *service) error {
	if !s.stock.Valid || s.quantity == 0 {
		return nil
	}
	if _, err := c.db.ExecContext(c.ctx, `UPDATE products SET stock = stock + ?, updated_at = ? WHERE id = ?`, s.quantity, c.stamp(), s.product); err != nil {
		return err
	}
	c.fire(bridge.Event{Model: productMorph, ID: s.product, Event: "updated", Old: map[string]any{"stock": s.stock.Int64, "updated_at": nullable(s.productUpdated)}})
	return nil
}

func advance(t time.Time, unit string, n int) time.Time {
	switch unit {
	case "day":
		return t.AddDate(0, 0, n)
	case "week":
		return t.AddDate(0, 0, 7*n)
	case "month":
		return t.AddDate(0, n, 0)
	case "year":
		return t.AddDate(n, 0, 0)
	}
	return t
}

func (c *run) description(s *service) string {
	if s.planType == "free" || s.planType == "one-time" {
		return s.productName
	}
	start := c.now
	if s.expires.Valid {
		if t, err := time.ParseInLocation("2006-01-02", s.expires.String[:10], c.location); err == nil {
			start = t
		}
	}
	end := advance(start, s.unit.String, int(s.period.Int64))
	return s.productName + " (" + start.Format("Jan 02, 2006") + " - " + end.Format("Jan 02, 2006") + ")"
}

func (c *run) invoicesCreated() (int64, error) {
	ids, err := c.ids(`SELECT id FROM services WHERE status = 'active' AND expires_at < ? ORDER BY id`, c.now.AddDate(0, 0, int(c.setting("cronjob_invoice", 7))))
	if err != nil {
		return 0, err
	}
	var number int64
	for _, id := range ids {
		pending, err := c.exists(`SELECT 1 FROM invoices i JOIN invoice_items ii ON ii.invoice_id = i.id WHERE ii.reference_type = ? AND ii.reference_id = ? AND i.status = 'pending'`, serviceMorph, id)
		if err != nil {
			return number, err
		}
		cancelled, err := c.exists(`SELECT 1 FROM service_cancellations WHERE service_id = ?`, id)
		if err != nil {
			return number, err
		}
		if pending || cancelled {
			continue
		}
		s, err := c.service(id)
		if err != nil {
			return number, err
		}
		if err := c.recurringCoupon(s); err != nil {
			return number, err
		}
		if price, _ := strconv.ParseFloat(s.price, 64); price <= 0 {
			if err := c.provisioner.Renew(c.ctx, c.r, id); err != nil {
				return number, err
			}
			number++
			continue
		}
		invoiceID, err := c.createInvoice(s)
		if err != nil {
			return number, err
		}
		if err := c.payWithCredits(s, invoiceID); err != nil {
			return number, err
		}
		if s.agreement.Valid {
			var status string
			if err := c.db.QueryRowContext(c.ctx, `SELECT status FROM invoices WHERE id = ?`, invoiceID).Scan(&status); err != nil {
				return number, err
			}
			if status == "pending" {
				c.charges = append(c.charges, charge{invoice: invoiceID, user: s.user, agreement: s.agreement.Int64})
			}
		}
		number++
	}
	return number, nil
}

func (c *run) recurringCoupon(s *service) error {
	if !s.coupon.Valid {
		return nil
	}
	var recurring sql.NullInt64
	err := c.db.QueryRowContext(c.ctx, `SELECT recurring FROM coupons WHERE id = ?`, s.coupon.Int64).Scan(&recurring)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var invoices int64
	if err := c.db.QueryRowContext(c.ctx, `SELECT COUNT(*) FROM invoices i JOIN invoice_items ii ON ii.invoice_id = i.id WHERE ii.reference_type = ? AND ii.reference_id = ?`, serviceMorph, s.id).Scan(&invoices); err != nil {
		return err
	}
	if !recurring.Valid || invoices+1 != recurring.Int64 {
		return nil
	}
	price, err := c.pricing.ServicePrice(c.ctx, s.id)
	if err != nil {
		return err
	}
	if price == s.price {
		return nil
	}
	tx, err := c.db.BeginTx(c.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(c.ctx, `UPDATE services SET price = ?, updated_at = ? WHERE id = ?`, price, c.stamp(), s.id); err != nil {
		return err
	}
	if err := c.audit(tx, audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: s.id,
		Old: phpstr.OrderedObject{{Key: "price", Value: s.price}}, New: phpstr.OrderedObject{{Key: "price", Value: price}}}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	c.fire(bridge.Event{Model: serviceMorph, ID: s.id, Event: "updated", Old: map[string]any{"price": s.price, "updated_at": nullable(s.updated)}})
	s.price = price
	return nil
}

func (c *run) createInvoice(s *service) (int64, error) {
	tx, err := c.db.BeginTx(c.ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var due any
	if s.expires.Valid {
		due = s.expires.String[:10] + " 00:00:00"
	}
	values := phpstr.OrderedObject{{Key: "user_id", Value: s.user}, {Key: "status", Value: "pending"}, {Key: "due_at", Value: due}, {Key: "currency_code", Value: s.currency}}
	var number any
	if proforma, _ := c.settings.Get(c.ctx, "invoice_proforma"); !settings.Truthy(proforma) {
		n, err := invoicing.NextNumber(c.ctx, tx, func(key string) any { v, _ := c.settings.Get(c.ctx, key); return v }, c.location, func(e audit.Entry) error { return c.audit(tx, e) })
		if err != nil {
			return 0, err
		}
		number = n
		values = append(values, phpstr.KeyValue{Key: "number", Value: n})
	}
	now := c.stamp()
	res, err := tx.ExecContext(c.ctx, `INSERT INTO invoices (user_id, status, due_at, currency_code, number, updated_at, created_at) VALUES (?, 'pending', ?, ?, ?, ?, ?)`, s.user, due, s.currency, number, now, now)
	if err != nil {
		return 0, err
	}
	invoiceID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := c.audit(tx, audit.Entry{Event: "created", AuditableType: invoiceMorph, AuditableID: invoiceID, New: append(values, phpstr.KeyValue{Key: "id", Value: invoiceID})}); err != nil {
		return 0, err
	}
	description := c.description(s)
	res, err = tx.ExecContext(c.ctx, `INSERT INTO invoice_items (reference_id, reference_type, price, quantity, description, invoice_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		s.id, serviceMorph, s.price, s.quantity, description, invoiceID, now, now)
	if err != nil {
		return 0, err
	}
	itemID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := c.audit(tx, audit.Entry{Event: "created", AuditableType: invoiceItemMorph, AuditableID: itemID, New: phpstr.OrderedObject{
		{Key: "reference_id", Value: s.id}, {Key: "reference_type", Value: serviceMorph}, {Key: "price", Value: s.price}, {Key: "quantity", Value: s.quantity},
		{Key: "description", Value: description}, {Key: "invoice_id", Value: invoiceID}, {Key: "id", Value: itemID},
	}}); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	c.deferred = append(c.deferred,
		bridge.Event{Model: invoiceMorph, ID: invoiceID, Event: "created", Properties: map[string]bool{"send_create_email": true}},
		bridge.Event{Model: invoiceItemMorph, ID: itemID, Event: "created"})
	return invoiceID, nil
}

func (c *run) payWithCredits(s *service, invoiceID int64) error {
	if v, ok := c.settings.Get(c.ctx, "credits_auto_use"); ok && v != nil && !settings.Truthy(v) {
		return nil
	}
	tx, err := c.db.BeginTx(c.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var creditID int64
	var amount string
	var updated sql.NullString
	err = tx.QueryRowContext(c.ctx, `SELECT id, amount, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM credits WHERE user_id = ? AND currency_code = ? ORDER BY id LIMIT 1 FOR UPDATE`, s.user, s.currency).
		Scan(&creditID, &amount, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return tx.Commit()
	}
	if err != nil {
		return err
	}
	remaining, err := payments.Remaining(c.ctx, tx, invoiceID)
	if err != nil {
		return err
	}
	balance, _ := strconv.ParseFloat(amount, 64)
	if remaining <= 0 || balance < remaining {
		return tx.Commit()
	}
	next := balance - remaining
	if _, err := tx.ExecContext(c.ctx, `UPDATE credits SET amount = ?, updated_at = ? WHERE id = ?`, next, c.stamp(), creditID); err != nil {
		return err
	}
	if err := c.audit(tx, audit.Entry{Event: "updated", AuditableType: creditMorph, AuditableID: creditID,
		Old: phpstr.OrderedObject{{Key: "amount", Value: amount}}, New: phpstr.OrderedObject{{Key: "amount", Value: phpstr.Float(next)}}}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	c.fire(bridge.Event{Model: creditMorph, ID: creditID, Event: "updated", Old: map[string]any{"amount": amount, "updated_at": nullable(updated)}})
	return c.payments.Add(c.ctx, c.r, payments.Payment{Invoice: strconv.FormatInt(invoiceID, 10), Amount: phpstr.Float(remaining), Credit: true})
}

func (c *run) runCharges() {
	for _, ch := range c.charges {
		if err := c.chargeOne(ch); err != nil {
			c.log.Warn("cron saved-method charge failed", "invoice", ch.invoice, "error", err)
			c.events.Deliver(c.ctx, c.origin(), bridge.Message{Notify: []bridge.Notify{{Method: "invoicePaymentFailedNotification", UserID: ch.user, ModelID: ch.invoice}}})
			continue
		}
		c.charged++
	}
}

func (c *run) chargeOne(ch charge) error {
	var reference string
	var gatewayID sql.NullInt64
	var extension sql.NullString
	err := c.db.QueryRowContext(c.ctx, `SELECT b.external_reference, e.id, e.extension FROM billing_agreements b
		LEFT JOIN extensions e ON e.id = b.gateway_id AND e.type = 'gateway' AND e.deleted_at IS NULL WHERE b.id = ?`, ch.agreement).Scan(&reference, &gatewayID, &extension)
	if err != nil {
		return err
	}
	if !gatewayID.Valid {
		return errors.New(`Attempt to read property "gateway" on null`)
	}
	var inv gateways.Invoice
	inv.ID, inv.UserID = ch.invoice, ch.user
	if err := c.db.QueryRowContext(c.ctx, `SELECT number, currency_code FROM invoices WHERE id = ?`, ch.invoice).Scan(&inv.Number, &inv.Currency); err != nil {
		return err
	}
	remaining, err := payments.Remaining(c.ctx, c.db, ch.invoice)
	if err != nil {
		return err
	}
	cfg, err := c.settings.For(c.ctx, `App\Models\Gateway`, gatewayID.Int64)
	if err != nil {
		return err
	}
	agreement := gateways.Agreement{ID: ch.agreement, Reference: reference}
	switch extension.String {
	case "Stripe":
		_, err = c.stripe.Charge(c.ctx, c.r, cfg, inv, remaining, agreement, nil)
	case "PayPal":
		_, err = c.paypal.Charge(c.ctx, cfg, inv, remaining, agreement)
	default:
		err = errors.New("saved-method charges for " + extension.String + " are not available in go")
	}
	return err
}

func (c *run) ordersCancelled() (int64, error) {
	ids, err := c.ids(`SELECT s.id FROM services s WHERE s.status = 'pending' AND s.created_at < ?
		AND NOT EXISTS (SELECT 1 FROM invoices i JOIN invoice_items ii ON ii.invoice_id = i.id WHERE ii.reference_type = ? AND ii.reference_id = s.id AND i.status = 'paid')
		ORDER BY s.id`, c.now.AddDate(0, 0, -int(c.setting("cronjob_order_cancel", 7))), serviceMorph)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		s, err := c.service(id)
		if err != nil {
			return 0, err
		}
		if err := c.cancelPendingInvoices(id); err != nil {
			return 0, err
		}
		if err := c.setServiceStatus(s, "cancelled"); err != nil {
			return 0, err
		}
		if err := c.returnStock(s); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), nil
}

func (c *run) upgradeInvoices() (int64, error) {
	rows, err := c.db.QueryContext(c.ctx, `SELECT u.id, u.invoice_id, DATE_FORMAT(s.expires_at, '%Y-%m-%d'), DATE_FORMAT(u.updated_at, '%Y-%m-%d %H:%i:%s')
		FROM service_upgrades u LEFT JOIN services s ON s.id = u.service_id WHERE u.status = 'pending' ORDER BY u.id`)
	if err != nil {
		return 0, err
	}
	type upgrade struct {
		id              int64
		invoice         sql.NullInt64
		expires, update sql.NullString
	}
	var list []upgrade
	for rows.Next() {
		var u upgrade
		if err := rows.Scan(&u.id, &u.invoice, &u.expires, &u.update); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, u)
	}
	rows.Close()
	var number int64
	today := c.now.Format("2006-01-02")
	for _, u := range list {
		var invoiceExists bool
		if u.invoice.Valid {
			if invoiceExists, err = c.exists(`SELECT 1 FROM invoices WHERE id = ?`, u.invoice.Int64); err != nil {
				return number, err
			}
		}
		if !u.expires.Valid || u.expires.String <= today {
			if err := c.cancelUpgrade(u.id, u.update); err != nil {
				return number, err
			}
			if invoiceExists {
				if err := c.cancelInvoice(u.invoice.Int64); err != nil {
					return number, err
				}
			}
			number++
			continue
		}
		if !invoiceExists {
			continue
		}
		price, err := c.pricing.StoredUpgradePrice(c.ctx, u.id)
		if err != nil {
			return number, err
		}
		if _, err := c.db.ExecContext(c.ctx, `UPDATE invoice_items SET price = ?, updated_at = ? WHERE invoice_id = ?`, price, c.stamp(), u.invoice.Int64); err != nil {
			return number, err
		}
		number++
	}
	return number, nil
}

func (c *run) cancelUpgrade(id int64, updated sql.NullString) error {
	tx, err := c.db.BeginTx(c.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(c.ctx, `UPDATE service_upgrades SET status = 'cancelled', updated_at = ? WHERE id = ?`, c.stamp(), id); err != nil {
		return err
	}
	if err := c.audit(tx, audit.Entry{Event: "updated", AuditableType: upgradeMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "status", Value: "pending"}}, New: phpstr.OrderedObject{{Key: "status", Value: "cancelled"}}}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	c.fire(bridge.Event{Model: upgradeMorph, ID: id, Event: "updated", Old: map[string]any{"status": "pending", "updated_at": nullable(updated)}})
	return nil
}

func (c *run) cancelInvoice(id int64) error {
	tx, err := c.db.BeginTx(c.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	var updated sql.NullString
	if err := tx.QueryRowContext(c.ctx, `SELECT status, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM invoices WHERE id = ? FOR UPDATE`, id).Scan(&status, &updated); err != nil {
		return err
	}
	if status == "cancelled" {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(c.ctx, `UPDATE invoices SET status = 'cancelled', updated_at = ? WHERE id = ?`, c.stamp(), id); err != nil {
		return err
	}
	if err := c.audit(tx, audit.Entry{Event: "updated", AuditableType: invoiceMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "status", Value: status}}, New: phpstr.OrderedObject{{Key: "status", Value: "cancelled"}}}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	c.fire(bridge.Event{Model: invoiceMorph, ID: id, Event: "updated", Old: map[string]any{"status": status, "updated_at": nullable(updated)}})
	return nil
}

func (c *run) servicesSuspended() (int64, error) {
	ids, err := c.ids(`SELECT id FROM services WHERE status = 'active' AND expires_at < ? ORDER BY id`, c.now.AddDate(0, 0, -int(c.setting("cronjob_order_suspend", 2))))
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := c.provisioner.Dispatch(c.ctx, "suspendServer", id, true); err != nil {
			return 0, err
		}
		s, err := c.service(id)
		if err != nil {
			return 0, err
		}
		if err := c.setServiceStatus(s, "suspended"); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), nil
}

func (c *run) servicesTerminated() (int64, error) {
	ids, err := c.ids(`SELECT id FROM services WHERE status = 'suspended' AND expires_at < ? ORDER BY id`, c.now.AddDate(0, 0, -int(c.setting("cronjob_order_terminate", 14))))
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := c.provisioner.Dispatch(c.ctx, "terminateServer", id, true); err != nil {
			return 0, err
		}
		s, err := c.service(id)
		if err != nil {
			return 0, err
		}
		if err := c.setServiceStatus(s, "cancelled"); err != nil {
			return 0, err
		}
		if err := c.cancelPendingInvoices(id); err != nil {
			return 0, err
		}
		if err := c.returnStock(s); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), nil
}

func (c *run) ticketsClosed() (int64, error) {
	cutoff := c.now.AddDate(0, 0, -int(c.setting("cronjob_close_ticket", 7)))
	ids, err := c.ids(`SELECT t.id FROM tickets t WHERE t.status = 'replied'
		AND (SELECT m.created_at FROM ticket_messages m WHERE m.ticket_id = t.id ORDER BY m.created_at DESC, m.id DESC LIMIT 1) < ? ORDER BY t.id`, cutoff)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		tx, err := c.db.BeginTx(c.ctx, nil)
		if err != nil {
			return 0, err
		}
		var updated sql.NullString
		if err := tx.QueryRowContext(c.ctx, `SELECT DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM tickets WHERE id = ? FOR UPDATE`, id).Scan(&updated); err != nil {
			tx.Rollback()
			return 0, err
		}
		if _, err := tx.ExecContext(c.ctx, `UPDATE tickets SET status = 'closed', updated_at = ? WHERE id = ?`, c.stamp(), id); err != nil {
			tx.Rollback()
			return 0, err
		}
		if err := c.audit(tx, audit.Entry{Event: "updated", AuditableType: ticketMorph, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "status", Value: "replied"}}, New: phpstr.OrderedObject{{Key: "status", Value: "closed"}}}); err != nil {
			tx.Rollback()
			return 0, err
		}
		if err := tx.Commit(); err != nil {
			return 0, err
		}
		c.fire(bridge.Event{Model: ticketMorph, ID: id, Event: "updated", Old: map[string]any{"status": "replied", "updated_at": nullable(updated)}})
	}
	return int64(len(ids)), nil
}

func (c *run) notificationsDeleted() (int64, error) {
	cutoff := c.now.AddDate(0, 0, -int(c.setting("cronjob_delete_email_logs", 90)))
	res, err := c.db.ExecContext(c.ctx, `DELETE FROM notifications WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (c *run) lastRun() error {
	value := c.stamp().Format("2006-01-02 15:04:05")
	tx, err := c.db.BeginTx(c.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	var old sql.NullString
	err = tx.QueryRowContext(c.ctx, "SELECT id, value FROM settings WHERE `key` = 'last_cron_run' AND settingable_type = ? ORDER BY id LIMIT 1 FOR UPDATE", cronStatMorph).Scan(&id, &old)
	now := c.stamp()
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.ExecContext(c.ctx, "INSERT INTO settings (`key`, settingable_type, value, type, updated_at, created_at) VALUES ('last_cron_run', ?, ?, 'string', ?, ?)", cronStatMorph, value, now, now)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if err := c.audit(tx, audit.Entry{Event: "created", AuditableType: settingMorph, AuditableID: id, New: phpstr.OrderedObject{
			{Key: "key", Value: "last_cron_run"}, {Key: "settingable_type", Value: cronStatMorph}, {Key: "value", Value: value}, {Key: "type", Value: "string"}, {Key: "id", Value: id},
		}}); err != nil {
			return err
		}
	case err != nil:
		return err
	case old.String != value:
		if _, err := tx.ExecContext(c.ctx, `UPDATE settings SET value = ?, type = 'string', updated_at = ? WHERE id = ?`, value, now, id); err != nil {
			return err
		}
		if err := c.audit(tx, audit.Entry{Event: "updated", AuditableType: settingMorph, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "value", Value: nullable(old)}}, New: phpstr.OrderedObject{{Key: "value", Value: value}}}); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	c.events.Deliver(c.ctx, c.origin(), bridge.Message{FlushCache: true})
	return nil
}
