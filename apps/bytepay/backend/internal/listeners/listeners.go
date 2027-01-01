package listeners

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/account"
	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/mail"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/pricing"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const (
	invoiceMorph      = `App\Models\Invoice`
	transactionMorph  = `App\Models\InvoiceTransaction`
	orderMorph        = `App\Models\Order`
	serviceMorph      = `App\Models\Service`
	cancellationMorph = `App\Models\ServiceCancellation`
	upgradeMorph      = `App\Models\ServiceUpgrade`
	ticketMorph       = `App\Models\Ticket`
	messageMorph      = `App\Models\TicketMessage`
	userMorph         = `App\Models\User`
	creditMorph       = `App\Models\Credit`
	notificationMorph = `App\Models\Notification`
	productMorph      = `App\Models\Product`
)

type Provisioner interface {
	Dispatch(ctx context.Context, method string, service int64, notify bool) error
	Handles(ctx context.Context, invoiceID int64) (bool, error)
	ProcessPaid(ctx context.Context, r *http.Request, invoiceID int64) error
}

type Discord interface {
	Notify(ctx context.Context, kind string, id int64)
	Alert(ctx context.Context, name string, id int64, old map[string]any)
}

var alertNames = map[string]string{
	orderMorph + ":created":   "Order Created",
	orderMorph + ":updated":   "Order Updated",
	userMorph + ":created":    "User Created",
	userMorph + ":updated":    "User Updated",
	invoiceMorph + ":created": "Invoice Created",
	invoiceMorph + ":updated": "Invoice Updated",
	ticketMorph + ":created":  "Ticket Created",
	ticketMorph + ":updated":  "Ticket Updated",
	messageMorph + ":created": "Ticket Replied",
	serviceMorph + ":created": "Service Created",
	serviceMorph + ":updated": "Service Updated",
}

type Pusher interface {
	Notify(ctx context.Context, notificationID int64) error
}

type Local struct {
	db           *sql.DB
	settings     *settings.Store
	location     *time.Location
	log          *slog.Logger
	mail         *mail.Notifier
	provisioner  Provisioner
	push         Pusher
	discord      Discord
	verification func(r *http.Request, user int64, email string) string
	flush        func(ctx context.Context) error
}

type Options struct {
	Mail         *mail.Notifier
	Provisioner  Provisioner
	Push         Pusher
	Discord      Discord
	Verification func(r *http.Request, user int64, email string) string
	Flush        func(ctx context.Context) error
}

func New(db *sql.DB, store *settings.Store, location *time.Location, log *slog.Logger, o Options) *Local {
	return &Local{db: db, settings: store, location: location, log: log, mail: o.Mail, provisioner: o.Provisioner, push: o.Push,
		discord: o.Discord, verification: o.Verification, flush: o.Flush}
}

type run struct {
	l       *Local
	ctx     context.Context
	r       *http.Request
	origin  bridge.Context
	after   []func() error
	trusted []string
}

func (l *Local) request(ctx context.Context, origin bridge.Context) *http.Request {
	method := origin.Method
	if method == "" {
		method = http.MethodPost
	}
	target := origin.URL
	if target == "" {
		target = "http://localhost/"
	}
	if origin.IP != "" {
		ctx = reqctx.WithClientIP(ctx, origin.IP)
	}
	if origin.PanelOrigin != "" {
		ctx = reqctx.WithPanelOrigin(ctx, origin.PanelOrigin)
	}
	if origin.Referral != "" {
		ctx = reqctx.WithReferral(ctx, origin.Referral)
	}
	r, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		r, _ = http.NewRequestWithContext(ctx, method, "http://localhost/", nil)
	}
	r.Header.Set("User-Agent", origin.UserAgent)
	return r
}

func (l *Local) Deliver(ctx context.Context, origin bridge.Context, m bridge.Message) error {
	ctx = context.WithoutCancel(ctx)
	r := l.request(ctx, origin)
	x := &run{l: l, ctx: r.Context(), r: r, origin: origin, trusted: l.settings.Strings(ctx, "trusted_proxies")}
	var failures []error
	note := func(err error) {
		if err != nil {
			l.log.Error("local listener failed", "error", err)
			failures = append(failures, err)
		}
	}
	for _, e := range m.Events {
		x.withActor(e.UserID)
		note(x.event(e))
	}
	for _, d := range m.Dispatch {
		note(x.dispatch(d))
	}
	for _, n := range m.Notify {
		note(x.notify(n))
	}
	for _, j := range m.Jobs {
		note(errors.New("job " + jobMethod(j.Job) + " for service " + strconv.FormatInt(j.ServiceID, 10) + " needs a server extension that is not ported to Go yet"))
	}
	if m.FlushCache && l.flush != nil {
		note(l.flush(ctx))
	}
	for _, f := range x.after {
		note(f())
	}
	return errors.Join(failures...)
}

