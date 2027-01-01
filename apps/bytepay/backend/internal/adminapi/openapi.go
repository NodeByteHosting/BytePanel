package adminapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var integerAttrs = map[string]bool{
	"quantity": true, "stock": true, "per_user_limit": true, "sort": true, "billing_period": true, "max_uses": true,
	"max_uses_per_user": true, "hidden": true, "recurring": true, "filesize": true, "reference_id": true,
	"user_id": true, "parent_id": true, "assigned_to": true,
}

var decimalAttrs = map[string]bool{"price": true, "amount": true, "setup_fee": true}

func attrSchema(a attr) map[string]any {
	nullable := func(m map[string]any) map[string]any {
		m["type"] = []any{m["type"], "null"}
		return m
	}
	switch {
	case a.name == "id":
		return map[string]any{"type": "integer"}
	case a.cast == asDateTime || a.cast == asDate:
		return nullable(map[string]any{"type": "string", "format": "date-time"})
	case a.cast == asDecimal2 || decimalAttrs[a.name]:
		return nullable(map[string]any{"type": "string", "description": "Decimal number as a string, e.g. \"12.50\"."})
	case a.cast == asFloat:
		return nullable(map[string]any{"type": "number"})
	case a.cast == asArray:
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	case a.cast == asInt || integerAttrs[a.name]:
		return nullable(map[string]any{"type": "integer"})
	}
	return nullable(map[string]any{"type": "string"})
}

