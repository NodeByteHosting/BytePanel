package payments

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/invoicing"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const (
	invoiceMorph     = `App\Models\Invoice`
	transactionMorph = `App\Models\InvoiceTransaction`

	Processing = "processing"
	Succeeded  = "succeeded"
	Failed     = "failed"
	Refunded   = "refunded"
)

var (
	ErrInvoiceNotFound     = errors.New(`No query results for model [App\Models\Invoice].`)
	ErrTransactionNotFound = errors.New(`No query results for model [App\Models\InvoiceTransaction].`)
)

type Recorder struct {
	db       *sql.DB
	settings *settings.Store
	location *time.Location
	events   *bridge.Client
	log      *slog.Logger
	paid     PaidProcessor
}

type PaidProcessor interface {
	Handles(ctx context.Context, invoiceID int64) (bool, error)
	ProcessPaid(ctx context.Context, r *http.Request, invoiceID int64) error
}

func (p *Recorder) WithProcessor(processor PaidProcessor) *Recorder {
	p.paid = processor
	return p
}

func (p *Recorder) AfterPaid(ctx context.Context, r *http.Request, invoiceID int64, events []bridge.Event) ([]bridge.Event, []bridge.Dispatch) {
	if p.paid == nil || invoiceID == 0 {
		return events, nil
	}
	handled, err := p.paid.Handles(ctx, invoiceID)
	if err != nil {
		p.log.Error("checking paid invoice processing", "invoice", invoiceID, "error", err)
		return events, nil
	}
	if !handled {
		return events, nil
	}
	if err := p.paid.ProcessPaid(ctx, r, invoiceID); err != nil {
		p.log.Error("processing paid invoice", "invoice", invoiceID, "error", err)
	}
	kept := make([]bridge.Event, 0, len(events))
	for _, e := range events {
		if e.Model == invoiceMorph && e.ID == invoiceID && e.Event == "updated" {
			continue
		}
		kept = append(kept, e)
	}
	ref := []bridge.Ref{{Model: invoiceMorph, ID: invoiceID}}
	return kept, []bridge.Dispatch{{Event: `App\Events\Invoice\Paid`, Args: ref}, {Event: `App\Events\Invoice\Updated`, Args: ref}}
}

func New(db *sql.DB, store *settings.Store, location *time.Location, events *bridge.Client, log *slog.Logger) *Recorder {
	return &Recorder{db: db, settings: store, location: location, events: events, log: log}
}

type Payment struct {
	Invoice       string
	Gateway       string
	Amount        any
	Fee           any
	TransactionID string
	Status        string
	Credit        bool
	Actor         *int64
}

type pending struct {
	r       *http.Request
	trusted []string
	audits  []audit.Entry
	events  []bridge.Event
	after   []audit.Entry
	paid    int64
	paidLog *audit.Entry
}

func (p *pending) record(tx *sql.Tx, ctx context.Context, loc *time.Location, e audit.Entry) error {
	query, args := audit.Row(p.r, p.trusted, loc, e)
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func Cents(amount int64) any {
	if amount%100 == 0 {
		return amount / 100
	}
	return float64(amount) / 100
}

func phpText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return money.FloatString(t)
	case phpstr.Float:
		return money.FloatString(float64(t))
	case bool:
		if t {
			return "1"
		}
		return ""
	}
	return ""
}

func decimal2(v any) (string, bool) {
	d, err := decimal.NewFromString(phpText(v))
	if err != nil {
		return "", false
	}
	return d.Round(2).StringFixed(2), true
}

func sameDecimal(next, original any) bool {
	if next == nil || original == nil {
		return next == nil && original == nil
	}
	a, aok := decimal2(next)
	b, bok := decimal2(original)
	return aok && bok && a == b
}

