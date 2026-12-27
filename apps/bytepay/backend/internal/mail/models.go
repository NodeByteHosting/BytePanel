package mail

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/blade"
	"nodebytehosting/bytepay-backend/internal/money"
)

type relation struct {
	kind    string
	table   string
	foreign string
	order   string
	where   string
}

type schema struct {
	morph     string
	booleans  map[string]bool
	dates     map[string]bool
	relations map[string]relation
	accessors map[string]func(*Record) (any, error)
}

var schemas = map[string]*schema{}

func define(table string, s *schema) {
	if s.booleans == nil {
		s.booleans = map[string]bool{}
	}
	if s.dates == nil {
		s.dates = map[string]bool{}
	}
	if s.relations == nil {
		s.relations = map[string]relation{}
	}
	if s.accessors == nil {
		s.accessors = map[string]func(*Record) (any, error){}
	}
	schemas[table] = s
}

type Loader struct {
	ctx      context.Context
	db       *sql.DB
	location *time.Location
	err      error
	cache    map[string]*Record
}

func NewLoader(ctx context.Context, db *sql.DB, location *time.Location) *Loader {
	return &Loader{ctx: ctx, db: db, location: location, cache: map[string]*Record{}}
}

func (l *Loader) Err() error { return l.err }

func (l *Loader) note(err error) {
	if err != nil && l.err == nil {
		l.err = err
	}
}

type Record struct {
	loader *Loader
	table  string
	row    map[string]any
	loaded map[string]any
}

func (l *Loader) scan(rows *sql.Rows, table string) ([]*Record, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	s := schemas[table]
	var out []*Record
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
			row[col] = l.convert(values[i], types[i].DatabaseTypeName(), s, col)
		}
		out = append(out, &Record{loader: l, table: table, row: row, loaded: map[string]any{}})
	}
	return out, rows.Err()
}

func (l *Loader) convert(v any, dbType string, s *schema, col string) any {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case time.Time:
		return blade.Date{Time: t.In(l.location)}
	case []byte:
		v = string(t)
	}
	text, _ := v.(string)
	switch strings.ToUpper(dbType) {
	case "INT", "BIGINT", "TINYINT", "SMALLINT", "MEDIUMINT", "UNSIGNED BIGINT", "UNSIGNED INT", "UNSIGNED TINYINT":
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			if s != nil && s.booleans[col] {
				return n != 0
			}
			return n
		}
	case "DATE", "DATETIME", "TIMESTAMP":
		layout := "2006-01-02 15:04:05"
		if len(text) == 10 {
			layout = "2006-01-02"
		}
		if t, err := time.ParseInLocation(layout, text, l.location); err == nil {
			return blade.Date{Time: t}
		}
	}
	if s != nil && s.dates[col] && text != "" {
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", text, l.location); err == nil {
			return blade.Date{Time: t}
		}
	}
	return v
}

func (l *Loader) Find(table string, id any) *Record {
	key := table + ":" + fmt.Sprint(id)
	if r, ok := l.cache[key]; ok {
		return r
	}
	rows, err := l.db.QueryContext(l.ctx, "SELECT * FROM `"+table+"` WHERE id = ?", id)
	if err != nil {
		l.note(err)
		return nil
	}
	defer rows.Close()
	list, err := l.scan(rows, table)
	l.note(err)
	if len(list) == 0 {
		l.cache[key] = nil
		return nil
	}
	l.cache[key] = list[0]
	return list[0]
}

func (l *Loader) Where(table, condition string, args ...any) []any {
	rows, err := l.db.QueryContext(l.ctx, "SELECT * FROM `"+table+"` WHERE "+condition, args...)
	if err != nil {
		l.note(err)
		return []any{}
	}
	defer rows.Close()
	list, err := l.scan(rows, table)
	l.note(err)
	out := make([]any, len(list))
	for i, r := range list {
		out[i] = r
	}
	return out
}

type Collection []any

func (c Collection) Items() []any { return c }

