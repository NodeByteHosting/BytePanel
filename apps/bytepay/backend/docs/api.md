# BytePay Admin API

The Admin API lets your own scripts and tools manage users, services, invoices, orders, credits and tickets.

- Base URL: `https://billing.nodebyte.host/api/v1/admin`
- Interactive reference: `https://billing.nodebyte.host/docs/api`
- OpenAPI 3.1 file for Postman, Insomnia or a code generator: `https://billing.nodebyte.host/docs/api.json`

The reference is generated from the same definitions the API runs on, so it always matches the deployed version. This guide covers what the reference doesn't explain well: keys, permissions, the response format and the query options.

## Quick start

```sh
curl https://billing.nodebyte.host/api/v1/admin/users?per_page=5 \
  -H "Authorization: Bearer BPAY_..." \
  -H "Accept: application/json"
```

## API keys

To create a key, go to **Admin → API keys → Create** and fill in:

| Field | Meaning |
| --- | --- |
| Name | A label so you can tell keys apart. |
| Permissions | The only things this key can do. Tick the fewest you need. |
| IP addresses | Optional. If you list any, requests from other addresses get a 403. |

The full key, `BPAY_` followed by 64 hex characters, is shown **once**, when you create it. Only a hash is stored, so a lost key can't be recovered. Keys created before this format start with `PAYM` and keep working. Delete it and create a new one.

Send the key on every request:

```
Authorization: Bearer BPAY_...
Accept: application/json
```

Always send `Accept: application/json`, so that errors come back as JSON.

You can disable a key on the same screen, and it stops working straight away. The screen also shows when each key was last used.

### Permissions

Each endpoint needs one permission, named `admin.<resource>.<action>`. The actions are:

| Action | Used for |
| --- | --- |
| `view` | `GET` a list or a single item |
| `create` | `POST` |
| `update` | `PUT` and `PATCH` |
| `delete` | `DELETE` |

The resources are `users`, `invoices`, `invoice_items`, `orders`, `services`, `credits`, `tickets`, `ticket_messages`, `products` and `categories`. Products and categories are read-only through the API. Ticket messages can be created, viewed and deleted, but not edited.

Two permissions guard changes to user roles:

- `admin.roles.view` is needed for `include=role`.
- `admin.roles.update` is needed to send `role_id` when you create or update a user.

**Includes need permissions too.** For example, `GET /invoices?include=user` needs both `admin.invoices.view` and `admin.users.view`.

## Response format