func jobMethod(job string) string {
	switch {
	case strings.HasSuffix(job, `\CreateJob`):
		return "createServer"
	case strings.HasSuffix(job, `\SuspendJob`):
		return "suspendServer"
	case strings.HasSuffix(job, `\UnsuspendJob`):
		return "unsuspendServer"
	case strings.HasSuffix(job, `\TerminateJob`):
		return "terminateServer"
	case strings.HasSuffix(job, `\UpgradeJob`):
		return "upgradeServer"
	}
	return job
}

func (x *run) withActor(user *int64) {
	if user != nil && *user != 0 {
		x.ctx = reqctx.WithUserID(x.ctx, *user)
		x.r = x.r.WithContext(x.ctx)
	}
}

func (x *run) audit(tx *sql.Tx, e audit.Entry) error {
	query, args := audit.Row(x.r, x.trusted, x.l.location, e)
	_, err := tx.ExecContext(x.ctx, query, args...)
	return err
}

func (x *run) now() time.Time {
	return time.Now().In(x.l.location).Truncate(time.Second)
}

func (x *run) event(e bridge.Event) error {
	changed := func(column string) bool { _, ok := e.Old[column]; return ok }
	if name, ok := alertNames[e.Model+":"+e.Event]; ok {
		x.alert(name, e.ID, e.Old)
		if e.Model == invoiceMorph && e.Event == "updated" && changed("status") && x.column("invoices", "status", e.ID) == "paid" {
			x.alert("Invoice Paid", e.ID, nil)
		}
	}
	switch e.Model + ":" + e.Event {
	case invoiceMorph + ":created":
		send := true
		if v, ok := e.Properties["send_create_email"]; ok {
			send = v
		}
		x.after = append(x.after, func() error { return x.invoiceFinalized(e.ID, send) })
	case invoiceMorph + ":updated":
		if changed("status") && x.column("invoices", "status", e.ID) == "paid" {
			if err := x.processPaid(e.ID); err != nil {
				return err
			}
			if err := x.invoicePaid(e.ID); err != nil {
				return err
			}
			x.dm("invoice_paid", e.ID)
		}
	case transactionMorph + ":created", transactionMorph + ":updated":
		return x.transaction(e.ID)
	case orderMorph + ":created":
		send := true
		if v, ok := e.Properties["send_create_email"]; ok {
			send = v
		}
		if err := x.associateAffiliate(e.ID); err != nil {
			return err
		}
		x.after = append(x.after, func() error {
			if !send || x.l.mail == nil {
				return nil
			}
			return x.l.mail.OrderCreated(x.ctx, x.r, e.ID)
		})
	case serviceMorph + ":updated":
		if changed("status") && x.column("services", "status", e.ID) == "suspended" {
			x.dm("service_suspended", e.ID)
		}
	case cancellationMorph + ":created":
		if err := x.cancellation(e.ID); err != nil {
			return err
		}
		if x.l.mail != nil {
			return x.l.mail.CancellationReceived(x.ctx, x.r, e.ID)
		}
	case upgradeMorph + ":updated":
		if x.column("service_upgrades", "status", e.ID) == "completed" {
			service := x.column("service_upgrades", "service_id", e.ID)
			if _, err := x.l.db.ExecContext(x.ctx, "DELETE FROM ext_free_trial_usages WHERE service_id = ? ORDER BY id LIMIT 1", service); err != nil && !missingTable(err) {
				return err
			}
		}
	case messageMorph + ":created":
		return x.ticketMessage(e.ID)
	case ticketMorph + ":updated":
		if changed("status") && x.column("tickets", "status", e.ID) == "closed" {
			x.dm("ticket_closed", e.ID)
		}
	case userMorph + ":created":
		return x.userCreated(e.ID)
	case creditMorph + ":created":
		x.dm("credit_added", e.ID)
	case notificationMorph + ":created":
		if x.l.push != nil {
			return x.l.push.Notify(x.ctx, e.ID)
		}
	}
	return nil
}

func missingTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "doesn't exist")
}