func nullable(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func nullableInt(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}

func (p *Recorder) gatewayID(ctx context.Context, tx *sql.Tx, extension string) (any, error) {
	if extension == "" {
		return nil, nil
	}
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM extensions WHERE extension = ? AND type = 'gateway' AND deleted_at IS NULL ORDER BY id LIMIT 1`, extension).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return id, nil
}

func (p *Recorder) Add(ctx context.Context, r *http.Request, pay Payment) error {
	if pay.Status == "" {
		pay.Status = Succeeded
	}
	work := &pending{r: r, trusted: p.settings.Strings(ctx, "trusted_proxies")}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	gateway, err := p.gatewayID(ctx, tx, pay.Gateway)
	if err != nil {
		return err
	}
	var invoiceID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM invoices WHERE id = ? FOR UPDATE`, pay.Invoice).Scan(&invoiceID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvoiceNotFound
	}
	if err != nil {
		return err
	}
	now := time.Now().In(p.location).Truncate(time.Second)

	var transactionID int64
	changed := false
	if pay.TransactionID == "" {
		res, err := tx.ExecContext(ctx, `INSERT INTO invoice_transactions (gateway_id, amount, fee, status, is_credit_transaction, invoice_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			gateway, phpText(pay.Amount), feeValue(pay.Fee), pay.Status, pay.Credit, invoiceID, now, now)
		if err != nil {
			return err
		}
		if transactionID, err = res.LastInsertId(); err != nil {
			return err
		}
		work.events = append(work.events, bridge.Event{Model: transactionMorph, ID: transactionID, Event: "created", UserID: pay.Actor})
		work.after = append(work.after, audit.Entry{Event: "created", AuditableType: transactionMorph, AuditableID: transactionID, New: phpstr.OrderedObject{
			{Key: "gateway_id", Value: gateway}, {Key: "amount", Value: pay.Amount}, {Key: "fee", Value: pay.Fee}, {Key: "status", Value: pay.Status},
			{Key: "is_credit_transaction", Value: pay.Credit}, {Key: "invoice_id", Value: invoiceID}, {Key: "id", Value: transactionID},
		}})
		changed = true
	} else {
		var oldGateway sql.NullInt64
		var oldAmount, oldStatus string
		var oldFee, oldUpdated sql.NullString
		var oldCredit int64
		err := tx.QueryRowContext(ctx, `SELECT id, gateway_id, amount, fee, status, is_credit_transaction, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM invoice_transactions WHERE invoice_id = ? AND transaction_id = ? ORDER BY id LIMIT 1 FOR UPDATE`, invoiceID, pay.TransactionID).
			Scan(&transactionID, &oldGateway, &oldAmount, &oldFee, &oldStatus, &oldCredit, &oldUpdated)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			values := phpstr.OrderedObject{{Key: "transaction_id", Value: pay.TransactionID}, {Key: "gateway_id", Value: gateway}, {Key: "amount", Value: pay.Amount},
				{Key: "status", Value: pay.Status}, {Key: "is_credit_transaction", Value: pay.Credit}}
			if pay.Fee != nil {
				values = append(values, phpstr.KeyValue{Key: "fee", Value: pay.Fee})
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO invoice_transactions (transaction_id, gateway_id, amount, fee, status, is_credit_transaction, invoice_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				pay.TransactionID, gateway, phpText(pay.Amount), feeValue(pay.Fee), pay.Status, pay.Credit, invoiceID, now, now)
			if err != nil {
				return err
			}
			if transactionID, err = res.LastInsertId(); err != nil {
				return err
			}
			values = append(values, phpstr.KeyValue{Key: "invoice_id", Value: invoiceID}, phpstr.KeyValue{Key: "id", Value: transactionID})
			work.events = append(work.events, bridge.Event{Model: transactionMorph, ID: transactionID, Event: "created", UserID: pay.Actor})
			work.after = append(work.after, audit.Entry{Event: "created", AuditableType: transactionMorph, AuditableID: transactionID, New: values})
			changed = true
		case err != nil:
			return err
		case oldStatus == Refunded:
			return tx.Commit()
		default:
			oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
			sets, args := []string{}, []any{}
			old := map[string]any{}
			if nullableInt(oldGateway) != gateway {
				oldValues = append(oldValues, phpstr.KeyValue{Key: "gateway_id", Value: nullableInt(oldGateway)})
				newValues = append(newValues, phpstr.KeyValue{Key: "gateway_id", Value: gateway})
				sets, args = append(sets, "gateway_id = ?"), append(args, gateway)
				old["gateway_id"] = nullableInt(oldGateway)
			}
			if !sameDecimal(pay.Amount, oldAmount) {
				oldValues = append(oldValues, phpstr.KeyValue{Key: "amount", Value: oldAmount})
				newValues = append(newValues, phpstr.KeyValue{Key: "amount", Value: pay.Amount})
				sets, args = append(sets, "amount = ?"), append(args, phpText(pay.Amount))
				old["amount"] = oldAmount
			}
			if pay.Fee != nil && !sameDecimal(pay.Fee, nullable(oldFee)) {
				oldValues = append(oldValues, phpstr.KeyValue{Key: "fee", Value: nullable(oldFee)})
				newValues = append(newValues, phpstr.KeyValue{Key: "fee", Value: pay.Fee})
				sets, args = append(sets, "fee = ?"), append(args, feeValue(pay.Fee))
				old["fee"] = nullable(oldFee)
			}
			if pay.Status != oldStatus {
				oldValues = append(oldValues, phpstr.KeyValue{Key: "status", Value: oldStatus})
				newValues = append(newValues, phpstr.KeyValue{Key: "status", Value: pay.Status})
				sets, args = append(sets, "status = ?"), append(args, pay.Status)
				old["status"] = oldStatus
			}
			oldValues = append(oldValues, phpstr.KeyValue{Key: "is_credit_transaction", Value: oldCredit})
			newValues = append(newValues, phpstr.KeyValue{Key: "is_credit_transaction", Value: pay.Credit})
			sets, args = append(sets, "is_credit_transaction = ?"), append(args, pay.Credit)
			old["is_credit_transaction"] = oldCredit
			if oldUpdated.Valid {
				old["updated_at"] = oldUpdated.String
			}
			sets, args = append(sets, "updated_at = ?"), append(args, now, transactionID)
			if _, err := tx.ExecContext(ctx, "UPDATE invoice_transactions SET "+joinSets(sets)+" WHERE id = ?", args...); err != nil {
				return err
			}
			work.events = append(work.events, bridge.Event{Model: transactionMorph, ID: transactionID, Event: "updated", Old: old, UserID: pay.Actor})
			work.after = append(work.after, audit.Entry{Event: "updated", AuditableType: transactionMorph, AuditableID: transactionID, Old: oldValues, New: newValues})
			changed = true
		}
	}
	if changed {
		if err := p.settle(ctx, tx, work, invoiceID, now, pay.Actor); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	p.finish(ctx, work)
	return nil
}

func (p *Recorder) AddFee(ctx context.Context, r *http.Request, transaction string, fee any) error {
	work := &pending{r: r, trusted: p.settings.Strings(ctx, "trusted_proxies")}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id, invoiceID int64
	var oldFee, oldUpdated sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id, invoice_id, fee, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM invoice_transactions WHERE transaction_id = ? ORDER BY id LIMIT 1 FOR UPDATE`, transaction).
		Scan(&id, &invoiceID, &oldFee, &oldUpdated)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTransactionNotFound
	}
	if err != nil {
		return err
	}
	if sameDecimal(fee, nullable(oldFee)) {
		return tx.Commit()
	}
	now := time.Now().In(p.location).Truncate(time.Second)
	if _, err := tx.ExecContext(ctx, `UPDATE invoice_transactions SET fee = ?, updated_at = ? WHERE id = ?`, feeValue(fee), now, id); err != nil {
		return err
	}
	old := map[string]any{"fee": nullable(oldFee)}
	if oldUpdated.Valid {
		old["updated_at"] = oldUpdated.String
	}
	work.events = append(work.events, bridge.Event{Model: transactionMorph, ID: id, Event: "updated", Old: old})
	work.after = append(work.after, audit.Entry{Event: "updated", AuditableType: transactionMorph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "fee", Value: nullable(oldFee)}}, New: phpstr.OrderedObject{{Key: "fee", Value: fee}}})
	if err := p.settle(ctx, tx, work, invoiceID, now, nil); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	p.finish(ctx, work)
	return nil
}

