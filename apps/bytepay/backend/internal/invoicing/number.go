package invoicing

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

const settingMorph = `App\Models\Setting`

var leadingInt = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?[0-9]+`)

type Settings func(key string) any

type Auditor func(audit.Entry) error

func phpInt(value any) (int64, bool) {
	switch v := value.(type) {
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(leadingInt.FindString(v)), 10, 64)
		return n, err == nil
	case int64:
		return v, true
	case float64:
		return int64(v), true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func NextNumber(ctx context.Context, tx *sql.Tx, setting Settings, loc *time.Location, record Auditor) (string, error) {
	var settingID int64
	var raw sql.NullString
	err := tx.QueryRowContext(ctx, "SELECT id, value FROM settings WHERE `key` = 'invoice_number' ORDER BY id LIMIT 1 FOR UPDATE").Scan(&settingID, &raw)
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}
	found := err == nil
	number, _ := phpInt(raw.String)
	padding := 1
	if p, ok := phpInt(setting("invoice_number_padding")); ok {
		padding = int(p)
	}
	format := "{number}"
	if f, ok := setting("invoice_number_format").(string); ok {
		format = f
	}
	now := time.Now().In(loc)
	var formatted string
	for {
		number++
		digits := strconv.FormatInt(number, 10)
		for len(digits) < padding {
			digits = "0" + digits
		}
		formatted = strings.NewReplacer("{number}", digits, "{year}", now.Format("2006"), "{month}", now.Format("01"), "{day}", now.Format("02")).Replace(format)
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoices WHERE number = ?)`, formatted).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			break
		}
	}
	stamp := now.Truncate(time.Second)
	if found {
		if raw.String == strconv.FormatInt(number, 10) {
			return formatted, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE settings SET value = ?, updated_at = ? WHERE id = ?`, number, stamp, settingID); err != nil {
			return "", err
		}
		var old any
		if raw.Valid {
			old = raw.String
		}
		return formatted, record(audit.Entry{Event: "updated", AuditableType: settingMorph, AuditableID: settingID,
			Old: phpstr.OrderedObject{{Key: "value", Value: old}}, New: phpstr.OrderedObject{{Key: "value", Value: number}}})
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO settings (`key`, value, updated_at, created_at) VALUES ('invoice_number', ?, ?, ?)", number, stamp, stamp)
	if err != nil {
		return "", err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return "", err
	}
	return formatted, record(audit.Entry{Event: "created", AuditableType: settingMorph, AuditableID: id,
		New: phpstr.OrderedObject{{Key: "key", Value: "invoice_number"}, {Key: "value", Value: number}, {Key: "id", Value: id}}})
}
