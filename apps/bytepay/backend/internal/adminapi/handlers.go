package adminapi

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
)

type endpoint struct {
	path     string
	res      string
	perm     string
	model    string
	includes []string
	filters  []string
	sorts    []string
}

var mappedIncludes = map[string]string{
	"assigned_to": "users", "category": "categories", "children": "categories", "coupon": "coupons", "invoice": "invoices",
	"items": "invoice_items", "messages": "ticket_messages", "attachments": "ticket_messages", "order": "orders", "parent": "categories",
	"product": "products", "products.plans.prices": "products", "role": "roles", "user": "users", "ticket": "tickets", "plans.prices": "products",
}

var Endpoints = []endpoint{
	{path: "categories", res: "categories", perm: "categories", model: `App\Models\Category`, includes: []string{"products", "parent", "children"},
		filters: []string{"name", "parent_id"}, sorts: []string{"id", "created_at", "updated_at", "name"}},
	{path: "credits", res: "credits", perm: "credits", model: `App\Models\Credit`, includes: []string{"user"},
		filters: []string{"id", "currency_code", "user_id"}, sorts: []string{"id", "created_at", "updated_at", "currency_code"}},
	{path: "users", res: "users", perm: "users", model: `App\Models\User`, includes: []string{"properties", "orders", "services", "invoices", "tickets", "credits", "role"},
		filters: []string{"first_name", "last_name", "email"}, sorts: []string{"id", "first_name", "last_name", "email", "created_at"}},
	{path: "products", res: "products", perm: "products", model: `App\Models\Product`, includes: []string{"category", "plans.prices", "services"},
		filters: []string{"name", "category_id", "server_id", "hidden", "allow_quantity"}, sorts: []string{"id", "created_at", "updated_at", "name", "sort", "stock"}},
	{path: "services", res: "services", perm: "services", model: `App\Models\Service`, includes: []string{"order", "coupon", "user", "product", "invoices", "properties"},
		filters: []string{"quantity", "price", "expires_at", "subscription_id", "status"}, sorts: []string{"id", "created_at", "updated_at", "expires_at", "status"}},
	{path: "orders", res: "orders", perm: "orders", model: `App\Models\Order`, includes: []string{"services", "user"},
		filters: []string{"id", "currency_code"}, sorts: []string{"id", "created_at", "updated_at", "currency_code"}},
	{path: "invoices", res: "invoices", perm: "invoices", model: `App\Models\Invoice`, includes: []string{"items", "user"},
		filters: []string{"id", "currency_code", "user_id", "status"}, sorts: []string{"id", "created_at", "updated_at", "currency_code"}},
	{path: "invoice-items", res: "invoiceItems", perm: "invoice_items", model: `App\Models\InvoiceItem`, includes: []string{"invoice"},
		filters: []string{"id", "quantity", "price", "reference_type", "reference_id"}, sorts: []string{"id", "created_at", "updated_at", "quantity", "price"}},
	{path: "tickets", res: "tickets", perm: "tickets", model: `App\Models\Ticket`, includes: []string{"messages", "user", "assigned_to"},
		filters: []string{"id", "currency_code", "user_id", "status", "priority", "department"}, sorts: []string{"id", "created_at", "updated_at", "currency_code", "status", "priority", "department"}},
	{path: "ticket-messages", res: "ticketMessages", perm: "ticket_messages", model: `App\Models\TicketMessage`, includes: []string{"user", "ticket", "attachments"},
		filters: []string{"id", "currency_code"}, sorts: []string{"id", "created_at", "updated_at", "currency_code"}},
}

type Handlers struct {
	db       *sql.DB
	settings *settings.Store
	location *time.Location
	events   *bridge.Client
	log      *slog.Logger
	paid     PaidHandler
}

type PaidHandler interface {
	AfterPaid(ctx context.Context, r *http.Request, invoiceID int64, events []bridge.Event) ([]bridge.Event, []bridge.Dispatch)
}