func (x *run) column(table, column string, id int64) string {
	var v sql.NullString
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT `"+column+"` FROM `"+table+"` WHERE id = ?", id).Scan(&v); err != nil {
		return ""
	}
	return v.String
}

func (x *run) dm(kind string, id int64) {
	if x.l.discord != nil {
		x.l.discord.Notify(x.ctx, kind, id)
	}
}

func (x *run) alert(name string, id int64, old map[string]any) {
	if x.l.discord == nil {
		return
	}
	x.after = append(x.after, func() error {
		x.l.discord.Alert(x.ctx, name, id, old)
		return nil
	})
}

func (x *run) dispatch(d bridge.Dispatch) error {
	if len(d.Args) == 0 {
		return nil
	}
	id := d.Args[0].ID
	switch d.Event {
	case `App\Events\Auth\Login`:
		return x.login(id)
	case `App\Events\Invoice\Paid`:
		x.alert("Invoice Paid", id, nil)
		if err := x.invoicePaid(id); err != nil {
			return err
		}
		x.dm("invoice_paid", id)
	case `App\Events\Invoice\Updated`:
		x.alert("Invoice Updated", id, nil)
	}
	return nil
}

func (x *run) notify(n bridge.Notify) error {
	m := x.l.mail
	if m == nil {
		return errors.New("no mailer for " + n.Method)
	}
	switch n.Method {
	case "emailVerificationNotification":
		data := n.Data
		if data["url"] == "" {
			data = x.verificationData(n.UserID)
		}
		return m.UserNotice(x.ctx, x.r, "email_verification", n.UserID, data)
	case "passwordResetNotification":
		return m.UserNotice(x.ctx, x.r, "password_reset", n.UserID, n.Data)
	case "invoiceCreatedNotification":
		return m.InvoiceNotification(x.ctx, x.r, "new_invoice_created", n.ModelID)
	case "invoicePaymentFailedNotification":
		return m.InvoiceNotification(x.ctx, x.r, "invoice_payment_failed", n.ModelID)
	case "serverCreatedNotification":
		return m.ServerNotice(x.ctx, x.r, "new_server_created", n.ModelID, n.Data)
	case "serverSuspendedNotification":
		return m.ServerNotice(x.ctx, x.r, "server_suspended", n.ModelID, n.Data)
	case "serverTerminatedNotification":
		return m.ServerNotice(x.ctx, x.r, "server_terminated", n.ModelID, n.Data)
	}
	return errors.New("unknown notification " + n.Method)
}

func (x *run) verificationData(user int64) map[string]string {
	if x.l.verification == nil {
		return nil
	}
	var email string
	x.l.db.QueryRowContext(x.ctx, "SELECT email FROM users WHERE id = ?", user).Scan(&email)
	if link := x.l.verification(x.r, user, email); link != "" {
		return map[string]string{"url": link}
	}
	return nil
}

func (x *run) invoiceFinalized(id int64, send bool) error {
	x.dm("invoice_created", id)
	if !send || x.l.mail == nil {
		return nil
	}
	return x.l.mail.InvoiceNotification(x.ctx, x.r, "new_invoice_created", id)
}

func (x *run) processPaid(id int64) error {
	if x.l.provisioner == nil {
		return nil
	}
	handled, err := x.l.provisioner.Handles(x.ctx, id)
	if err != nil {
		return err
	}
	if !handled {
		x.l.log.Warn("paid invoice needs processing that Go does not handle yet", "invoice", id)
		return nil
	}
	return x.l.provisioner.ProcessPaid(x.ctx, x.r, id)
}

func (x *run) invoicePaid(id int64) error {
	if err := x.rewardAffiliate(id); err != nil {
		return err
	}
	if err := x.snapshot(id); err != nil {
		return err
	}
	if x.l.mail != nil {
		return x.l.mail.InvoiceNotification(x.ctx, x.r, "invoice_paid", id)
	}
	return nil
}

