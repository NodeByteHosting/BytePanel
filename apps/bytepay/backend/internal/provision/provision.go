package provision

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/jobs"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const (
	serviceMorph = `App\Models\Service`
	upgradeMorph = `App\Models\ServiceUpgrade`
	creditMorph  = `App\Models\Credit`
	userMorph    = `App\Models\User`
)

type job struct {
	Service int64 `json:"service_id"`
	Notify  bool  `json:"notify"`
}

var jobKinds = []struct {
	kind, display, method, notice string
}{
	{"server.create", `App\Jobs\Server\CreateJob`, "createServer", "serverCreatedNotification"},
	{"server.suspend", `App\Jobs\Server\SuspendJob`, "suspendServer", "serverSuspendedNotification"},
	{"server.unsuspend", `App\Jobs\Server\UnsuspendJob`, "unsuspendServer", ""},
	{"server.terminate", `App\Jobs\Server\TerminateJob`, "terminateServer", "serverTerminatedNotification"},
	{"server.upgrade", `App\Jobs\Server\UpgradeJob`, "upgradeServer", ""},
}

type Provisioner struct {
	db        *sql.DB
	settings  *settings.Store
	location  *time.Location
	events    *bridge.Client
	lifecycle *servers.Lifecycle
	queue     *jobs.Queue
	log       *slog.Logger
	pricing   Pricing
}

func New(db *sql.DB, store *settings.Store, location *time.Location, events *bridge.Client, lifecycle *servers.Lifecycle, queue *jobs.Queue, log *slog.Logger) *Provisioner {
	p := &Provisioner{db: db, settings: store, location: location, events: events, lifecycle: lifecycle, queue: queue, log: log}
	for _, k := range jobKinds {
		k := k
		queue.Register(k.kind, k.display, func(ctx context.Context, payload json.RawMessage) error {
			var j job
			if err := json.Unmarshal(payload, &j); err != nil {
				return err
			}
			return p.run(ctx, j, k.method, k.notice)
		})
	}
	return p
}

func (p *Provisioner) Now() time.Time {
	return time.Now().In(p.location).Truncate(time.Second)
}

func (p *Provisioner) Audit(ctx context.Context, r *http.Request, tx *sql.Tx, entry audit.Entry) error {
	query, args := audit.Row(r, p.settings.Strings(ctx, "trusted_proxies"), p.location, entry)
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func (p *Provisioner) origin(ctx context.Context, r *http.Request) bridge.Context {
	link, ip, agent, method := audit.Origin(r, p.settings.Strings(ctx, "trusted_proxies"))
	return bridge.Context{URL: link, IP: ip, UserAgent: agent, Method: method}
}

func (p *Provisioner) Fire(ctx context.Context, r *http.Request, events ...bridge.Event) {
	p.events.Fire(ctx, p.origin(ctx, r), events...)
}

func consoleRequest(ctx context.Context) *http.Request {
	r, _ := http.NewRequestWithContext(reqctx.WithClientIP(reqctx.WithConsole(ctx), "127.0.0.1"), http.MethodGet, "http://localhost/", nil)
	return r
}

func (p *Provisioner) request(ctx context.Context) *http.Request {
	if r := reqctx.Request(ctx); r != nil {
		return r
	}
	return consoleRequest(ctx)
}

func (p *Provisioner) run(ctx context.Context, j job, method, notice string) error {
	r := p.request(ctx)
	s, err := p.lifecycle.Load(ctx, j.Service)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New(`No query results for model [App\Models\Service] ` + strconv.FormatInt(j.Service, 10))
	}
	if err != nil {
		return err
	}
	data, err := p.lifecycle.Run(ctx, r, p, s, method)
	if errors.Is(err, servers.ErrNotPorted) {
		display := ""
		for _, k := range jobKinds {
			if k.method == method {
				display = k.display
			}
		}
		return p.events.Submit(ctx, p.origin(ctx, r), bridge.Message{Jobs: []bridge.Job{{Job: display, ServiceID: s.ID, Notify: j.Notify}}})
	}
	if err != nil && !errors.Is(err, servers.ErrNoServer) {
		return err
	}
	if notice != "" && j.Notify {
		p.events.Deliver(ctx, p.origin(ctx, r), bridge.Message{Notify: []bridge.Notify{{Method: notice, UserID: s.UserID, ModelID: s.ID, Data: notifyData(data)}}})
	}
	return nil
}