func (h *Handlers) WithPaid(paid PaidHandler) *Handlers {
	h.paid = paid
	return h
}

func New(db *sql.DB, store *settings.Store, location *time.Location, events *bridge.Client, log *slog.Logger) *Handlers {
	return &Handlers{db: db, settings: store, location: location, events: events, log: log}
}

type apiKey struct {
	id          int64
	permissions []string
}

func (k *apiKey) can(permission string) bool {
	return contains(k.permissions, permission)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write([]byte(phpstr.JSONEncode(body)))
}

func message(w http.ResponseWriter, status int, text string) {
	writeJSON(w, status, phpstr.OrderedObject{{Key: "message", Value: text}})
}

func bearer(r *http.Request) string {
	header := r.Header.Get("Authorization")
	i := strings.LastIndex(strings.ToLower(header), "bearer ")
	if i < 0 {
		return ""
	}
	token := header[i+7:]
	if comma := strings.Index(token, ","); comma >= 0 {
		token = token[:comma]
	}
	return token
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	var bad *badRequest
	if errors.As(err, &bad) {
		message(w, http.StatusBadRequest, bad.message)
		return
	}
	if !errors.Is(err, errServer) {
		h.log.Error("admin api request failed", "error", err)
	}
	message(w, http.StatusInternalServerError, "Server Error")
}

func (h *Handlers) authenticate(w http.ResponseWriter, r *http.Request) (*apiKey, bool) {
	token := bearer(r)
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, phpstr.OrderedObject{{Key: "error", Value: "The request is missing a valid bearer token."}})
		return nil, false
	}
	ctx := r.Context()
	sum := sha256.Sum256([]byte(token))
	var id int64
	var kind, permissions, ips, lastUsed sql.NullString
	err := h.db.QueryRowContext(ctx, "SELECT id, type, permissions, ip_addresses, DATE_FORMAT(last_used_at, '%Y-%m-%d %H:%i:%s') FROM api_keys WHERE token = ? AND enabled = 1 ORDER BY id LIMIT 1", hex.EncodeToString(sum[:])).
		Scan(&id, &kind, &permissions, &ips, &lastUsed)
	if errors.Is(err, sql.ErrNoRows) {
		message(w, http.StatusUnauthorized, "The provided API key is invalid or has been disabled.")
		return nil, false
	}
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	allowedIPs := stringList(ips)
	if kind.String != "admin" || (len(allowedIPs) > 0 && !contains(allowedIPs, laravel.ClientIP(r, h.settings.Strings(ctx, "trusted_proxies")))) {
		message(w, http.StatusForbidden, "You do not have permission to access this resource.")
		return nil, false
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	if stamp := now.Format("2006-01-02 15:04:05"); !lastUsed.Valid || lastUsed.String != stamp {
		if _, err := h.db.ExecContext(ctx, `UPDATE api_keys SET last_used_at = ?, updated_at = ? WHERE id = ?`, now, now, id); err != nil {
			h.fail(w, err)
			return nil, false
		}
	}
	return &apiKey{id: id, permissions: stringList(permissions)}, true
}

func stringList(raw sql.NullString) []string {
	if !raw.Valid {
		return nil
	}
	v, ok := phpstr.DecodeJSON(raw.String)
	if !ok {
		return nil
	}
	var out []string
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			if s, isString := item.(string); isString {
				out = append(out, s)
			}
		}
	case phpstr.OrderedObject:
		for _, kv := range t {
			if s, isString := kv.Value.(string); isString {
				out = append(out, s)
			}
		}
	}
	return out
}

func (e endpoint) allowedIncludes(key *apiKey) []string {
	var out []string
	for _, inc := range e.includes {
		relation := inc
		if mapped, ok := mappedIncludes[inc]; ok {
			relation = mapped
		}
		if key.can("admin." + relation + ".view") {
			out = append(out, inc)
		}
	}
	return out
}