func (x *run) transaction(id int64) error {
	var invoice int64
	var status string
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT invoice_id, status FROM invoice_transactions WHERE id = ?", id).Scan(&invoice, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	var invoiceStatus, updated string
	var total, paid float64
	err := x.l.db.QueryRowContext(x.ctx, `SELECT i.status, DATE_FORMAT(i.updated_at, '%Y-%m-%d %H:%i:%s'),
		COALESCE((SELECT SUM(price * quantity) FROM invoice_items WHERE invoice_id = i.id), 0),
		COALESCE((SELECT SUM(amount) FROM invoice_transactions WHERE invoice_id = i.id AND status = 'succeeded'), 0)
		FROM invoices i WHERE i.id = ?`, invoice).Scan(&invoiceStatus, &updated, &total, &paid)
	if err != nil {
		return err
	}
	if math.Round((total-paid)*100)/100 <= 0 && invoiceStatus != "paid" {
		tx, err := x.l.db.BeginTx(x.ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(x.ctx, "UPDATE invoices SET status = 'paid', updated_at = ? WHERE id = ?", x.now(), invoice); err != nil {
			return err
		}
		if err := x.audit(tx, audit.Entry{Event: "updated", AuditableType: invoiceMorph, AuditableID: invoice,
			Old: phpstr.OrderedObject{{Key: "status", Value: invoiceStatus}}, New: phpstr.OrderedObject{{Key: "status", Value: "paid"}}}); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		if err := x.event(bridge.Event{Model: invoiceMorph, ID: invoice, Event: "updated", Old: map[string]any{"status": invoiceStatus, "updated_at": updated}}); err != nil {
			return err
		}
	}
	if status == "failed" && x.l.mail != nil {
		return x.l.mail.InvoiceNotification(x.ctx, x.r, "invoice_payment_failed", invoice)
	}
	return nil
}

func (x *run) affiliateByReferral() (int64, int64, bool, error) {
	code := x.origin.Referral
	if code == "" {
		return 0, 0, false, nil
	}
	var id, owner int64
	err := x.l.db.QueryRowContext(x.ctx, "SELECT id, user_id FROM ext_affiliates WHERE code = ? AND enabled = 1 ORDER BY id LIMIT 1", code).Scan(&id, &owner)
	if errors.Is(err, sql.ErrNoRows) || missingTable(err) {
		return 0, 0, false, nil
	}
	return id, owner, err == nil, err
}

func (x *run) associateAffiliate(order int64) error {
	affiliate, owner, ok, err := x.affiliateByReferral()
	if err != nil || !ok {
		return err
	}
	var buyer int64
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT user_id FROM orders WHERE id = ?", order).Scan(&buyer); err != nil {
		return err
	}
	if owner == buyer {
		return nil
	}
	now := x.now()
	_, err = x.l.db.ExecContext(x.ctx, "INSERT INTO ext_affiliate_orders (order_id, affiliate_id, updated_at, created_at) VALUES (?, ?, ?, ?)", order, affiliate, now, now)
	return err
}

func (x *run) userCreated(user int64) error {
	affiliate, _, ok, err := x.affiliateByReferral()
	if err != nil {
		return err
	}
	if ok {
		if _, err := x.l.db.ExecContext(x.ctx, "UPDATE ext_affiliates SET signups = signups + 1, updated_at = ? WHERE id = ?", x.now(), affiliate); err != nil {
			return err
		}
	}
	var verified sql.NullTime
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT email_verified_at FROM users WHERE id = ?", user).Scan(&verified); err != nil {
		return err
	}
	if verified.Valid || x.l.mail == nil {
		return nil
	}
	return x.l.mail.UserNotice(x.ctx, x.r, "email_verification", user, x.verificationData(user))
}

