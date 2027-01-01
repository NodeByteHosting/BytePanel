package ratelimit

import (
	"crypto/sha1"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
)

type window struct {
	hits    int
	resetAt time.Time
}

type Limiter struct {
	mu      sync.Mutex
	windows map[string]*window
	now     func() time.Time
}

func New() *Limiter {
	l := &Limiter{windows: map[string]*window{}, now: time.Now}
	go l.sweep()
	return l
}

func (l *Limiter) sweep() {
	for range time.Tick(time.Minute) {
		now := l.now()
		l.mu.Lock()
		for key, w := range l.windows {
			if !now.Before(w.resetAt) {
				delete(l.windows, key)
			}
		}
		l.mu.Unlock()
	}
}

func (l *Limiter) attempt(key string, limit int, decay time.Duration) (allowed bool, remaining int, retryAfter int, resetAt time.Time) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.windows[key]
	if !ok || !now.Before(w.resetAt) {
		w = &window{resetAt: now.Add(decay)}
		l.windows[key] = w
	}
	if w.hits >= limit {
		retry := int(w.resetAt.Sub(now).Seconds() + 0.999)
		return false, 0, max(retry, 0), w.resetAt
	}
	w.hits++
	return true, limit - w.hits, 0, w.resetAt
}

func signature(r *http.Request) string {
	if user, ok := reqctx.UserID(r.Context()); ok {
		return sha1Hex(strconv.FormatInt(user, 10))
	}
	ip := reqctx.ClientIP(r.Context())
	if ip == "" {
		ip = peerIP(r)
	}
	return sha1Hex("|" + ip)
}

func sha1Hex(value string) string {
	sum := sha1.Sum([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (l *Limiter) Throttle(limit int, decayMinutes int, prefix string) func(http.Handler) http.Handler {
	decay := time.Duration(decayMinutes) * time.Minute
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if reqctx.IsShadow(r.Context()) {
				next.ServeHTTP(w, r)
				return
			}
			allowed, remaining, retryAfter, resetAt := l.attempt(prefix+signature(r), limit, decay)
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetAt.Unix(), 10))
				laravel.WriteError(w, http.StatusTooManyRequests, "Too Many Attempts.", "")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func peerIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