func (h *Handlers) loader(ctx context.Context) *loader {
	return &loader{ctx: ctx, db: h.db, location: h.location}
}

func (h *Handlers) bind(w http.ResponseWriter, r *http.Request, e endpoint) (int64, bool) {
	raw := r.PathValue("id")
	var id int64
	var err error
	if e.res == "invoices" {
		query, args := "SELECT `id` FROM `invoices` WHERE `number` = ?", []any{raw}
		if phpNumeric.MatchString(raw) {
			query, args = query+" OR `id` = ?", append(args, raw)
		}
		err = h.db.QueryRowContext(r.Context(), query+" ORDER BY (number = ?) DESC LIMIT 1", append(args, raw)...).Scan(&id)
	} else {
		err = h.db.QueryRowContext(r.Context(), "SELECT `id` FROM `"+resources[e.res].table+"` WHERE `id` = ? LIMIT 1", raw).Scan(&id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		text := "No query results for model [" + e.model + "] " + raw
		if e.res == "invoices" {
			text = "No query results for model [" + e.model + "]."
		}
		message(w, http.StatusNotFound, text)
		return 0, false
	}
	if err != nil {
		h.fail(w, err)
		return 0, false
	}
	return id, true
}

func (h *Handlers) loadIncludes(l *loader, rows []*row, includes []string) error {
	for _, inc := range includes {
		if !strings.Contains(inc, ".") && (strings.HasSuffix(inc, "Count") || strings.HasSuffix(inc, "Exists")) {
			continue
		}
		if err := l.load(rows, strings.Split(inc, ".")); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handlers) Index(e endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, ok := h.authenticate(w, r)
		if !ok {
			return
		}
		if !key.can("admin." + e.perm + ".view") {
			message(w, http.StatusForbidden, "This action is unauthorized.")
			return
		}
		q, err := parseQuery(r, e.filters, e.allowedIncludes(key), e.sorts)
		if err != nil {
			h.fail(w, err)
			return
		}
		p, err := pagination(r)
		if err != nil {
			h.fail(w, err)
			return
		}
		res := resources[e.res]
		where, args := q.where(res.table)
		sqlText := "SELECT * FROM `" + res.table + "`" + where + q.orderBy()
		if p.limit >= 0 {
			sqlText += " LIMIT " + strconv.FormatInt(p.limit, 10)
		}
		if p.offset > 0 {
			if p.limit < 0 {
				sqlText += " LIMIT 18446744073709551615"
			}
			sqlText += " OFFSET " + strconv.FormatInt(p.offset, 10)
		}
		l := h.loader(r.Context())
		rows, err := l.query(res, sqlText, args...)
		if err != nil {
			h.fail(w, err)
			return
		}
		hasMore := float64(len(rows)) > p.perPage
		keep := p.sliceLen
		if keep < 0 {
			keep = int64(len(rows)) + keep
		}
		if keep < 0 {
			keep = 0
		}
		if int64(len(rows)) > keep {
			rows = rows[:keep]
		}
		if len(rows) > 0 {
			if err := h.loadIncludes(l, rows, q.includes); err != nil {
				h.fail(w, err)
				return
			}
		}
		if brokenInclude(res, q.includes) && len(rows) > 0 {
			h.fail(w, errServer)
			return
		}
		d := &document{l: l, includes: q.includes, fields: q.fields}
		data := make([]any, len(rows))
		for i, row := range rows {
			data[i] = d.object(row, "")
		}
		path := laravel.RequestURL(r, h.settings.Strings(r.Context(), "trusted_proxies"))
		pageURL := func(n int64) string { return path + "?page=" + strconv.FormatInt(n, 10) }
		links := phpstr.OrderedObject{{Key: "first", Value: pageURL(1)}}
		if p.current > 1 {
			links = append(links, phpstr.KeyValue{Key: "prev", Value: pageURL(p.current - 1)})
		}
		if hasMore {
			links = append(links, phpstr.KeyValue{Key: "next", Value: pageURL(p.current + 1)})
		}
		var from, to any
		if len(rows) > 0 {
			first := int64(float64(p.current-1)*p.perPage) + 1
			from, to = first, first+int64(len(rows))-1
		}
		doc := phpstr.OrderedObject{
			{Key: "data", Value: data},
			{Key: "links", Value: links},
			{Key: "meta", Value: phpstr.OrderedObject{
				{Key: "current_page", Value: p.current}, {Key: "current_page_url", Value: pageURL(p.current)}, {Key: "from", Value: from},
				{Key: "path", Value: path}, {Key: "per_page", Value: p.perRaw}, {Key: "to", Value: to},
			}},
		}
		if included := d.includedFor(rows); len(included) > 0 {
			doc = append(doc, phpstr.KeyValue{Key: "included", Value: included})
		}
		w.Header().Set("Content-Type", "application/vnd.api+json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(phpstr.JSONEncode(doc)))
	}
}

func (h *Handlers) render(w http.ResponseWriter, r *http.Request, e endpoint, key *apiKey, id any, status int) {
	includes, err := parseIncludes(r, e.allowedIncludes(key))
	if err != nil {
		h.fail(w, err)
		return
	}
	fields, err := parseFields(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	res := resources[e.res]
	l := h.loader(r.Context())
	rows, err := l.query(res, "SELECT * FROM `"+res.table+"` WHERE `"+res.table+"`.`id` = ? LIMIT 1", id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if len(rows) == 0 {
		message(w, http.StatusNotFound, "No query results for model ["+e.model+"] "+laravelID(id))
		return
	}
	if err := h.loadIncludes(l, rows, includes); err != nil {
		h.fail(w, err)
		return
	}
	if brokenInclude(res, includes) {
		h.fail(w, errServer)
		return
	}
	d := &document{l: l, includes: includes, fields: fields}
	doc := phpstr.OrderedObject{{Key: "data", Value: d.object(rows[0], "")}}
	if included := d.includedFor(rows); len(included) > 0 {
		doc = append(doc, phpstr.KeyValue{Key: "included", Value: included})
	}
	w.Header().Set("Content-Type", "application/vnd.api+json")
	w.WriteHeader(status)
	w.Write([]byte(phpstr.JSONEncode(doc)))
}

func laravelID(id any) string {
	switch t := id.(type) {
	case int64:
		return strconv.FormatInt(t, 10)
	case string:
		return t
	}
	return ""
}

func (h *Handlers) Show(e endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := h.bind(w, r, e)
		if !ok {
			return
		}
		key, ok := h.authenticate(w, r)
		if !ok {
			return
		}
		if !key.can("admin." + e.perm + ".view") {
			message(w, http.StatusForbidden, "This action is unauthorized.")
			return
		}
		h.render(w, r, e, key, id, http.StatusOK)
	}
}

func (h *Handlers) withClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		next.ServeHTTP(w, r.WithContext(reqctx.WithClientIP(ctx, laravel.ClientIP(r, h.settings.Strings(ctx, "trusted_proxies")))))
	})
}

func (h *Handlers) Routes(register func(pattern string, handler http.Handler)) {
	add := func(pattern string, handler http.Handler) { register(pattern, h.withClientIP(handler)) }
	for _, e := range Endpoints {
		add("GET /api/v1/admin/"+e.path, h.Index(e))
		add("GET /api/v1/admin/"+e.path+"/{id}", h.Show(e))
		add("POST /api/v1/admin/"+e.path, h.Store(e))
		add("PUT /api/v1/admin/"+e.path+"/{id}", h.Update(e))
		add("PATCH /api/v1/admin/"+e.path+"/{id}", h.Update(e))
		add("DELETE /api/v1/admin/"+e.path+"/{id}", h.Destroy(e))
	}
}

func brokenInclude(res *resource, includes []string) bool {
	return res.jsonType == "invoiceItems" && contains(requestedAt(includes, ""), "invoice")
}
