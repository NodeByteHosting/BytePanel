package mail

import (
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/blade"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var routes = map[string]string{
	"home":                    "/",
	"account.payment-methods": "/account/payment-methods",
	"invoices":                "/invoices",
	"invoices.show":           "/invoices/{id}",
	"password.request":        "/password/request",
	"services":                "/services",
	"services.show":           "/services/{id}",
	"tickets":                 "/tickets",
	"tickets.create":          "/tickets/create",
	"tickets.show":            "/tickets/{id}",
}

type Site struct {
	Root     string
	PanelURL string
	Settings func(key string) (any, bool)
}

type Template struct {
	Subject string
	Body    string
}

func routeParam(v any) (string, error) {
	if r, ok := v.(*Record); ok {
		return strconv.FormatInt(r.ID(), 10), nil
	}
	return blade.ToString(v)
}

func (s Site) funcs() map[string]blade.Func {
	f := blade.Standard()
	f["route"] = func(_ *blade.Env, args []any) (any, error) {
		name, err := blade.ToString(args[0])
		if err != nil {
			return nil, err
		}
		path, ok := routes[name]
		if !ok {
			return nil, &blade.RenderError{Message: "Route [" + name + "] not defined."}
		}
		if strings.Contains(path, "{id}") {
			if len(args) < 2 {
				return nil, &blade.RenderError{Message: "Missing required parameter for [Route: " + name + "]."}
			}
			id, err := routeParam(args[1])
			if err != nil {
				return nil, err
			}
			path = strings.Replace(path, "{id}", id, 1)
		}
		if path == "/" {
			return s.Root, nil
		}
		return s.Root + path, nil
	}
	f["url"] = func(_ *blade.Env, args []any) (any, error) {
		if len(args) == 0 {
			return s.Root, nil
		}
		path, err := blade.ToString(args[0])
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
			return path, nil
		}
		path = strings.Trim(path, "/")
		if path == "" {
			return s.Root, nil
		}
		return s.Root + "/" + path, nil
	}
	f["config"] = func(_ *blade.Env, args []any) (any, error) {
		key, err := blade.ToString(args[0])
		if err != nil {
			return nil, err
		}
		var fallback any
		if len(args) > 1 {
			fallback = args[1]
		}
		name, isSetting := strings.CutPrefix(key, "settings.")
		if !isSetting || s.Settings == nil {
			return fallback, nil
		}
		if v, ok := s.Settings(name); ok && v != nil {
			return v, nil
		}
		return fallback, nil
	}
	f["str::markdown"] = func(_ *blade.Env, args []any) (any, error) {
		src, err := blade.ToString(args[0])
		if err != nil {
			return nil, err
		}
		if len(args) < 2 {
			return Markdown(src)
		}
		options, _ := args[1].(phpstr.OrderedObject)
		input, safeLinks := "allow", false
		for _, kv := range options {
			switch kv.Key {
			case "html_input":
				input, _ = blade.ToString(kv.Value)
			case "allow_unsafe_links":
				safeLinks = kv.Value == false
			}
		}
		switch input {
		case "allow":
			if safeLinks {
				return nil, &blade.RenderError{Message: "Str::markdown with allow_unsafe_links but html_input allow is not supported"}
			}
			return Markdown(src)
		case "strip":
			return MarkdownStripped(src, safeLinks)
		}
		return nil, &blade.RenderError{Message: "Str::markdown html_input " + input + " is not supported"}
	}
	f[`app\support\panelurl::to`] = func(_ *blade.Env, args []any) (any, error) {
		if s.PanelURL == "" {
			return nil, nil
		}
		path, err := blade.ToString(args[0])
		if err != nil {
			return nil, err
		}
		link := strings.TrimRight(s.PanelURL, "/") + "/" + strings.TrimLeft(path, "/")
		if len(args) > 1 {
			entries, ok := args[1].(phpstr.OrderedObject)
			if ok && len(entries) > 0 {
				parts := make([]string, 0, len(entries))
				for _, kv := range entries {
					value, _ := blade.ToString(kv.Value)
					parts = append(parts, phpQueryEscape(kv.Key)+"="+phpQueryEscape(value))
				}
				link += "?" + strings.Join(parts, "&")
			}
		}
		return link, nil
	}
	f["get_defined_vars"] = func(env *blade.Env, _ []any) (any, error) {
		data := phpstr.OrderedObject{}
		for k, v := range env.Vars {
			data = append(data, phpstr.KeyValue{Key: k, Value: v})
		}
		return phpstr.OrderedObject{{Key: "__data", Value: data}}, nil
	}
	f[`illuminate\view\compilers\bladecompiler::render`] = func(env *blade.Env, args []any) (any, error) {
		if len(args) == 0 || args[0] == nil {
			return "", nil
		}
		src, err := blade.ToString(args[0])
		if err != nil {
			return nil, err
		}
		vars := map[string]any{}
		if len(args) > 1 {
			if data, ok := args[1].(phpstr.OrderedObject); ok {
				for _, kv := range data {
					vars[kv.Key] = kv.Value
				}
			}
		}
		return blade.Render(src, &blade.Env{Vars: vars, Funcs: env.Funcs})
	}
	return f
}

func phpQueryEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)>>4, 16)+strconv.FormatInt(int64(c)&15, 16)))
		}
	}
	return b.String()
}

func (s Site) Render(t Template, data map[string]any) (string, string, error) {
	funcs := s.funcs()
	vars := map[string]any{}
	for k, v := range data {
		vars[k] = v
	}
	subject, err := blade.Render(t.Subject, &blade.Env{Vars: vars, Funcs: funcs})
	if err != nil {
		return "", "", err
	}
	vars["body"] = t.Body
	body, err := blade.Render(t.Body, &blade.Env{Vars: vars, Funcs: funcs})
	if err != nil {
		return "", "", err
	}
	header, err := s.chrome("mail_header", vars, funcs)
	if err != nil {
		return "", "", err
	}
	footer, err := s.chrome("mail_footer", vars, funcs)
	if err != nil {
		return "", "", err
	}
	content, err := Markdown(strings.TrimSpace(body))
	if err != nil {
		return "", "", err
	}
	html := strings.TrimLeft(header+"\n"+content+"\n"+footer+"\n", " \t\r\n")
	return subject, html, nil
}

func (s Site) chrome(key string, vars map[string]any, funcs map[string]blade.Func) (string, error) {
	if s.Settings == nil {
		return "", nil
	}
	v, ok := s.Settings(key)
	if !ok || v == nil {
		return "", nil
	}
	src, err := blade.ToString(v)
	if err != nil || src == "" {
		return "", err
	}
	return blade.Render(src, &blade.Env{Vars: map[string]any{}, Funcs: funcs})
}
