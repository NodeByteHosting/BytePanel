package router

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"nodebytehosting/bytepay-backend/internal/reqctx"
)

type Mode string

const (
	ModeLaravel Mode = "laravel"
	ModeShadow  Mode = "shadow"
	ModeGo      Mode = "go"
)

type Route struct {
	Group   string
	Pattern string
	Handler http.Handler
	Native  bool
}

type Router struct {
	mux      *http.ServeMux
	proxy    *httputil.ReverseProxy
	upstream *url.URL
	client   *http.Client
	modes    map[string]Mode
	log      *slog.Logger
	stats    sync.Map
	routes   []Route
}

type groupStats struct {
	Go       atomic.Int64
	Laravel  atomic.Int64
	Matched  atomic.Int64
	Mismatch atomic.Int64
	Deferred atomic.Int64
}

func New(upstream string, modes map[string]string, log *slog.Logger) (*Router, error) {
	var target *url.URL
	if upstream != "" {
		parsed, err := url.Parse(upstream)
		if err != nil {
			return nil, err
		}
		target = parsed
	}

	transport := &http.Transport{
		Proxy:               nil,
		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	}

	r := &Router{
		mux:      http.NewServeMux(),
		upstream: target,
		client:   &http.Client{Transport: transport, Timeout: 60 * time.Second},
		modes:    map[string]Mode{},
		log:      log,
	}
	for group, mode := range modes {
		r.modes[group] = Mode(mode)
	}

	r.proxy = &httputil.ReverseProxy{
		Rewrite:       r.rewrite,
		Transport:     transport,
		FlushInterval: 100 * time.Millisecond,
		ErrorHandler: func(w http.ResponseWriter, req *http.Request, err error) {
			r.log.Error("laravel upstream failed", "path", req.URL.Path, "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"message": "The billing service is unavailable.", "code": "upstream_unavailable"})
		},
	}

	r.mux.HandleFunc("GET /healthz", r.health)
	r.mux.Handle("/", http.HandlerFunc(r.toLaravel("")))
	r.mux.HandleFunc("/api/internal/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"message": ""})
	})
	return r, nil
}

func (r *Router) Handle(route Route) {
	r.routes = append(r.routes, route)
	r.mux.Handle(route.Pattern, r.dispatch(route))
}

func (r *Router) Routes() []Route {
	return slices.Clone(r.routes)
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mux.ServeHTTP(w, req)
}

func (r *Router) Standalone() bool {
	return r.upstream == nil
}

func (r *Router) mode(group string) Mode {
	if r.upstream == nil {
		return ModeGo
	}
	if mode, ok := r.modes[group]; ok {
		return mode
	}
	if mode, ok := r.modes["*"]; ok {
		return mode
	}
	return ModeLaravel
}

func (r *Router) dispatch(route Route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		stats := r.statsFor(route.Group)
		mode := r.mode(route.Group)
		if route.Native {
			mode = ModeGo
		}
		switch mode {
		case ModeGo:
			stats.Go.Add(1)
			laravel := r.toLaravel(route.Group)
			route.Handler.ServeHTTP(w, req.WithContext(reqctx.WithLaravel(req.Context(), func(w http.ResponseWriter, req *http.Request) {
				stats.Go.Add(-1)
				stats.Deferred.Add(1)
				laravel(w, req)
			})))
		case ModeShadow:
			if req.Method != http.MethodGet && req.Method != http.MethodHead {
				r.toLaravel(route.Group)(w, req)
				return
			}
			r.shadow(route, w, req)
		default:
			r.toLaravel(route.Group)(w, req)
		}
	})
}

func (r *Router) toLaravel(group string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if r.upstream == nil {
			if group == "" {
				writeJSON(w, http.StatusNotFound, map[string]string{"message": "The route " + strings.TrimPrefix(req.URL.Path, "/") + " could not be found."})
				return
			}
			r.log.Warn("request needs laravel in standalone mode", "group", group, "method", req.Method, "path", req.URL.Path)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"message": "This feature is not available yet.", "code": "laravel_required"})
			return
		}
		if group != "" {
			r.statsFor(group).Laravel.Add(1)
		}
		r.proxy.ServeHTTP(w, req)
	}
}

func (r *Router) shadow(route Route, w http.ResponseWriter, req *http.Request) {
	stats := r.statsFor(route.Group)
	stats.Laravel.Add(1)

	out, err := http.NewRequestWithContext(req.Context(), req.Method, r.upstream.ResolveReference(&url.URL{Path: req.URL.Path, RawQuery: req.URL.RawQuery}).String(), nil)
	if err != nil {
		r.proxy.ServeHTTP(w, req)
		return
	}
	out.Header = req.Header.Clone()
	out.Header.Del("Accept-Encoding")
	out.Host = req.Host
	r.forwardedHeaders(req, out)

	resp, err := r.client.Do(out)
	if err != nil {
		r.log.Error("laravel upstream failed", "path", req.URL.Path, "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": "The billing service is unavailable.", "code": "upstream_unavailable"})
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}

	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	w.Write(body)

	var deferred atomic.Bool
	ctx := reqctx.WithShadow(context.WithoutCancel(req.Context()))
	ctx = reqctx.WithLaravel(ctx, func(http.ResponseWriter, *http.Request) { deferred.Store(true) })
	clone := req.Clone(ctx)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				r.log.Error("shadow handler panicked", "group", route.Group, "path", req.URL.Path, "panic", p)
			}
		}()
		recorder := httptest.NewRecorder()
		route.Handler.ServeHTTP(recorder, clone)
		if deferred.Load() {
			stats.Deferred.Add(1)
			return
		}

		diff := Compare(resp.StatusCode, body, recorder.Code, recorder.Body.Bytes())
		if diff == "" {
			stats.Matched.Add(1)
			r.log.Debug("shadow match", "group", route.Group, "path", req.URL.Path)
			return
		}
		stats.Mismatch.Add(1)
		r.log.Warn("shadow mismatch", "group", route.Group, "path", req.URL.Path, "query", req.URL.RawQuery, "diff", diff)
	}()
}

