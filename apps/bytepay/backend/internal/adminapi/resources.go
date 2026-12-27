package adminapi

type cast int

const (
	raw cast = iota
	asInt
	asDateTime
	asDate
	asDecimal2
	asFloat
	asArray
)

type attr struct {
	name string
	cast cast
}

type relKind int

const (
	belongsTo relKind = iota
	hasMany
	morphMany
	throughInvoiceItems
)

type relation struct {
	name    string
	target  string
	kind    relKind
	key     string
	other   string
	morph   string
	orderBy string
}

type resource struct {
	table     string
	model     string
	jsonType  string
	attrs     []attr
	relations []relation
	userMeta  bool
}

func (r *resource) relation(name string) (relation, bool) {
	for _, rel := range r.relations {
		if rel.name == name {
			return rel, true
		}
	}
	return relation{}, false
}

func a(name string) attr { return attr{name: name} }

func t(name string, c cast) attr { return attr{name: name, cast: c} }

var timestamps = []attr{t("updated_at", asDateTime), t("created_at", asDateTime)}

func with(attrs ...attr) []attr { return append(attrs, timestamps...) }

var resources = map[string]*resource{
	"users": {table: "users", model: `App\Models\User`, jsonType: "users", userMeta: true,
		attrs: with(t("id", asInt), a("first_name"), a("last_name"), a("email"), t("email_verified_at", asDateTime)),
		relations: []relation{
			{name: "properties", target: "properties", kind: morphMany, key: "model_id", morph: `App\Models\User`},
			{name: "orders", target: "orders", kind: hasMany, key: "user_id"},
			{name: "services", target: "services", kind: hasMany, key: "user_id"},
			{name: "invoices", target: "invoices", kind: hasMany, key: "user_id"},
			{name: "tickets", target: "tickets", kind: hasMany, key: "user_id"},
			{name: "credits", target: "credits", kind: hasMany, key: "user_id"},
			{name: "role", target: "roles", kind: belongsTo, key: "role_id"},
		}},
	"invoices": {table: "invoices", model: `App\Models\Invoice`, jsonType: "invoices",
		attrs: []attr{t("id", asInt), a("status"), a("currency_code"), t("due_at", asDate), t("updated_at", asDateTime), t("created_at", asDateTime)},
		relations: []relation{
			{name: "user", target: "users", kind: belongsTo, key: "user_id"},
			{name: "items", target: "invoiceItems", kind: hasMany, key: "invoice_id"},
		}},
	"invoiceItems": {table: "invoice_items", model: `App\Models\InvoiceItem`, jsonType: "invoiceItems",
		attrs: with(t("id", asInt), a("description"), a("quantity"), t("price", asDecimal2), a("reference_type"), a("reference_id")),
		relations: []relation{
			{name: "invoice", target: "invoices", kind: belongsTo, key: "invoice_id"},
		}},
	"orders": {table: "orders", model: `App\Models\Order`, jsonType: "orders",
		attrs: with(t("id", asInt), a("currency_code"), a("user_id")),
		relations: []relation{
			{name: "services", target: "services", kind: hasMany, key: "order_id"},
			{name: "user", target: "users", kind: belongsTo, key: "user_id"},
		}},
	"services": {table: "services", model: `App\Models\Service`, jsonType: "services",
		attrs: []attr{t("id", asInt), a("quantity"), a("price"), a("status"), a("currency_code"), t("expires_at", asDate), t("updated_at", asDateTime), t("created_at", asDateTime)},
		relations: []relation{
			{name: "coupon", target: "coupons", kind: belongsTo, key: "coupon_id"},
			{name: "user", target: "users", kind: belongsTo, key: "user_id"},
			{name: "order", target: "orders", kind: belongsTo, key: "order_id"},
			{name: "product", target: "products", kind: belongsTo, key: "product_id"},
			{name: "invoices", target: "invoices", kind: throughInvoiceItems, morph: `App\Models\Service`},
			{name: "properties", target: "properties", kind: morphMany, key: "model_id", morph: `App\Models\Service`},
		}},
	"credits": {table: "credits", model: `App\Models\Credit`, jsonType: "credits",
		attrs: with(t("id", asInt), a("currency_code"), a("amount")),
		relations: []relation{
			{name: "user", target: "users", kind: belongsTo, key: "user_id"},
		}},
	"tickets": {table: "tickets", model: `App\Models\Ticket`, jsonType: "tickets",
		attrs: with(t("id", asInt), a("subject"), a("status"), a("priority"), a("assigned_to"), a("user_id"), a("department")),
		relations: []relation{
			{name: "messages", target: "ticketMessages", kind: hasMany, key: "ticket_id"},
			{name: "user", target: "users", kind: belongsTo, key: "user_id"},
		}},
	"ticketMessages": {table: "ticket_messages", model: `App\Models\TicketMessage`, jsonType: "ticketMessages",
		attrs: with(t("id", asInt), a("message")),
		relations: []relation{
			{name: "user", target: "users", kind: belongsTo, key: "user_id"},
			{name: "ticket", target: "tickets", kind: belongsTo, key: "ticket_id"},
			{name: "attachments", target: "ticketMessageAttachments", kind: hasMany, key: "ticket_message_id"},
		}},
	"ticketMessageAttachments": {table: "ticket_message_attachments", model: `App\Models\TicketMessageAttachment`, jsonType: "ticketMessageAttachments",
		attrs: []attr{t("id", asInt), a("uuid"), a("filename"), a("path"), a("filesize"), a("mime_type"), t("created_at", asDateTime), t("updated_at", asDateTime)}},
	"products": {table: "products", model: `App\Models\Product`, jsonType: "products",
		attrs: with(t("id", asInt), a("name"), a("description"), a("image"), a("slug"), a("stock"), a("per_user_limit"), a("sort"), a("allow_quantity"), a("email_template"), a("hidden")),
		relations: []relation{
			{name: "category", target: "categories", kind: belongsTo, key: "category_id"},
			{name: "plans", target: "plans", kind: morphMany, key: "priceable_id", other: "priceable_type", morph: `App\Models\Product`, orderBy: "sort"},
			{name: "services", target: "services", kind: hasMany, key: "product_id"},
		}},
	"categories": {table: "categories", model: `App\Models\Category`, jsonType: "categories",
		attrs: with(t("id", asInt), a("name"), a("parent_id"), a("permissions")),
		relations: []relation{
			{name: "products", target: "products", kind: hasMany, key: "category_id"},
			{name: "parent", target: "categories", kind: belongsTo, key: "parent_id"},
			{name: "children", target: "categories", kind: hasMany, key: "parent_id"},
		}},
	"plans": {table: "plans", model: `App\Models\Plan`, jsonType: "plans",
		attrs: []attr{t("id", asInt), a("name"), a("type"), t("billing_period", asInt), a("billing_unit"), a("sort")},
		relations: []relation{
			{name: "prices", target: "prices", kind: hasMany, key: "plan_id"},
		}},
	"prices": {table: "prices", model: `App\Models\Price`, jsonType: "prices",
		attrs: []attr{t("id", asInt), a("price"), a("setup_fee"), a("currency_code")}},
	"coupons": {table: "coupons", model: `App\Models\Coupon`, jsonType: "coupons",
		attrs: with(t("id", asInt), a("code"), a("type"), a("recurring"), t("value", asFloat), t("max_uses", asInt), t("max_uses_per_user", asInt), t("starts_at", asDateTime), t("expires_at", asDateTime))},
	"properties": {table: "properties", model: `App\Models\Property`, jsonType: "properties",
		attrs: with(t("id", asInt), a("name"), a("key"), a("value"))},
	"roles": {table: "roles", model: `App\Models\Role`, jsonType: "roles",
		attrs: with(t("id", asInt), a("name"), t("permissions", asArray))},
}

var rendered = map[string]map[string]bool{
	"products": {"category": true, "plans": true},
}

func (r *resource) renders(name string) bool {
	if only, ok := rendered[r.jsonType]; ok {
		return only[name]
	}
	_, ok := r.relation(name)
	return ok
}
