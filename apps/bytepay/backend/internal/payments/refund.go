package payments

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

const (
	creditMorph   = `App\Models\Credit`
	propertyMorph = `App\Models\Property`
)

type Transaction struct {
	ID        int64
	GatewayID sql.NullInt64
	Extension string
	Gateway   string
	Amount    string
	Reference string
	Credit    bool
}

type RefundEntry struct {
	TransactionID int64  `json:"transaction_id"`
	Amount        string `json:"amount"`
	Method        string `json:"method"`
	Reason        any    `json:"reason"`
}

type RefundResult struct {
	Refunded []RefundEntry `json:"refunded"`
	Manual   []RefundEntry `json:"manual"`
	Clawback any           `json:"credit_clawback"`
}

type Refunder func(ctx context.Context, t Transaction) (string, error)

var refundable = map[string]bool{"Stripe": true, "PayPal": true, "Mollie": true}

func (p *Recorder) SucceededTransactions(ctx context.Context, invoiceID int64) ([]Transaction, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT t.id, t.gateway_id, t.amount, t.transaction_id, t.is_credit_transaction, e.extension, e.name
		FROM invoice_transactions t LEFT JOIN extensions e ON e.id = t.gateway_id AND e.type = 'gateway' AND e.deleted_at IS NULL
		WHERE t.invoice_id = ? AND t.status = 'succeeded' ORDER BY t.id`, invoiceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Transaction
	for rows.Next() {
		var t Transaction
		var reference, extension, name sql.NullString
		if err := rows.Scan(&t.ID, &t.GatewayID, &t.Amount, &reference, &t.Credit, &extension, &name); err != nil {
			return nil, err
		}
		t.Reference, t.Extension, t.Gateway = reference.String, extension.String, name.String
		if !extension.Valid {
			t.GatewayID = sql.NullInt64{}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func Refundable(extension string) bool {
	return refundable[extension]
}

func (p *Recorder) Refund(ctx context.Context, r *http.Request, invoiceID int64, actor *int64, refund Refunder) (*RefundResult, error) {
	var status, currency string
	var owner int64
	if err := p.db.QueryRowContext(ctx, `SELECT status, currency_code, user_id FROM invoices WHERE id = ?`, invoiceID).Scan(&status, &currency, &owner); err != nil {
		return nil, err
	}
	list, err := p.SucceededTransactions(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	result := &RefundResult{Refunded: []RefundEntry{}, Manual: []RefundEntry{}}
	for _, t := range list {
		entry := RefundEntry{TransactionID: t.ID, Amount: t.Amount}
		ok := false
		switch {
		case t.Credit:
			if err := p.returnCredit(ctx, r, invoiceID, owner, currency, t, actor); err != nil {
				return nil, err
			}
			entry.Method, ok = "credit", true
		case !t.GatewayID.Valid:
			entry.Method, entry.Reason = "manual", "Recorded by hand, so there is no payment to refund automatically."
		case !Refundable(t.Extension):
			entry.Method, entry.Reason = t.Gateway, t.Gateway+" can't refund automatically."
		default:
			entry.Method = t.Gateway
			reference, err := refund(ctx, t)
			if err != nil {
				p.log.Error("gateway refund failed", "transaction", t.ID, "error", err)
				entry.Reason = err.Error()
				break
			}
			if err := p.markRefunded(ctx, r, invoiceID, t.ID, actor, func(tx *sql.Tx, work *pending, now time.Time) error {
				if reference == "" {
					return nil
				}
				return p.refundReference(ctx, tx, work, t.ID, reference, now)
			}); err != nil {
				return nil, err
			}
			ok = true
		}
		if ok {
			result.Refunded = append(result.Refunded, entry)
		} else {
			result.Manual = append(result.Manual, entry)
		}
	}
	if status == "paid" && len(result.Refunded) > 0 {
		clawback, err := p.clawBack(ctx, r, invoiceID, owner, currency, actor)
		if err != nil {
			return nil, err
		}
		result.Clawback = clawback
	}
	if len(result.Manual) == 0 && len(result.Refunded) > 0 && status != "cancelled" {
		if err := p.cancelInvoice(ctx, r, invoiceID, actor); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (p *Recorder) begin(ctx context.Context, r *http.Request) (*sql.Tx, *pending, time.Time, error) {
	work := &pending{r: r, trusted: p.settings.Strings(ctx, "trusted_proxies")}
	tx, err := p.db.BeginTx(ctx, nil)
	return tx, work, time.Now().In(p.location).Truncate(time.Second), err
}

func (p *Recorder) updateStatus(ctx context.Context, tx *sql.Tx, work *pending, transactionID int64, status string, actor *int64, now time.Time) error {
	var old string
	var updated sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT status, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM invoice_transactions WHERE id = ? FOR UPDATE`, transactionID).Scan(&old, &updated); err != nil {
		return err
	}
	if old == status {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE invoice_transactions SET status = ?, updated_at = ? WHERE id = ?`, status, now, transactionID); err != nil {
		return err
	}
	previous := map[string]any{"status": old}
	if updated.Valid {
		previous["updated_at"] = updated.String
	}
	work.events = append(work.events, bridge.Event{Model: transactionMorph, ID: transactionID, Event: "updated", Old: previous, UserID: actor})
	work.after = append(work.after, audit.Entry{Event: "updated", AuditableType: transactionMorph, AuditableID: transactionID,
		Old: phpstr.OrderedObject{{Key: "status", Value: old}}, New: phpstr.OrderedObject{{Key: "status", Value: status}}})
	return nil
}

func (p *Recorder) markRefunded(ctx context.Context, r *http.Request, invoiceID, transactionID int64, actor *int64, extra func(*sql.Tx, *pending, time.Time) error) error {
	tx, work, now, err := p.begin(ctx, r)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM invoices WHERE id = ? FOR UPDATE`, invoiceID).Scan(&locked); err != nil {
		return err
	}
	before := len(work.events)
	if err := p.updateStatus(ctx, tx, work, transactionID, Refunded, actor, now); err != nil {
		return err
	}
	if len(work.events) > before {
		if err := p.settle(ctx, tx, work, invoiceID, now, actor); err != nil {
			return err
		}
	}
	if err := p.flushAfter(ctx, tx, work); err != nil {
		return err
	}
	if extra != nil {
		if err := extra(tx, work, now); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	p.fire(ctx, work)
	return nil
}

