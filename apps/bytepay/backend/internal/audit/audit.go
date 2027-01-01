package audit

import (
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
)

const userMorph = `App\Models\User`

type Values = phpstr.OrderedObject

type Entry struct {
	Event         string
	AuditableType string
	AuditableID   any
	Old, New      Values
}

func FullURL(r *http.Request, trusted []string) string {
	if reqctx.Console(r.Context()) {
		return "console"
	}
	base := laravel.RequestURL(r, trusted)
	if r.URL.RawQuery == "" {
		return base
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(values) == 0 {
		return base
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		for _, v := range values[k] {
			if v == "" {
				parts = append(parts, rawURLEncode(k)+"=")
				continue
			}
			parts = append(parts, rawURLEncode(k)+"="+rawURLEncode(v))
		}
	}
	return base + "?" + strings.Join(parts, "&")
}

func rawURLEncode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

var bootedBeforeCommands = map[string]bool{`App\Models\Setting`: true, `App\Models\Extension`: true}

func Row(r *http.Request, trusted []string, location *time.Location, e Entry) (string, []any) {
	ctx := r.Context()
	if reqctx.Console(ctx) && (!reqctx.ConsoleAudits(ctx) || bootedBeforeCommands[e.AuditableType]) {
		return "DO 0", nil
	}
	var userType, userID any
	if id, ok := reqctx.UserID(ctx); ok {
		userType, userID = userMorph, id
	}
	link := FullURL(r, trusted)
	var tags any
	if strings.Contains(link, "/admin") {
		tags = "admin"
	}
	now := time.Now().In(location).Truncate(time.Second)
	old, updated := "[]", "[]"
	if len(e.Old) > 0 {
		old = phpstr.JSONEncode(e.Old)
	}
	if len(e.New) > 0 {
		updated = phpstr.JSONEncode(e.New)
	}
	query := `INSERT INTO audits (user_type, user_id, event, auditable_type, auditable_id, old_values, new_values, url, ip_address, user_agent, tags, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	return query, []any{userType, userID, e.Event, e.AuditableType, e.AuditableID, old, updated, link, reqctx.ClientIP(ctx), UserAgent(r), tags, now, now}
}

func Origin(r *http.Request, trusted []string) (string, string, string, string) {
	return FullURL(r, trusted), reqctx.ClientIP(r.Context()), UserAgent(r), r.Method
}

func UserAgent(r *http.Request) string {
	if reqctx.Console(r.Context()) {
		return "Symfony"
	}
	if agent := r.Header.Get("X-Panel-User-Agent"); agent != "" {
		if len(agent) > 512 {
			agent = agent[:512]
		}
		return agent
	}
	return r.Header.Get("User-Agent")
}
