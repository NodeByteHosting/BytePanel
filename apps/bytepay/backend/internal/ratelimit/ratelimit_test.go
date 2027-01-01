package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nodebytehosting/bytepay-backend/internal/reqctx"
)

func TestThrottleMatchesLaravelWindow(t *testing.T) {
	now := time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC)
	l := &Limiter{windows: map[string]*window{}, now: func() time.Time { return now }}
	h := l.Throttle(2, 1, "kb")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	request := func(user int64) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/client/knowledgebase", nil)
		r = r.WithContext(reqctx.WithUserID(r.Context(), user))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	if rec := request(1); rec.Code != 200 || rec.Header().Get("X-RateLimit-Remaining") != "1" {
		t.Fatalf("first hit: %d remaining %q", rec.Code, rec.Header().Get("X-RateLimit-Remaining"))
	}
	request(1)
	rec := request(1)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("third hit should be limited, got %d retry %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if other := request(2); other.Code != 200 {
		t.Fatalf("other users keep their own window, got %d", other.Code)
	}

	now = now.Add(61 * time.Second)
	if rec := request(1); rec.Code != 200 {
		t.Fatalf("window should reset after decay, got %d", rec.Code)
	}
}

func TestShadowRequestsAreNotCounted(t *testing.T) {
	l := &Limiter{windows: map[string]*window{}, now: time.Now}
	h := l.Throttle(1, 1, "kb")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	for i := 0; i < 3; i++ {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r = r.WithContext(reqctx.WithShadow(r.Context()))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != 200 {
			t.Fatalf("shadow request %d was throttled", i)
		}
	}
}