func feeValue(fee any) any {
	if fee == nil {
		return nil
	}
	return phpText(fee)
}

func joinSets(sets []string) string {
	out := ""
	for i, s := range sets {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

func (p *Recorder) settle(ctx context.Context, tx *sql.Tx, work *pending, invoiceID int64, now time.Time, actor *int64) error {
	var status string
	var number, updated sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT status, number, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM invoices WHERE id = ?`, invoiceID).Scan(&status, &number, &updated); err != nil {
		return err
	}
	remaining, err := Remaining(ctx, tx, invoiceID)
	if err != nil {
		return err
	}
	if remaining > 0 || status == "paid" {
		return nil
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	invoiceOld := map[string]any{"status": status}
	assigned := number.String
	if !number.Valid || number.String == "" {
		record := func(e audit.Entry) error { return work.record(tx, ctx, p.location, e) }
		assigned, err = invoicing.NextNumber(ctx, tx, func(key string) any { value, _ := p.settings.Get(ctx, key); return value }, p.location, record)
		if err != nil {
			return err
		}
		previous := nullable(number)
		oldValues = append(oldValues, phpstr.KeyValue{Key: "number", Value: previous})
		newValues = append(newValues, phpstr.KeyValue{Key: "number", Value: assigned})
		invoiceOld["number"] = previous
	}
	oldValues = append(oldValues, phpstr.KeyValue{Key: "status", Value: status})
	newValues = append(newValues, phpstr.KeyValue{Key: "status", Value: "paid"})
	if _, err := tx.ExecContext(ctx, `UPDATE invoices SET status = 'paid', number = ?, updated_at = ? WHERE id = ?`, assigned, now, invoiceID); err != nil {
		return err
	}
	work.paidLog = &audit.Entry{Event: "updated", AuditableType: invoiceMorph, AuditableID: invoiceID, Old: oldValues, New: newValues}
	if updated.Valid {
		invoiceOld["updated_at"] = updated.String
	}
	work.events = append([]bridge.Event{{Model: invoiceMorph, ID: invoiceID, Event: "updated", Old: invoiceOld, UserID: actor}}, work.events...)
	work.paid = invoiceID
	return nil
}

type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func Remaining(ctx context.Context, tx Querier, invoiceID int64) (float64, error) {
	total := 0.0
	rows, err := tx.QueryContext(ctx, `SELECT price, quantity FROM invoice_items WHERE invoice_id = ? ORDER BY id`, invoiceID)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var price string
		var quantity float64
		if err := rows.Scan(&price, &quantity); err != nil {
			rows.Close()
			return 0, err
		}
		d, _ := decimal.NewFromString(price)
		f, _ := d.Round(2).Float64()
		total += f * quantity
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	paid := 0.0
	rows, err = tx.QueryContext(ctx, `SELECT amount FROM invoice_transactions WHERE invoice_id = ? AND status = 'succeeded' ORDER BY id`, invoiceID)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var amount string
		if err := rows.Scan(&amount); err != nil {
			rows.Close()
			return 0, err
		}
		f, _ := strconv.ParseFloat(amount, 64)
		paid += f
	}
	rows.Close()
	return total - paid, rows.Err()
}

func (p *Recorder) finish(ctx context.Context, work *pending) {
	events, dispatches := p.AfterPaid(ctx, work.r, work.paid, work.events)
	if work.paidLog != nil {
		query, args := audit.Row(work.r, work.trusted, p.location, *work.paidLog)
		if _, err := p.db.ExecContext(ctx, query, args...); err != nil {
			p.log.Error("paid invoice audit failed", "error", err)
		}
	}
	url, ip, agent, method := audit.Origin(work.r, work.trusted)
	p.events.Send(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}, events, dispatches)
	for _, e := range work.after {
		query, args := audit.Row(work.r, work.trusted, p.location, e)
		if _, err := p.db.ExecContext(ctx, query, args...); err != nil {
			p.log.Error("payment audit failed", "error", err)
		}
	}
}
