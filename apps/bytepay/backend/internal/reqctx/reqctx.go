package reqctx

import (
	"context"
	"net/http"
)

type key int

const (
	shadowKey key = iota
	userKey
	sessionKey
	clientIPKey
	laravelKey
	panelOriginKey
	referralKey
	consoleKey
	requestKey
)

func WithShadow(ctx context.Context) context.Context {
	return context.WithValue(ctx, shadowKey, true)
}

func IsShadow(ctx context.Context) bool {
	shadow, _ := ctx.Value(shadowKey).(bool)
	return shadow
}

func WithLaravel(ctx context.Context, handler http.HandlerFunc) context.Context {
	return context.WithValue(ctx, laravelKey, handler)
}

func ToLaravel(w http.ResponseWriter, r *http.Request) {
	if handler, ok := r.Context().Value(laravelKey).(http.HandlerFunc); ok {
		handler(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	w.Write([]byte(`{"message":"The billing service is unavailable.","code":"upstream_unavailable"}`))
}

func WithUserID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, userKey, id)
}

func UserID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userKey).(int64)
	return id, ok
}

func WithSessionID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, sessionKey, id)
}

func SessionID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(sessionKey).(int64)
	return id, ok
}

func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey, ip)
}

func ClientIP(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey).(string)
	return ip
}

func WithPanelOrigin(ctx context.Context, origin string) context.Context {
	return context.WithValue(ctx, panelOriginKey, origin)
}

func PanelOrigin(ctx context.Context) string {
	origin, _ := ctx.Value(panelOriginKey).(string)
	return origin
}

func WithReferral(ctx context.Context, code string) context.Context {
	return context.WithValue(ctx, referralKey, code)
}

func Referral(ctx context.Context) string {
	code, _ := ctx.Value(referralKey).(string)
	return code
}

func WithConsole(ctx context.Context) context.Context {
	return context.WithValue(ctx, consoleKey, true)
}

func Console(ctx context.Context) bool {
	console, _ := ctx.Value(consoleKey).(bool)
	return console
}

type consoleAuditsKey struct{}

func WithConsoleAudits(ctx context.Context) context.Context {
	return context.WithValue(ctx, consoleAuditsKey{}, true)
}

func ConsoleAudits(ctx context.Context) bool {
	on, _ := ctx.Value(consoleAuditsKey{}).(bool)
	return on
}

func WithRequest(ctx context.Context, r *http.Request) context.Context {
	return context.WithValue(ctx, requestKey, r)
}

func Request(ctx context.Context) *http.Request {
	r, _ := ctx.Value(requestKey).(*http.Request)
	return r
}