func (c Collection) Call(name string, args []any) (any, error) {
	switch name {
	case "count":
		return int64(len(c)), nil
	case "isEmpty":
		return len(c) == 0, nil
	case "isNotEmpty":
		return len(c) > 0, nil
	case "first":
		if len(c) == 0 {
			return nil, nil
		}
		return c[0], nil
	}
	return nil, &blade.RenderError{Message: "Call to undefined method Collection::" + name + "()"}
}

func (r *Record) Get(column string) any {
	return r.row[column]
}

func (r *Record) ID() int64 {
	n, _ := r.row["id"].(int64)
	return n
}

func (r *Record) Prop(name string) (any, bool) {
	if v, ok := r.loaded[name]; ok {
		return v, true
	}
	s := schemas[r.table]
	if s != nil {
		if fn, ok := s.accessors[name]; ok {
			v, err := fn(r)
			r.loader.note(err)
			r.loaded[name] = v
			return v, true
		}
		if rel, ok := s.relations[name]; ok {
			v := r.relation(rel)
			r.loaded[name] = v
			return v, true
		}
	}
	v, ok := r.row[name]
	return v, ok
}

func (r *Record) relation(rel relation) any {
	switch rel.kind {
	case "belongsTo":
		id := r.row[rel.foreign]
		if id == nil {
			return nil
		}
		found := r.loader.Find(rel.table, id)
		if found == nil {
			return nil
		}
		return found
	case "hasMany":
		condition := "`" + rel.foreign + "` = ?"
		if rel.where != "" {
			condition += " AND " + rel.where
		}
		if rel.order != "" {
			condition += " ORDER BY " + rel.order
		}
		return Collection(r.loader.Where(rel.table, condition, r.row["id"]))
	}
	return nil
}

func (r *Record) Call(name string, args []any) (any, error) {
	return nil, &blade.RenderError{Message: "Call to undefined method " + r.table + "::" + name + "()"}
}

type Price struct {
	Amount    float64
	Currency  *money.Currency
	formatted string
}

func (p Price) String() string { return p.formatted }

func (p Price) Prop(name string) (any, bool) {
	switch name {
	case "price":
		return p.Amount, true
	case "total":
		return money.NumberFormat(p.Amount, 2, ".", ""), true
	case "formatted":
		return map[string]any{"total": p.formatted, "price": p.formatted}, true
	}
	return nil, false
}

func (l *Loader) price(amount float64, code any) Price {
	c, _ := code.(string)
	currencies, err := money.LoadCurrencies(l.ctx, l.db, []string{c})
	l.note(err)
	currency := currencies[c]
	formatted := money.Make(amount, currency).Formatted
	return Price{Amount: amount, Currency: currency, formatted: formatted}
}

func floatOf(v any) float64 {
	switch t := v.(type) {
	case int64:
		return float64(t)
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	}
	return 0
}