func resourceSchema(res *resource) map[string]any {
	props := map[string]any{}
	for _, a := range res.attrs {
		props[a.name] = attrSchema(a)
	}
	relationships := map[string]any{}
	for _, rel := range res.relations {
		if !res.renders(rel.name) {
			continue
		}
		identifier := map[string]any{"type": "object", "properties": map[string]any{
			"type": map[string]any{"type": "string", "const": resources[rel.target].jsonType}, "id": map[string]any{"type": "string"},
		}}
		var data any = map[string]any{"anyOf": []any{identifier, map[string]any{"type": "null"}}}
		if rel.kind != belongsTo {
			data = map[string]any{"type": "array", "items": identifier}
		}
		relationships[rel.name] = map[string]any{"type": "object", "properties": map[string]any{"data": data}}
	}
	schema := map[string]any{
		"type":     "object",
		"required": []any{"id", "type"},
		"properties": map[string]any{
			"id":         map[string]any{"type": "string"},
			"type":       map[string]any{"type": "string", "const": res.jsonType},
			"attributes": map[string]any{"type": "object", "properties": props},
		},
	}
	if len(relationships) > 0 {
		schema["properties"].(map[string]any)["relationships"] = map[string]any{
			"type": "object", "description": "Only relationships named in the include parameter are present.", "properties": relationships,
		}
	}
	if res.userMeta {
		schema["properties"].(map[string]any)["meta"] = map[string]any{
			"type": "object", "description": "Present when properties are included: custom properties as key/value pairs.",
			"properties": map[string]any{"properties": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": []any{"string", "null"}}}},
		}
	}
	return schema
}

func ref(name string) map[string]any {
	return map[string]any{"$ref": "#/components/schemas/" + name}
}

func schemaName(res *resource) string {
	return res.model[strings.LastIndex(res.model, `\`)+1:]
}

func errorResponse(description string) map[string]any {
	return map[string]any{"description": description, "content": map[string]any{"application/json": map[string]any{"schema": ref("Error")}}}
}

func bodySchema(specs []spec, defaults phpstr.OrderedObject) (map[string]any, []any) {
	props := map[string]any{}
	var required []any
	for _, s := range specs {
		p := map[string]any{}
		var types []any
		var notes []string
		for _, rule := range s.rules {
			name, param, _ := strings.Cut(rule, ":")
			switch name {
			case "required":
				if !contains(s.rules, "sometimes") && !hasDefault(defaults, s.name) {
					required = append(required, s.name)
				}
			case "string", "email":
				types = append(types, "string")
				if name == "email" {
					p["format"] = "email"
				}
			case "numeric":
				types = append(types, "number", "string")
			case "integer":
				types = append(types, "integer")
			case "date":
				types = append(types, "string")
				p["format"] = "date-time"
			case "nullable":
				types = append(types, "null")
			case "in":
				if param != "" {
					var values []any
					for _, v := range strings.Split(param, ",") {
						values = append(values, v)
					}
					p["enum"] = values
				}
			case "max", "min":
				limit := map[string]string{"max": "at most ", "min": "at least "}[name] + param
				if contains(s.rules, "string") || contains(s.rules, "email") {
					limit += " characters"
				} else if contains(s.rules, "integer") || contains(s.rules, "numeric") {
					limit = map[string]string{"max": "no more than ", "min": "no less than "}[name] + param
				}
				notes = append(notes, limit)
			case "exists":
				table, column, _ := strings.Cut(param, ",")
				notes = append(notes, "must match an existing "+table+"."+column)
			case "after_or_equal":
				notes = append(notes, "today or later")
			}
		}
		if len(types) == 0 || (len(types) == 1 && types[0] == "null") {
			base := []any{"string"}
			if strings.HasSuffix(s.name, "_id") {
				base = []any{"integer"}
			}
			types = append(base, types...)
		}
		for _, d := range defaults {
			if d.Key == s.name {
				p["default"] = d.Value
			}
		}
		if len(types) == 1 {
			p["type"] = types[0]
		} else {
			p["type"] = types
		}
		if len(notes) > 0 {
			p["description"] = strings.ToUpper(notes[0][:1]) + strings.Join(notes, ", ")[1:] + "."
		}
		props[s.name] = p
	}
	return map[string]any{"type": "object", "properties": props}, required
}

func (h *Handlers) Spec(ctx context.Context, baseURL string) map[string]any {
	schemas := map[string]any{
		"Error": map[string]any{"type": "object", "properties": map[string]any{"message": map[string]any{"type": "string"}}},
		"ValidationError": map[string]any{"type": "object", "properties": map[string]any{
			"message": map[string]any{"type": "string"},
			"errors":  map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}},
		}},
		"Links": map[string]any{"type": "object", "properties": map[string]any{
			"first": map[string]any{"type": "string", "format": "uri"}, "prev": map[string]any{"type": "string", "format": "uri"}, "next": map[string]any{"type": "string", "format": "uri"},
		}},
		"PageMeta": map[string]any{"type": "object", "properties": map[string]any{
			"current_page": map[string]any{"type": "integer"}, "current_page_url": map[string]any{"type": "string", "format": "uri"},
			"from": map[string]any{"type": []any{"integer", "null"}}, "path": map[string]any{"type": "string", "format": "uri"},
			"per_page": map[string]any{"type": []any{"integer", "string"}}, "to": map[string]any{"type": []any{"integer", "null"}},
		}},
	}
	names := make([]string, 0, len(resources))
	for name := range resources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		schemas[schemaName(resources[name])] = resourceSchema(resources[name])
	}
	included := map[string]any{"type": "array", "description": "Related resources requested with include, each listed once.", "items": map[string]any{"type": "object"}}
	paths := map[string]any{}
	tags := []any{}
	for _, e := range Endpoints {
		e = documented(e)
		res := resources[e.res]
		name := schemaName(res)
		tag := strings.ReplaceAll(phpHeadline(e.path), "-", " ")
		tags = append(tags, map[string]any{"name": tag})
		listParams := []any{
			map[string]any{"name": "per_page", "in": "query", "description": "Items per page (default 15).", "schema": map[string]any{"type": "integer", "default": 15}},
			map[string]any{"name": "page", "in": "query", "description": "Page number, starting at 1.", "schema": map[string]any{"type": "integer", "default": 1}},
			map[string]any{"name": "sort", "in": "query", "description": "Comma-separated fields to sort by; prefix a field with - for descending. Allowed: " + strings.Join(e.sorts, ", ") + ".", "schema": map[string]any{"type": "string"}, "example": "-" + e.sorts[0]},
		}
		for _, f := range e.filters {
			listParams = append(listParams, map[string]any{"name": "filter[" + f + "]", "in": "query",
				"description": "Case-insensitive partial match. Separate several values with commas to match any of them.", "schema": map[string]any{"type": "string"}})
		}
		includeParam := map[string]any{"name": "include", "in": "query",
			"description": includeHelp(e.includes),
			"schema":      map[string]any{"type": "string"}}
		fieldsParam := map[string]any{"name": "fields[" + res.jsonType + "]", "in": "query", "description": "Comma-separated attributes to return for this type (sparse fieldsets).", "schema": map[string]any{"type": "string"}}
		listParams = append(listParams, includeParam, fieldsParam)
		idParam := map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "integer"}}
		if e.res == "invoices" {
			idParam = map[string]any{"name": "id", "in": "path", "required": true, "description": "Invoice number or id.", "schema": map[string]any{"type": "string"}}
		}
		single := map[string]any{"description": "The " + strings.ToLower(name), "content": map[string]any{"application/vnd.api+json": map[string]any{"schema": map[string]any{
			"type": "object", "properties": map[string]any{"data": ref(name), "included": included}}}}}
		common := map[string]any{
			"401": errorResponse("Missing, invalid or disabled API key"),
			"403": errorResponse("The key is not allowed to do this"),
		}
		withCommon := func(extra map[string]any) map[string]any {
			out := map[string]any{}
			for k, v := range common {
				out[k] = v
			}
			for k, v := range extra {
				out[k] = v
			}
			return out
		}
		collection := map[string]any{
			"get": map[string]any{
				"tags": []any{tag}, "summary": "List " + strings.ToLower(tag), "operationId": "list" + strings.ReplaceAll(tag, " ", ""),
				"description": "Requires the admin." + e.perm + ".view permission.", "parameters": listParams,
				"responses": withCommon(map[string]any{
					"200": map[string]any{"description": "A page of " + strings.ToLower(tag), "content": map[string]any{"application/vnd.api+json": map[string]any{"schema": map[string]any{
						"type": "object", "properties": map[string]any{"data": map[string]any{"type": "array", "items": ref(name)}, "links": ref("Links"), "meta": ref("PageMeta"), "included": included},
					}}}},
					"400": errorResponse("An include, filter or sort that is not allowed"),
				}),
			},
		}
		item := map[string]any{
			"parameters": []any{idParam},
			"get": map[string]any{
				"tags": []any{tag}, "summary": "Get one " + strings.ToLower(name), "operationId": "get" + name,
				"description": "Requires the admin." + e.perm + ".view permission.", "parameters": []any{includeParam, fieldsParam},
				"responses": withCommon(map[string]any{"200": single, "404": errorResponse("Not found")}),
			},
		}
		if !missingMethod(e, false, true) {
			specs, defaults := h.specs(ctx, e, false, nil)
			body, required := bodySchema(specs, defaults)
			if required != nil {
				body["required"] = required
			}
			collection["post"] = map[string]any{
				"tags": []any{tag}, "summary": "Create " + strings.ToLower(name), "operationId": "create" + name,
				"description": "Requires the admin." + e.perm + ".create permission.", "parameters": []any{includeParam},
				"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": body}}},
				"responses":   withCommon(map[string]any{"200": single, "422": map[string]any{"description": "Validation failed", "content": map[string]any{"application/json": map[string]any{"schema": ref("ValidationError")}}}}),
			}
		}
		if !missingMethod(e, true, false) {
			specs, _ := h.specs(ctx, e, true, nil)
			body, _ := bodySchema(specs, nil)
			op := map[string]any{
				"tags": []any{tag}, "summary": "Update " + strings.ToLower(name), "description": "Send only the fields to change. Requires the admin." + e.perm + ".update permission.",
				"parameters":  []any{includeParam},
				"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": body}}},
				"responses":   withCommon(map[string]any{"200": single, "404": errorResponse("Not found"), "422": map[string]any{"description": "Validation failed", "content": map[string]any{"application/json": map[string]any{"schema": ref("ValidationError")}}}}),
			}
			patch := map[string]any{}
			for k, v := range op {
				patch[k] = v
			}
			op["operationId"] = "replace" + name
			patch["operationId"] = "update" + name
			item["put"] = op
			item["patch"] = patch
		}
		if !missingMethod(e, false, false) {
			item["delete"] = map[string]any{
				"tags": []any{tag}, "summary": "Delete " + strings.ToLower(name), "operationId": "delete" + name,
				"description": "Requires the admin." + e.perm + ".delete permission.",
				"responses":   withCommon(map[string]any{"204": map[string]any{"description": "Deleted"}, "404": errorResponse("Not found")}),
			}
		}
		paths["/api/v1/admin/"+e.path] = collection
		paths["/api/v1/admin/"+e.path+"/{id}"] = item
	}
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":   "BytePay Admin API",
			"version": "1.0.0",
			"description": "Manage users, services, invoices, orders, credits and tickets from your own tools.\n\n" +
				"Create an API key in the admin panel under API keys and send it as a bearer token: `Authorization: Bearer BPAY_...`. " +
				"Each key only has the permissions ticked when it was created, and can be limited to a list of IP addresses.\n\n" +
				"Always send `Accept: application/json`. Responses follow the JSON:API format: each record has `id`, `type` and `attributes`, " +
				"and related records asked for with `include` appear once each in the top-level `included` list.",
		},
		"servers":    []any{map[string]any{"url": strings.TrimRight(baseURL, "/")}},
		"security":   []any{map[string]any{"bearerAuth": []any{}}},
		"tags":       tags,
		"paths":      paths,
		"components": map[string]any{"schemas": schemas, "securitySchemes": map[string]any{"bearerAuth": map[string]any{"type": "http", "scheme": "bearer"}}},
	}
}

var undocumented = map[string][]string{
	"tickets":        {"assigned_to", "currency_code"},
	"ticketMessages": {"currency_code"},
	"invoiceItems":   {"invoice"},
}

func documented(e endpoint) endpoint {
	hidden := undocumented[e.res]
	keep := func(list []string) []string {
		var out []string
		for _, v := range list {
			if !contains(hidden, v) {
				out = append(out, v)
			}
		}
		return out
	}
	e.includes, e.filters, e.sorts = keep(e.includes), keep(e.filters), keep(e.sorts)
	return e
}

func includeHelp(includes []string) string {
	if len(includes) == 0 {
		return "This resource has no relationships to include."
	}
	return "Comma-separated relationships to include. Allowed: " + strings.Join(includes, ", ") + ". Each one also needs the matching view permission on the key."
}

func hasDefault(defaults phpstr.OrderedObject, name string) bool {
	for _, d := range defaults {
		if d.Key == name {
			return true
		}
	}
	return false
}

func phpHeadline(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' })
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

const docsPage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>BytePay Admin API</title>
<style>body{margin:0;background:#fff}</style>
</head>
<body>
<redoc spec-url="/docs/api.json" hide-download-button="false"></redoc>
<script src="https://cdn.jsdelivr.net/npm/redoc@2.1.3/bundles/redoc.standalone.js"></script>
</body>
</html>
`

func (h *Handlers) DocsJSON(baseURL string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := json.MarshalIndent(h.Spec(r.Context(), baseURL), "", "  ")
		if err != nil {
			h.fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write(body)
	}
}

func DocsPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(docsPage))
}