func (p *Recorder) flushAfter(ctx context.Context, tx *sql.Tx, work *pending) error {
	for _, e := range work.after {
		if err := work.record(tx, ctx, p.location, e); err != nil {
			return err
		}
	}
	work.after = nil
	return nil
}

func (p *Recorder) fire(ctx context.Context, work *pending) {
	events, dispatches := p.AfterPaid(ctx, work.r, work.paid, work.events)
	if work.paidLog != nil {
		query, args := audit.Row(work.r, work.trusted, p.location, *work.paidLog)
		if _, err := p.db.ExecContext(ctx, query, args...); err != nil {
			p.log.Error("paid invoice audit failed", "error", err)
		}
	}
	if len(events) == 0 && len(dispatches) == 0 {
		return
	}
	url, ip, agent, method := audit.Origin(work.r, work.trusted)
	p.events.Send(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}, events, dispatches)
}

func (p *Recorder) refundReference(ctx context.Context, tx *sql.Tx, work *pending, transactionID int64, reference string, now time.Time) error {
	var id int64
	var name, value, updated sql.NullString
	err := tx.QueryRowContext(ctx, "SELECT id, name, value, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM properties WHERE model_type = ? AND model_id = ? AND `key` = 'refund_reference' ORDER BY id LIMIT 1", transactionMorph, transactionID).
		Scan(&id, &name, &value, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		res, err := tx.ExecContext(ctx, "INSERT INTO properties (`key`, name, value, model_id, model_type, created_at, updated_at) VALUES ('refund_reference', 'Refund reference', ?, ?, ?, ?, ?)", reference, transactionID, transactionMorph, now, now)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		work.events = append(work.events, bridge.Event{Model: propertyMorph, ID: id, Event: "created"})
		return work.record(tx, ctx, p.location, audit.Entry{Event: "created", AuditableType: propertyMorph, AuditableID: id, New: phpstr.OrderedObject{
			{Key: "key", Value: "refund_reference"}, {Key: "name", Value: "Refund reference"}, {Key: "value", Value: reference},
			{Key: "model_id", Value: transactionID}, {Key: "model_type", Value: transactionMorph}, {Key: "id", Value: id},
		}})
	}
	if err != nil {
		return err
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	previous := map[string]any{}
	if !name.Valid || name.String != "Refund reference" {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "name", Value: nullable(name)})
		newValues = append(newValues, phpstr.KeyValue{Key: "name", Value: "Refund reference"})
		previous["name"] = nullable(name)
	}
	if !value.Valid || value.String != reference {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "value", Value: nullable(value)})
		newValues = append(newValues, phpstr.KeyValue{Key: "value", Value: reference})
		previous["value"] = nullable(value)
	}
	if len(oldValues) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE properties SET name = 'Refund reference', value = ?, updated_at = ? WHERE id = ?`, reference, now, id); err != nil {
		return err
	}
	if updated.Valid {
		previous["updated_at"] = updated.String
	}
	work.events = append(work.events, bridge.Event{Model: propertyMorph, ID: id, Event: "updated", Old: previous})
	return work.record(tx, ctx, p.location, audit.Entry{Event: "updated", AuditableType: propertyMorph, AuditableID: id, Old: oldValues, New: newValues})
}

func (p *Recorder) creditRow(ctx context.Context, tx *sql.Tx, owner int64, currency string) (int64, sql.NullString, sql.NullString, bool, error) {
	var id int64
	var amount, updated sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT id, amount, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM credits WHERE user_id = ? AND currency_code = ? ORDER BY id LIMIT 1 FOR UPDATE`, owner, currency).Scan(&id, &amount, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, amount, updated, false, nil
	}
	return id, amount, updated, err == nil, err
}