func init() {
	define("users", &schema{morph: `App\Models\User`, accessors: map[string]func(*Record) (any, error){
		"name": func(r *Record) (any, error) {
			first, _ := r.row["first_name"].(string)
			last, _ := r.row["last_name"].(string)
			name := first + " " + last
			if name == "" {
				return r.row["email"], nil
			}
			return name, nil
		},
	}})
	define("invoices", &schema{morph: `App\Models\Invoice`,
		relations: map[string]relation{
			"items":        {kind: "hasMany", table: "invoice_items", foreign: "invoice_id", order: "id"},
			"transactions": {kind: "hasMany", table: "invoice_transactions", foreign: "invoice_id", order: "id"},
			"user":         {kind: "belongsTo", table: "users", foreign: "user_id"},
		},
		accessors: map[string]func(*Record) (any, error){
			"total": func(r *Record) (any, error) {
				return invoiceTotal(r), nil
			},
			"formattedTotal": func(r *Record) (any, error) {
				return r.loader.price(invoiceTotal(r), r.row["currency_code"]), nil
			},
			"remaining": func(r *Record) (any, error) {
				return invoiceTotal(r) - invoicePaid(r), nil
			},
			"formattedRemaining": func(r *Record) (any, error) {
				return r.loader.price(invoiceTotal(r)-invoicePaid(r), r.row["currency_code"]), nil
			},
		}})
	define("invoice_items", &schema{morph: `App\Models\InvoiceItem`,
		relations: map[string]relation{"invoice": {kind: "belongsTo", table: "invoices", foreign: "invoice_id"}},
		accessors: map[string]func(*Record) (any, error){
			"formattedPrice": func(r *Record) (any, error) {
				invoice := r.loader.Find("invoices", r.row["invoice_id"])
				var code any
				if invoice != nil {
					code = invoice.row["currency_code"]
				}
				return r.loader.price(floatOf(r.row["price"]), code), nil
			},
			"product": func(r *Record) (any, error) { return nil, nil },
		}})
	define("services", &schema{morph: `App\Models\Service`,
		relations: map[string]relation{
			"product": {kind: "belongsTo", table: "products", foreign: "product_id"},
			"plan":    {kind: "belongsTo", table: "plans", foreign: "plan_id"},
			"user":    {kind: "belongsTo", table: "users", foreign: "user_id"},
			"order":   {kind: "belongsTo", table: "orders", foreign: "order_id"},
		},
		accessors: map[string]func(*Record) (any, error){
			"formattedPrice": func(r *Record) (any, error) {
				return r.loader.price(floatOf(r.row["price"])*floatOf(r.row["quantity"]), r.row["currency_code"]), nil
			},
		}})
	define("orders", &schema{morph: `App\Models\Order`,
		relations: map[string]relation{
			"services": {kind: "hasMany", table: "services", foreign: "order_id", order: "id"},
			"user":     {kind: "belongsTo", table: "users", foreign: "user_id"},
		},
		accessors: map[string]func(*Record) (any, error){
			"total": func(r *Record) (any, error) {
				return orderTotal(r), nil
			},
			"formattedTotal": func(r *Record) (any, error) {
				return r.loader.price(orderTotal(r), r.row["currency_code"]), nil
			},
		}})
	define("products", &schema{morph: `App\Models\Product`, booleans: map[string]bool{"hidden": true, "enabled": true}})
	define("plans", &schema{morph: `App\Models\Plan`})
	define("service_cancellations", &schema{morph: `App\Models\ServiceCancellation`, relations: map[string]relation{
		"service": {kind: "belongsTo", table: "services", foreign: "service_id"},
	}})
	define("tickets", &schema{morph: `App\Models\Ticket`, relations: map[string]relation{
		"user":     {kind: "belongsTo", table: "users", foreign: "user_id"},
		"messages": {kind: "hasMany", table: "ticket_messages", foreign: "ticket_id", order: "id"},
	}})
	define("ticket_messages", &schema{morph: `App\Models\TicketMessage`, relations: map[string]relation{
		"ticket": {kind: "belongsTo", table: "tickets", foreign: "ticket_id"},
		"user":   {kind: "belongsTo", table: "users", foreign: "user_id"},
	}})
}

func invoiceTotal(r *Record) float64 {
	items, _ := r.Prop("items")
	total := 0.0
	for _, it := range items.(Collection) {
		row := it.(*Record)
		total += floatOf(row.row["price"]) * floatOf(row.row["quantity"])
	}
	return total
}

func orderTotal(r *Record) float64 {
	list, _ := r.Prop("services")
	total := 0.0
	for _, it := range list.(Collection) {
		row := it.(*Record)
		total += floatOf(row.row["price"]) * floatOf(row.row["quantity"])
	}
	return total
}

func invoicePaid(r *Record) float64 {
	list, _ := r.Prop("transactions")
	paid := 0.0
	for _, it := range list.(Collection) {
		row := it.(*Record)
		if row.row["status"] == "succeeded" {
			paid += floatOf(row.row["amount"])
		}
	}
	return paid
}
