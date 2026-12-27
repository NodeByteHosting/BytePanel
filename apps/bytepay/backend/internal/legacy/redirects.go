package legacy

import (
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

type Redirect struct {
	From, To string
}

var Redirects = []Redirect{
	{"/", "/"},
	{"/register", "/register"},
	{"/password/request", "/forgot-password"},
	{"/password/reset/{token}", "/reset-password"},
	{"/email/verify", "/verify-email"},
	{"/email/verify/{id}/{hash}", "/verify-email"},
	{"/dashboard", "/dashboard"},
	{"/invoices", "/invoices"},
	{"/invoices/{invoice}", "/invoices/{invoice}"},
	{"/tickets", "/tickets"},
	{"/tickets/create", "/tickets/new"},
	{"/tickets/{ticket}", "/tickets/{ticket}"},
	{"/services", "/services"},
	{"/services/{service}/upgrade", "/services/{service}/upgrade"},
	{"/account", "/account"},
	{"/account/security", "/account/security"},
	{"/account/credits", "/account/credits"},
	{"/account/payment-methods", "/account/payment-methods"},
	{"/account/notifications", "/account/notifications"},
	{"/cart", "/cart"},
	{"/products/{category}", "/store/{category}"},
	{"/products/{category}/{product}", "/store/{category}/{product}"},
	{"/products/{category}/{product}/checkout", "/store/{category}/{product}"},
	{"/knowledgebase", "/help"},
	{"/knowledgebase/category/{category}", "/help/category/{category}"},
	{"/knowledgebase/article/{article}", "/help/articles/{article}"},
	{"/announcements", "/announcements"},
	{"/announcements/{announcement}", "/announcements/{announcement}"},
	{"/account/affiliate", "/account/affiliate"},
	{"/free-trial/{slug}", "/free-trial/{slug}"},
	{"/login", "/login"},
	{"/2fa", "/two-factor"},
	{"/services/{service}", "/services/{service}"},
	{"/oauth/authorize", "/oauth/authorize"},
	{"/oauth/oauth/authorize", "/oauth/authorize"},
}

var keepRaw = map[string]bool{"current_password": true, "password": true, "password_confirmation": true}

func params(pattern string) []string {
	var names []string
	for _, segment := range strings.Split(pattern, "/") {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			names = append(names, segment[1:len(segment)-1])
		}
	}
	return names
}

func merge(extra, query phpstr.OrderedObject) phpstr.OrderedObject {
	out := phpstr.OrderedObject{}
	next := 0
	add := func(kv phpstr.KeyValue) {
		if phpstr.IsIntKey(kv.Key) {
			out = append(out, phpstr.KeyValue{Key: strconv.Itoa(next), Value: kv.Value})
			next++
			return
		}
		for i := range out {
			if out[i].Key == kv.Key {
				out[i].Value = kv.Value
				return
			}
		}
		out = append(out, kv)
	}
	for _, kv := range extra {
		add(kv)
	}
	for _, kv := range query {
		add(kv)
	}
	return out
}

func Write(w http.ResponseWriter, target string, status int) {
	escaped := html.EscapeString(target)
	w.Header().Set("Location", target)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write([]byte("<!DOCTYPE html>\n<html>\n    <head>\n        <meta charset=\"UTF-8\" />\n        <meta http-equiv=\"refresh\" content=\"0;url='" + escaped + "'\" />\n\n        <title>Redirecting to " + escaped + "</title>\n    </head>\n    <body>\n        Redirecting to <a href=\"" + escaped + "\">" + escaped + "</a>.\n    </body>\n</html>"))
}

func Handler(panelURL string, route Redirect) http.Handler {
	names := params(route.From)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if panelURL == "" {
			laravel.WriteError(w, http.StatusNotFound, "", "")
			return
		}
		path := route.To
		extra := phpstr.OrderedObject{}
		for _, name := range names {
			value := r.PathValue(name)
			if strings.Contains(path, "{"+name+"}") {
				path = strings.ReplaceAll(path, "{"+name+"}", strings.ReplaceAll(url.QueryEscape(value), "+", "%20"))
				continue
			}
			extra = append(extra, phpstr.KeyValue{Key: name, Value: value})
		}
		query := phpstr.CleanQuery(phpstr.ParseQuery(r.URL.RawQuery), "", keepRaw)
		target := strings.TrimRight(panelURL, "/") + "/" + strings.TrimLeft(path, "/")
		if all := merge(extra, query); len(all) > 0 {
			target += "?" + phpstr.BuildQuery(all)
		}
		Write(w, target, http.StatusMovedPermanently)
	})
}

func Routes(panelURL string, register func(pattern string, handler http.Handler)) {
	for _, route := range Redirects {
		handler := Handler(panelURL, route)
		pattern := route.From
		if pattern == "/" {
			pattern = "/{$}"
		}
		if route.From == "/tickets/{ticket}" {
			handler = laravel.WhereNumber("ticket")(handler)
		}
		register("GET "+pattern, handler)
	}
}