func (x *run) rewardAffiliate(invoice int64) error {
	var refType sql.NullString
	var refID sql.NullInt64
	err := x.l.db.QueryRowContext(x.ctx, "SELECT reference_type, reference_id FROM invoice_items WHERE invoice_id = ? ORDER BY id LIMIT 1", invoice).Scan(&refType, &refID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if refType.String != serviceMorph {
		return nil
	}
	var order sql.NullInt64
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT order_id FROM services WHERE id = ?", refID.Int64).Scan(&order); err != nil || !order.Valid {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	var affiliate, owner int64
	var reward sql.NullString
	err = x.l.db.QueryRowContext(x.ctx, `SELECT a.id, a.user_id, a.reward FROM ext_affiliate_orders o JOIN ext_affiliates a ON a.id = o.affiliate_id WHERE o.order_id = ? ORDER BY o.id LIMIT 1`, order.Int64).Scan(&affiliate, &owner, &reward)
	if errors.Is(err, sql.ErrNoRows) || missingTable(err) {
		return nil
	}
	if err != nil {
		return err
	}
	pct, _ := strconv.ParseFloat(reward.String, 64)
	if pct == 0 {
		cfg, err := x.l.settings.ExtensionSettings(x.ctx, "Affiliates")
		if err != nil {
			return err
		}
		s, _ := settings.PHPString(cfg["default_reward"])
		pct, _ = strconv.ParseFloat(s, 64)
	}
	var currency string
	var total float64
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT currency_code, COALESCE((SELECT SUM(price * quantity) FROM invoice_items WHERE invoice_id = invoices.id), 0) FROM invoices WHERE id = ?", invoice).Scan(&currency, &total); err != nil {
		return err
	}
	amount := total * pct / 100
	var creditID int64
	var current float64
	err = x.l.db.QueryRowContext(x.ctx, "SELECT id, amount FROM credits WHERE user_id = ? AND currency_code = ? ORDER BY id LIMIT 1", owner, currency).Scan(&creditID, &current)
	now := x.now()
	if err == nil {
		_, err = x.l.db.ExecContext(x.ctx, "UPDATE credits SET amount = ?, updated_at = ? WHERE user_id = ? AND currency_code = ?", current+amount, now, owner, currency)
		return err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	tx, err := x.l.db.BeginTx(x.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(x.ctx, "INSERT INTO credits (amount, currency_code, user_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?)", amount, currency, owner, now, now)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	if err := x.audit(tx, audit.Entry{Event: "created", AuditableType: creditMorph, AuditableID: id, New: phpstr.OrderedObject{
		{Key: "amount", Value: phpstr.Float(amount)}, {Key: "currency_code", Value: currency}, {Key: "user_id", Value: owner}, {Key: "id", Value: id},
	}}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	x.dm("credit_added", id)
	return nil
}

func (x *run) snapshot(invoice int64) error {
	if v, ok := x.l.settings.Get(x.ctx, "invoice_snapshot"); ok && !settings.Truthy(v) {
		return nil
	}
	var exists bool
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT EXISTS (SELECT 1 FROM invoice_snapshots WHERE invoice_id = ?)", invoice).Scan(&exists); err != nil || exists {
		return err
	}
	var user int64
	var first, last, email sql.NullString
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT u.id, u.first_name, u.last_name, u.email FROM invoices i JOIN users u ON u.id = i.user_id WHERE i.id = ?", invoice).Scan(&user, &first, &last, &email); err != nil {
		return err
	}
	name := first.String + " " + last.String
	if name == "" {
		name = email.String
	}
	props := phpstr.OrderedObject{}
	rows, err := x.l.db.QueryContext(x.ctx, `SELECT p.key, p.value FROM properties p JOIN custom_properties c ON c.id = p.custom_property_id
		WHERE p.model_type = ? AND p.model_id = ? AND c.show_on_invoice = 1 ORDER BY p.id`, userMorph, user)
	if err != nil {
		return err
	}
	for rows.Next() {
		var key string
		var value sql.NullString
		if err := rows.Scan(&key, &value); err != nil {
			rows.Close()
			return err
		}
		var v any
		if value.Valid {
			v = value.String
		}
		replaced := false
		for i := range props {
			if props[i].Key == key {
				props[i].Value, replaced = v, true
			}
		}
		if !replaced {
			props = append(props, phpstr.KeyValue{Key: key, Value: v})
		}
	}
	rows.Close()
	var encodedProps any = "[]"
	if len(props) > 0 {
		encodedProps = phpstr.JSONEncode(props)
	}
	billTo := x.l.settings.String(x.ctx, "bill_to_text", x.l.settings.String(x.ctx, "company_name", ""))
	var billValue any = billTo
	if v, ok := x.l.settings.Get(x.ctx, "bill_to_text"); ok && v == nil {
		billValue = nil
	}
	tax, err := pricing.UserTax(x.ctx, x.l.db, user)
	if err != nil {
		return err
	}
	var taxName, taxRate, taxCountry any
	if tax != nil {
		taxName, taxRate, taxCountry = tax.Name, tax.RateRaw, tax.Country
	}
	now := x.now()
	_, err = x.l.db.ExecContext(x.ctx, "INSERT INTO invoice_snapshots (name, properties, bill_to, tax_name, tax_rate, tax_country, invoice_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		name, encodedProps, billValue, taxName, taxRate, taxCountry, invoice, now, now)
	return err
}

func (x *run) cancellation(id int64) error {
	var service int64
	var kind string
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT service_id, type FROM service_cancellations WHERE id = ?", id).Scan(&service, &kind); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if kind != "immediate" {
		return nil
	}
	var status string
	var product, quantity int64
	var updated sql.NullString
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT status, product_id, quantity, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM services WHERE id = ?", service).Scan(&status, &product, &quantity, &updated); err != nil {
		return err
	}
	if (status == "active" || status == "suspended") && x.l.provisioner != nil {
		if err := x.l.provisioner.Dispatch(x.ctx, "terminateServer", service, true); err != nil {
			return err
		}
	}
	tx, err := x.l.db.BeginTx(x.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := x.now()
	if status != "cancelled" {
		if _, err := tx.ExecContext(x.ctx, "UPDATE services SET status = 'cancelled', updated_at = ? WHERE id = ?", now, service); err != nil {
			return err
		}
		if err := x.audit(tx, audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: service,
			Old: phpstr.OrderedObject{{Key: "status", Value: status}}, New: phpstr.OrderedObject{{Key: "status", Value: "cancelled"}}}); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(x.ctx, `UPDATE invoices i JOIN invoice_items ii ON ii.invoice_id = i.id SET i.status = 'cancelled', i.updated_at = ?
		WHERE ii.reference_type = ? AND ii.reference_id = ? AND i.status = 'pending'`, now, serviceMorph, service); err != nil {
		return err
	}
	var stock sql.NullInt64
	if err := tx.QueryRowContext(x.ctx, "SELECT stock FROM products WHERE id = ? FOR UPDATE", product).Scan(&stock); err != nil {
		return err
	}
	if stock.Valid && stock.Int64 != 0 {
		if _, err := tx.ExecContext(x.ctx, "UPDATE products SET stock = stock + ?, updated_at = ? WHERE id = ?", quantity, now, product); err != nil {
			return err
		}
		if err := x.audit(tx, audit.Entry{Event: "updated", AuditableType: productMorph, AuditableID: product,
			Old: phpstr.OrderedObject{{Key: "stock", Value: stock.Int64}}, New: phpstr.OrderedObject{{Key: "stock", Value: stock.Int64 + quantity}}}); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if status != "cancelled" {
		return x.event(bridge.Event{Model: serviceMorph, ID: service, Event: "updated", Old: map[string]any{"status": status, "updated_at": updated.String}})
	}
	return nil
}

func (x *run) ticketMessage(id int64) error {
	var ticket, author int64
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT ticket_id, user_id FROM ticket_messages WHERE id = ?", id).Scan(&ticket, &author); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	var owner int64
	var status string
	if err := x.l.db.QueryRowContext(x.ctx, "SELECT user_id, status FROM tickets WHERE id = ?", ticket).Scan(&owner, &status); err != nil {
		return err
	}
	if owner != author {
		x.dm("ticket_reply", id)
	}
	target := "open"
	if owner != author {
		target = "replied"
	}
	if status != target {
		tx, err := x.l.db.BeginTx(x.ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(x.ctx, "UPDATE tickets SET status = ?, updated_at = ? WHERE id = ?", target, x.now(), ticket); err != nil {
			return err
		}
		if err := x.audit(tx, audit.Entry{Event: "updated", AuditableType: ticketMorph, AuditableID: ticket,
			Old: phpstr.OrderedObject{{Key: "status", Value: status}}, New: phpstr.OrderedObject{{Key: "status", Value: target}}}); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	if x.l.mail == nil {
		return nil
	}
	if owner != author {
		return x.l.mail.TicketMessage(x.ctx, x.r, owner, id)
	}
	return x.l.mail.StaffTicketMessage(x.ctx, x.r, id)
}

func (x *run) login(user int64) error {
	ip := reqctx.ClientIP(x.ctx)
	var id int64
	err := x.l.db.QueryRowContext(x.ctx, "SELECT id FROM user_authentication_logs WHERE user_id = ? AND ip_address = ? ORDER BY id LIMIT 1", user, ip).Scan(&id)
	now := x.now()
	if err == nil {
		_, err = x.l.db.ExecContext(x.ctx, "UPDATE user_authentication_logs SET last_used_at = ?, updated_at = ? WHERE id = ?", now, now, id)
		return err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := x.l.db.ExecContext(x.ctx, "INSERT INTO user_authentication_logs (user_id, ip_address, updated_at, created_at) VALUES (?, ?, ?, ?)", user, ip, now, now); err != nil {
		return err
	}
	if x.l.mail == nil {
		return nil
	}
	return x.l.mail.LoginDetected(x.ctx, x.r, user, map[string]string{
		"ip": ip, "device": account.FormattedDevice(x.r.UserAgent()), "time": time.Now().In(x.l.location).Format("2006-01-02 15:04:05"),
	})
}