Responses use [JSON:API](https://jsonapi.org) with the content type `application/vnd.api+json`. Each record looks like this:

```json
{
  "id": "12",
  "type": "invoices",
  "attributes": {
    "number": "2026-0012",
    "status": "pending",
    "currency_code": "GBP",
    "due_at": "2026-12-01T00:00:00.000000Z",
    "created_at": "2026-11-06T10:15:00.000000Z"
  }
}
```

- `id` is always a string.
- Dates are ISO 8601 in UTC.
- Money is a string with two decimals, for example `"12.50"`, so no precision is lost.

A single item comes back as `{"data": {...}}`. A list adds paging info:

```json
{
  "data": [ ... ],
  "links": {
    "first": "https://billing.nodebyte.host/api/v1/admin/invoices?page=1",
    "next": "https://billing.nodebyte.host/api/v1/admin/invoices?page=2"
  },
  "meta": {
    "current_page": 1,
    "from": 1,
    "to": 15,
    "per_page": 15,
    "path": "https://billing.nodebyte.host/api/v1/admin/invoices"
  }
}
```

## Query options

These work on list endpoints. `include` and `fields` also work on single items and on create and update responses.

### Pagination

- `per_page` sets the page size (default 15).
- `page` picks the page (starts at 1).

Pages are counted cheaply, so there is no total. Keep following `links.next` until it is missing.

### Sorting

`sort=created_at` sorts oldest first, and `sort=-created_at` sorts newest first. Separate several fields with commas: `sort=status,-id`. Each endpoint accepts only certain fields, which the reference lists.

### Filtering

`filter[email]=example.com` matches any email that contains `example.com`. Matching ignores case.

Commas mean "any of": `filter[status]=pending,cancelled`. Filters on different fields must all match:

```
GET /services?filter[status]=active&filter[price]=4.99
```

### Including related records

`include=user,items` adds the related records. Relationships nest with a dot, for example `include=plans.prices` on products.

Each related record appears once in a top-level `included` list, even if several items point to it. The item itself only names it, under `relationships`:

```json
{
  "data": {
    "id": "12",
    "type": "invoices",
    "attributes": { ... },
    "relationships": {
      "user": { "data": { "type": "users", "id": "3" } }
    }
  },
  "included": [
    { "id": "3", "type": "users", "attributes": { "email": "sam@example.com" } }
  ]
}
```

On users, `include=properties` also fills `meta.properties` with the user's custom fields as key/value pairs.

### Choosing fields

`fields[invoices]=number,status` returns only those attributes. This also works for included types: `fields[users]=email`.

## Writing data

Send a JSON body with `Content-Type: application/json`.

| Request | Effect | Success |
| --- | --- | --- |
| `POST /<resource>` | Creates a record | `200` with the new record |
| `PUT` or `PATCH /<resource>/{id}` | Changes only the fields you send | `200` with the updated record |
| `DELETE /<resource>/{id}` | Deletes the record | `204` with no body |

Some fields get a default when you leave them out on create:

| Resource | Defaults |
| --- | --- |
| Invoices | `status` = `pending` |
| Services | `quantity` = 1, `status` = `pending` |
| Tickets | `priority` = `medium`, `status` = `open` |

Invoices get their next number automatically.

Every change is written to the audit log, and it fires the same events (emails, webhooks, extension hooks) as the same change made in the admin panel.

You can fetch an invoice by its number or by its id: `/invoices/2026-0012` and `/invoices/12` both work.

## Errors

| Status | Meaning | Body |
| --- | --- | --- |
| 400 | An include, filter or sort that the endpoint doesn't accept | `` {"message": "Requested include(s) `x` are not allowed. Allowed include(s) are `user`."} `` |
| 401 | No `Authorization: Bearer` header | `{"error": "The request is missing a valid bearer token."}` |
| 401 | Wrong or disabled key | `{"message": "The provided API key is invalid or has been disabled."}` |
| 403 | The key lacks the permission | `{"message": "This action is unauthorized."}` |
| 403 | The key isn't an admin key, or the request comes from an address that isn't allowed | `{"message": "You do not have permission to access this resource."}` |
| 404 | No record with that id | `{"message": "No query results for model [App\\Models\\Invoice]."}` |
| 422 | Validation failed | `{"message": "...", "errors": {"field": ["..."]}}` |

The 404 check runs before the key is checked. An unknown id therefore returns 404 even when the key is wrong.

## Examples

Unpaid invoices for one user, newest first, with their line items:

```
GET /invoices?filter[user_id]=3&filter[status]=pending&sort=-created_at&include=items
```

Add £5 of credit to a user:

```sh
curl -X POST https://billing.nodebyte.host/api/v1/admin/credits \
  -H "Authorization: Bearer BPAY_..." -H "Accept: application/json" \
  -H "Content-Type: application/json" \
  -d '{"user_id": 3, "currency_code": "GBP", "amount": "5.00"}'
```

A user can have only one credit row per currency. To change a balance, `PATCH /credits/{id}` with the new `amount`.

Suspend a service:

```sh
curl -X PATCH https://billing.nodebyte.host/api/v1/admin/services/42 \
  -H "Authorization: Bearer BPAY_..." -H "Accept: application/json" \
  -H "Content-Type: application/json" \
  -d '{"status": "suspended"}'
```

Open a ticket for a user:

```sh
curl -X POST https://billing.nodebyte.host/api/v1/admin/tickets \
  -H "Authorization: Bearer BPAY_..." -H "Accept: application/json" \
  -H "Content-Type: application/json" \
  -d '{"subject": "Scheduled maintenance", "user_id": 3, "department": "Technical"}'
```