func phpAdd(a, b string) phpstr.Float {
	x, _ := strconv.ParseFloat(a, 64)
	y, _ := strconv.ParseFloat(b, 64)
	return phpstr.Float(x + y)
}

func (p *Recorder) adjustCredit(ctx context.Context, tx *sql.Tx, work *pending, id int64, amount, updated sql.NullString, next phpstr.Float, delta string, now time.Time, actor *int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE credits SET amount = amount + ?, updated_at = ? WHERE id = ?`, delta, now, id); err != nil {
		return err
	}
	previous := map[string]any{"amount": nullable(amount)}
	if updated.Valid {
		previous["updated_at"] = updated.String
	}
	work.events = append(work.events, bridge.Event{Model: creditMorph, ID: id, Event: "updated", Old: previous, UserID: actor})
	return work.record(tx, ctx, p.location, audit.Entry{Event: "updated", AuditableType: creditMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "amount", Value: nullable(amount)}}, New: phpstr.OrderedObject{{Key: "amount", Value: next}}})
}

func (p *Recorder) returnCredit(ctx context.Context, r *http.Request, invoiceID, owner int64, currency string, t Transaction, actor *int64) error {
	tx, work, now, err := p.begin(ctx, r)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id, amount, updated, found, err := p.creditRow(ctx, tx, owner, currency)
	if err != nil {
		return err
	}
	if found {
		if err := p.adjustCredit(ctx, tx, work, id, amount, updated, phpAdd(amount.String, t.Amount), t.Amount, now, actor); err != nil {
			return err
		}
	} else {
		res, err := tx.ExecContext(ctx, `INSERT INTO credits (user_id, currency_code, amount, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, owner, currency, t.Amount, now, now)
		if err != nil {
			return err
		}
		created, err := res.LastInsertId()
		if err != nil {
			return err
		}
		work.events = append(work.events, bridge.Event{Model: creditMorph, ID: created, Event: "created", UserID: actor})
		if err := work.record(tx, ctx, p.location, audit.Entry{Event: "created", AuditableType: creditMorph, AuditableID: created, New: phpstr.OrderedObject{
			{Key: "user_id", Value: owner}, {Key: "currency_code", Value: currency}, {Key: "amount", Value: t.Amount}, {Key: "id", Value: created},
		}}); err != nil {
			return err
		}
	}
	var locked int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM invoices WHERE id = ? FOR UPDATE`, invoiceID).Scan(&locked); err != nil {
		return err
	}
	before := len(work.events)
	if err := p.updateStatus(ctx, tx, work, t.ID, Refunded, actor, now); err != nil {
		return err
	}
	if len(work.events) > before {
		if err := p.settle(ctx, tx, work, invoiceID, now, actor); err != nil {
			return err
		}
	}
	if err := p.flushAfter(ctx, tx, work); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	p.fire(ctx, work)
	return nil
}

func (p *Recorder) clawBack(ctx context.Context, r *http.Request, invoiceID, owner int64, currency string, actor *int64) (any, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT price, quantity FROM invoice_items WHERE invoice_id = ? AND reference_type = ? ORDER BY id`, invoiceID, creditMorph)
	if err != nil {
		return nil, err
	}
	purchased := 0.0
	for rows.Next() {
		var price string
		var quantity float64
		if err := rows.Scan(&price, &quantity); err != nil {
			rows.Close()
			return nil, err
		}
		f, _ := strconv.ParseFloat(price, 64)
		purchased += f * quantity
	}
	rows.Close()
	if purchased <= 0 {
		return nil, nil
	}
	tx, work, now, err := p.begin(ctx, r)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, amount, updated, found, err := p.creditRow(ctx, tx, owner, currency)
	if err != nil {
		return nil, err
	}
	balance := 0.0
	if found {
		balance, _ = strconv.ParseFloat(amount.String, 64)
	}
	taken := math.Min(purchased, balance)
	if taken > 0 {
		delta := "-" + strconv.FormatFloat(taken, 'f', -1, 64)
		if err := p.adjustCredit(ctx, tx, work, id, amount, updated, phpstr.Float(balance-taken), delta, now, actor); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	p.fire(ctx, work)
	return map[string]string{"purchased": strconv.FormatFloat(math.Round(purchased*100)/100, 'f', 2, 64), "removed": strconv.FormatFloat(math.Round(taken*100)/100, 'f', 2, 64)}, nil
}

func (p *Recorder) cancelInvoice(ctx context.Context, r *http.Request, invoiceID int64, actor *int64) error {
	tx, work, now, err := p.begin(ctx, r)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	var updated sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT status, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM invoices WHERE id = ? FOR UPDATE`, invoiceID).Scan(&status, &updated); err != nil {
		return err
	}
	if status == "cancelled" {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE invoices SET status = 'cancelled', updated_at = ? WHERE id = ?`, now, invoiceID); err != nil {
		return err
	}
	if err := work.record(tx, ctx, p.location, audit.Entry{Event: "updated", AuditableType: invoiceMorph, AuditableID: invoiceID,
		Old: phpstr.OrderedObject{{Key: "status", Value: status}}, New: phpstr.OrderedObject{{Key: "status", Value: "cancelled"}}}); err != nil {
		return err
	}
	previous := map[string]any{"status": status}
	if updated.Valid {
		previous["updated_at"] = updated.String
	}
	work.events = append(work.events, bridge.Event{Model: invoiceMorph, ID: invoiceID, Event: "updated", Old: previous, UserID: actor})
	if err := tx.Commit(); err != nil {
		return err
	}
	p.fire(ctx, work)
	return nil
}