func (r *Router) rewrite(pr *httputil.ProxyRequest) {
	pr.SetURL(r.upstream)
	pr.Out.Host = pr.In.Host
	r.forwardedHeaders(pr.In, pr.Out)
}

func (r *Router) forwardedHeaders(in, out *http.Request) {
	client, _, err := net.SplitHostPort(in.RemoteAddr)
	if err != nil {
		client = in.RemoteAddr
	}
	if prior := in.Header.Get("X-Forwarded-For"); prior != "" {
		out.Header.Set("X-Forwarded-For", prior+", "+client)
	} else {
		out.Header.Set("X-Forwarded-For", client)
	}
	if host := in.Header.Get("X-Forwarded-Host"); host != "" {
		out.Header.Set("X-Forwarded-Host", host)
	} else {
		out.Header.Set("X-Forwarded-Host", in.Host)
	}
	proto := in.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "http"
		if in.TLS != nil {
			proto = "https"
		}
	}
	out.Header.Set("X-Forwarded-Proto", proto)
}

func (r *Router) statsFor(group string) *groupStats {
	value, _ := r.stats.LoadOrStore(group, &groupStats{})
	return value.(*groupStats)
}

func (r *Router) health(w http.ResponseWriter, _ *http.Request) {
	groups := map[string]any{}
	r.stats.Range(func(key, value any) bool {
		s := value.(*groupStats)
		groups[key.(string)] = map[string]any{
			"mode":     r.mode(key.(string)),
			"go":       s.Go.Load(),
			"laravel":  s.Laravel.Load(),
			"matched":  s.Matched.Load(),
			"mismatch": s.Mismatch.Load(),
			"deferred": s.Deferred.Load(),
		}
		return true
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "standalone": r.upstream == nil, "groups": groups})
}

func Compare(laravelStatus int, laravelBody []byte, goStatus int, goBody []byte) string {
	if laravelStatus != goStatus {
		return "status " + itoa(laravelStatus) + " != " + itoa(goStatus)
	}

	var a, b any
	decoderA := json.NewDecoder(bytes.NewReader(laravelBody))
	decoderA.UseNumber()
	decoderB := json.NewDecoder(bytes.NewReader(goBody))
	decoderB.UseNumber()
	errA := decoderA.Decode(&a)
	errB := decoderB.Decode(&b)
	if errA != nil || errB != nil {
		if bytes.Equal(bytes.TrimSpace(laravelBody), bytes.TrimSpace(goBody)) {
			return ""
		}
		return "non-JSON bodies differ"
	}
	return diffJSON("$", a, b)
}

func diffJSON(path string, a, b any) string {
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok {
			return path + ": object vs " + kind(b)
		}
		for key, value := range av {
			other, exists := bv[key]
			if !exists {
				return path + "." + key + ": missing in Go"
			}
			if d := diffJSON(path+"."+key, value, other); d != "" {
				return d
			}
		}
		for key := range bv {
			if _, exists := av[key]; !exists {
				return path + "." + key + ": extra in Go"
			}
		}
		return ""
	case []any:
		bv, ok := b.([]any)
		if !ok {
			return path + ": array vs " + kind(b)
		}
		if len(av) != len(bv) {
			return path + ": length " + itoa(len(av)) + " != " + itoa(len(bv))
		}
		for i := range av {
			if d := diffJSON(path+"["+itoa(i)+"]", av[i], bv[i]); d != "" {
				return d
			}
		}
		return ""
	case json.Number:
		bv, ok := b.(json.Number)
		if !ok {
			return path + ": number vs " + kind(b)
		}
		x, errX := av.Float64()
		y, errY := bv.Float64()
		if errX != nil || errY != nil || x != y {
			return path + ": " + av.String() + " != " + bv.String()
		}
		return ""
	default:
		if a != b {
			return path + ": " + short(a) + " != " + short(b)
		}
		return ""
	}
}

func kind(v any) string {
	switch v.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case json.Number:
		return "number"
	case string:
		return "string"
	case bool:
		return "bool"
	case nil:
		return "null"
	}
	return "unknown"
}

func short(v any) string {
	raw, _ := json.Marshal(v)
	s := string(raw)
	if len(s) > 80 {
		s = s[:77] + "..."
	}
	return strings.ReplaceAll(s, "\n", " ")
}

func itoa(n int) string {
	raw, _ := json.Marshal(n)
	return string(raw)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}