func notifyData(data map[string]any) map[string]string {
	out := map[string]string{}
	for key, value := range data {
		switch v := value.(type) {
		case nil, map[string]any, []any, phpstr.OrderedObject:
			continue
		case interface{ String() string }:
			out[key] = v.String()
		default:
			s, _ := settings.PHPString(value)
			out[key] = s
		}
	}
	return out
}

func (p *Provisioner) Dispatch(ctx context.Context, method string, service int64, notify bool) error {
	for _, k := range jobKinds {
		if k.method == method {
			return p.queue.Dispatch(ctx, k.kind, job{Service: service, Notify: notify})
		}
	}
	return errors.New("unknown provisioning job " + method)
}

type item struct {
	kind      sql.NullString
	reference sql.NullInt64
	price     string
}

func (p *Provisioner) items(ctx context.Context, invoiceID int64) ([]item, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT reference_type, reference_id, price FROM invoice_items WHERE invoice_id = ? ORDER BY id`, invoiceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.kind, &it.reference, &it.price); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (p *Provisioner) Handles(ctx context.Context, invoiceID int64) (bool, error) {
	return p.pricing != nil, nil
}

func (p *Provisioner) ProcessPaid(ctx context.Context, r *http.Request, invoiceID int64) error {
	list, err := p.items(ctx, invoiceID)
	if err != nil {
		return err
	}
	var owner int64
	var currency string
	if err := p.db.QueryRowContext(ctx, `SELECT user_id, currency_code FROM invoices WHERE id = ?`, invoiceID).Scan(&owner, &currency); err != nil {
		return err
	}
	jobCtx := reqctx.WithRequest(ctx, r)
	for _, it := range list {
		switch it.kind.String {
		case serviceMorph:
			if err := p.renew(jobCtx, r, it.reference.Int64); err != nil {
				return err
			}
		case upgradeMorph:
			if err := p.upgrade(ctx, r, it.reference.Int64); err != nil {
				return err
			}
		case creditMorph:
			if err := p.addCredit(ctx, r, owner, currency, it.price); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *Provisioner) renew(ctx context.Context, r *http.Request, id int64) error {
	var status, planType string
	var expires, updated sql.NullString
	var fraudHold sql.NullBool
	var period sql.NullInt64
	var unit sql.NullString
	var server sql.NullInt64
	err := p.db.QueryRowContext(ctx, `SELECT s.status, DATE_FORMAT(s.expires_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(s.updated_at, '%Y-%m-%d %H:%i:%s'), o.fraud_hold,
		pl.type, pl.billing_period, pl.billing_unit, e.id
		FROM services s JOIN plans pl ON pl.id = s.plan_id JOIN products pr ON pr.id = s.product_id
		LEFT JOIN orders o ON o.id = s.order_id
		LEFT JOIN extensions e ON e.id = pr.server_id AND e.type = 'server' AND e.deleted_at IS NULL
		WHERE s.id = ?`, id).Scan(&status, &expires, &updated, &fraudHold, &planType, &period, &unit, &server)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status == "pending" && fraudHold.Valid && fraudHold.Bool {
		return nil
	}
	if server.Valid {
		switch status {
		case "suspended":
			if err := p.Dispatch(ctx, "unsuspendServer", id, true); err != nil {
				return err
			}
		case "pending":
			if err := p.Dispatch(ctx, "createServer", id, true); err != nil {
				return err
			}
		}
	}
	var next any
	if planType != "one-time" && planType != "free" {
		base := p.Now()
		if expires.Valid && status == "active" {
			if t, err := time.ParseInLocation("2006-01-02", expires.String[:10], p.location); err == nil {
				base = t
			}
		}
		next = advance(base, unit.String, int(period.Int64)).Format("2006-01-02 15:04:05")
	}
	var previous any
	if expires.Valid {
		previous = expires.String
	}

	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current string
	var currentExpires sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT status, DATE_FORMAT(expires_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM services WHERE id = ? FOR UPDATE`, id).
		Scan(&current, &currentExpires, &updated); err != nil {
		return err
	}
	if currentExpires.Valid {
		previous = currentExpires.String
	} else {
		previous = nil
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	old := map[string]any{}
	if current != "active" {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "status", Value: current})
		newValues = append(newValues, phpstr.KeyValue{Key: "status", Value: "active"})
		old["status"] = current
	}
	if previous != next {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "expires_at", Value: previous})
		newValues = append(newValues, phpstr.KeyValue{Key: "expires_at", Value: next})
		old["expires_at"] = previous
	}
	if len(oldValues) == 0 {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE services SET status = 'active', expires_at = ?, updated_at = ? WHERE id = ?`, next, p.Now(), id); err != nil {
		return err
	}
	if err := p.Audit(ctx, r, tx, audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if updated.Valid {
		old["updated_at"] = updated.String
	}
	p.Fire(ctx, r, bridge.Event{Model: serviceMorph, ID: id, Event: "updated", Old: old})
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
	case "hour":
		return t.Add(time.Duration(n) * time.Hour)
	case "minute":
		return t.Add(time.Duration(n) * time.Minute)
	}
	return t
}

func (p *Provisioner) addCredit(ctx context.Context, r *http.Request, owner int64, currency, price string) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id = ? FOR UPDATE`, owner).Scan(&locked); err != nil {
		return err
	}
	now := p.Now()
	var id int64
	var amount, updated sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id, amount, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM credits WHERE user_id = ? AND currency_code = ? ORDER BY id LIMIT 1 FOR UPDATE`, owner, currency).
		Scan(&id, &amount, &updated)
	var event bridge.Event
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.ExecContext(ctx, `INSERT INTO credits (currency_code, amount, user_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, currency, price, owner, now, now)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if err := p.Audit(ctx, r, tx, audit.Entry{Event: "created", AuditableType: creditMorph, AuditableID: id, New: phpstr.OrderedObject{
			{Key: "currency_code", Value: currency}, {Key: "amount", Value: price}, {Key: "user_id", Value: owner}, {Key: "id", Value: id},
		}}); err != nil {
			return err
		}
		event = bridge.Event{Model: creditMorph, ID: id, Event: "created"}
	case err != nil:
		return err
	default:
		a, _ := strconv.ParseFloat(amount.String, 64)
		b, _ := strconv.ParseFloat(price, 64)
		if _, err := tx.ExecContext(ctx, `UPDATE credits SET amount = amount + ?, updated_at = ? WHERE id = ?`, price, now, id); err != nil {
			return err
		}
		if err := p.Audit(ctx, r, tx, audit.Entry{Event: "updated", AuditableType: creditMorph, AuditableID: id,
			Old: phpstr.OrderedObject{{Key: "amount", Value: amount.String}}, New: phpstr.OrderedObject{{Key: "amount", Value: phpstr.Float(a + b)}}}); err != nil {
			return err
		}
		previous := map[string]any{"amount": amount.String}
		if updated.Valid {
			previous["updated_at"] = updated.String
		}
		event = bridge.Event{Model: creditMorph, ID: id, Event: "updated", Old: previous}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	p.Fire(ctx, r, event)
	return nil
}

func (p *Provisioner) Renew(ctx context.Context, r *http.Request, id int64) error {
	return p.renew(reqctx.WithRequest(ctx, r), r, id)
}

func ConsoleRequest(ctx context.Context) *http.Request {
	return consoleRequest(reqctx.WithConsoleAudits(ctx))
}

func withRequest(ctx context.Context, r *http.Request) context.Context {
	return reqctx.WithRequest(ctx, r)
}
