package account

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/fraud"
	"nodebytehosting/bytepay-backend/internal/invoicing"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	invoiceMorph     = `App\Models\Invoice`
	invoiceItemMorph = `App\Models\InvoiceItem`
)

var phpNumeric = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?[ \t\n\r\v\f]*$`)

func (h *Handlers) WithFraud(screener *fraud.Screener) *Handlers {
	h.fraud = screener
	return h
}

func (h *Handlers) settingFloat(r *http.Request, key string) float64 {
	v, _ := h.settings.Get(r.Context(), key)
	s, _ := settings.PHPString(v)
	f, _ := strconv.ParseFloat(depositNumber(s), 64)
	return f
}

func depositNumber(s string) string {
	s = strings.TrimLeft(s, " \t\n\r\v\f")
	end := 0
	if end < len(s) && (s[end] == '+' || s[end] == '-') {
		end++
	}
	digits := false
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || s[end] == '.') {
		end++
		digits = true
	}
	if !digits {
		return "0"
	}
	return s[:end]
}

func phpFloatString(f float64) string {
	return strconv.FormatFloat(f, 'G', 14, 64)
}

func depositError(w http.ResponseWriter, message string) {
	laravel.WriteError(w, http.StatusUnprocessableEntity, message, "deposit_unavailable")
}

func (h *Handlers) DepositCredit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.fraud == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	minimum, maximum := h.settingFloat(r, "credits_minimum_deposit"), h.settingFloat(r, "credits_maximum_deposit")

	currencyValue, _ := laravel.Field(input, "currency")
	currency := phpText(currencyValue)
	if currencyValue == nil {
		errs.Add("currency", "required", nil)
	} else {
		var exists bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM currencies WHERE code = ?)`, currency).Scan(&exists); err != nil {
			h.fail(w, err)
			return
		}
		if !exists {
			errs.Add("currency", "exists", nil)
		}
	}
	amountValue, _ := laravel.Field(input, "amount")
	var amount float64

	switch v := amountValue.(type) {
	case nil:
		errs.Add("amount", "required", nil)
	case json.Number:
		amount, _ = v.Float64()

	case string:
		if phpNumeric.MatchString(v) {
			amount, _ = strconv.ParseFloat(strings.TrimSpace(v), 64)

		} else {
			errs.Add("amount", "numeric", nil)
			amount = float64(utf8.RuneCountInString(v))
		}
	default:
		reqctx.ToLaravel(w, r)
		return
	}
	measured := amountValue != nil
	if measured && amount < minimum {
		errs.Add("amount", "min.numeric", map[string]string{"min": phpFloatString(minimum)})
	}
	if measured && amount > maximum {
		errs.Add("amount", "max.numeric", map[string]string{"max": phpFloatString(maximum)})
	}
	checksumValue, _ := laravel.Field(input, "flp_checksum")
	checksum, isString := checksumValue.(string)
	switch {
	case checksumValue == nil:
	case !isString:
		errs.Add("flp_checksum", "string", nil)
	case len([]rune(checksum)) > 255:
		errs.Add("flp_checksum", "max.string", map[string]string{"max": "255"})
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	check, err := h.fraud.ScreenCredit(ctx, user, reqctx.ClientIP(ctx), amount, currency, checksum)
	if err != nil {
		h.fail(w, err)
		return
	}
	if check != nil && check.Status != fraud.Approve {
		laravel.WriteError(w, http.StatusUnprocessableEntity, fraud.DeclinedMessage, "deposit_declined")
		return
	}
	enabled, _ := h.settings.Get(ctx, "credits_enabled")
	if !settings.Truthy(enabled) {
		depositError(w, lang.T(ctx, "Account credit is not available.", nil))
		return
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT id FROM invoices WHERE user_id = ? FOR UPDATE`, user); err != nil {
		h.fail(w, err)
		return
	}
	var balance float64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM (SELECT amount FROM credits WHERE user_id = ? AND currency_code = ? FOR UPDATE) c`, user, currency).Scan(&balance); err != nil {
		h.fail(w, err)
		return
	}
	if balance+amount > h.settingFloat(r, "credits_maximum_credit") {
		depositError(w, lang.T(ctx, "You cannot exceed the maximum credits allowed.", nil))
		return
	}
	var pending bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoices i WHERE i.user_id = ? AND i.status = 'pending' AND EXISTS (SELECT 1 FROM invoice_items it WHERE it.invoice_id = i.id AND it.reference_type = ?))`, user, creditMorph).Scan(&pending); err != nil {
		h.fail(w, err)
		return
	}
	if pending {
		depositError(w, lang.T(ctx, "You have an unpaid invoice for credits. Please pay the invoice before adding more credits.", nil))
		return
	}

	trusted := h.settings.Strings(ctx, "trusted_proxies")
	record := func(e audit.Entry) error {
		query, args := audit.Row(r, trusted, h.location, e)
		_, err := tx.ExecContext(ctx, query, args...)
		return err
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	due := now.Format("2006-01-02 15:04:05")
	values := phpstr.OrderedObject{{Key: "user_id", Value: user}, {Key: "currency_code", Value: currency}, {Key: "due_at", Value: due}}
	var number any
	if proforma, _ := h.settings.Get(ctx, "invoice_proforma"); !settings.Truthy(proforma) {
		n, err := invoicing.NextNumber(ctx, tx, func(key string) any { v, _ := h.settings.Get(ctx, key); return v }, h.location, record)
		if err != nil {
			h.fail(w, err)
			return
		}
		number = n
		values = append(values, phpstr.KeyValue{Key: "number", Value: n})
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO invoices (user_id, currency_code, due_at, number, status, updated_at, created_at) VALUES (?, ?, ?, ?, 'pending', ?, ?)`, user, currency, due, number, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	invoiceID, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := record(audit.Entry{Event: "created", AuditableType: invoiceMorph, AuditableID: invoiceID, New: append(values, phpstr.KeyValue{Key: "id", Value: invoiceID})}); err != nil {
		h.fail(w, err)
		return
	}
	description := lang.T(ctx, "account.credit_deposit", map[string]string{"currency": currency})
	res, err = tx.ExecContext(ctx, `INSERT INTO invoice_items (description, quantity, price, reference_type, invoice_id, updated_at, created_at) VALUES (?, 1, ?, ?, ?, ?, ?)`, description, amount, creditMorph, invoiceID, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	itemID, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := record(audit.Entry{Event: "created", AuditableType: invoiceItemMorph, AuditableID: itemID, New: phpstr.OrderedObject{
		{Key: "description", Value: description}, {Key: "quantity", Value: int64(1)}, {Key: "price", Value: phpstr.Float(amount)},
		{Key: "reference_type", Value: creditMorph}, {Key: "invoice_id", Value: invoiceID}, {Key: "id", Value: itemID},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	link, ip, agent, method := audit.Origin(r, trusted)
	h.events.Fire(ctx, bridge.Context{URL: link, IP: ip, UserAgent: agent, Method: method},
		bridge.Event{Model: invoiceMorph, ID: invoiceID, Event: "created", UserID: &user},
		bridge.Event{Model: invoiceItemMorph, ID: itemID, Event: "created", UserID: &user})
	laravel.WriteJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"invoice_id": invoiceID}})
}
