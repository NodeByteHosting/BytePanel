package router

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
)

func newTestRouter(t *testing.T, mode string, laravelBody string) (*Router, *atomic.Int64) {
	t.Helper()
	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Seen-Proto", r.Header.Get("X-Forwarded-Proto"))
		io.WriteString(w, laravelBody)
	}))
	t.Cleanup(upstream.Close)

	r, err := New(upstream.URL, map[string]string{"catalog": mode}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	r.Handle(Route{Group: "catalog", Pattern: "GET /api/v1/catalog", Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"data":{"price":10,"name":"x"}}`)
	})})
	return r, &hits
}

func waitFor(t *testing.T, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

func TestShadowServesLaravelAndCountsMatches(t *testing.T) {
	r, hits := newTestRouter(t, "shadow", `{"data":{"name":"x","price":10.0}}`)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/catalog", nil))

	if rec.Body.String() != `{"data":{"name":"x","price":10.0}}` || hits.Load() != 1 {
		t.Fatalf("client should get Laravel's response, got %q (hits %d)", rec.Body.String(), hits.Load())
	}
	waitFor(t, func() bool { return r.statsFor("catalog").Matched.Load() == 1 })
}

func TestShadowFlagsDifferences(t *testing.T) {
	r, _ := newTestRouter(t, "shadow", `{"data":{"name":"x","price":11}}`)

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/catalog", nil))

	waitFor(t, func() bool { return r.statsFor("catalog").Mismatch.Load() == 1 })
}

func TestGoModeNeverCallsLaravel(t *testing.T) {
	r, hits := newTestRouter(t, "go", `{}`)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/catalog", nil))

	if hits.Load() != 0 || rec.Body.String() != `{"data":{"price":10,"name":"x"}}` {
		t.Fatalf("go mode hit Laravel %d times, body %q", hits.Load(), rec.Body.String())
	}
}

func TestUnportedRoutesAndWritesGoToLaravel(t *testing.T) {
	r, hits := newTestRouter(t, "shadow", `{"ok":true}`)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/client/cart/checkout", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	r.ServeHTTP(rec, req)

	if hits.Load() != 1 || rec.Body.String() != `{"ok":true}` {
		t.Fatalf("expected proxy to Laravel, hits %d body %q", hits.Load(), rec.Body.String())
	}
	if rec.Header().Get("X-Seen-Proto") != "https" {
		t.Fatalf("original scheme was not forwarded, got %q", rec.Header().Get("X-Seen-Proto"))
	}
}

func TestGoHandlerCanHandOneRequestToLaravel(t *testing.T) {
	r, hits := newTestRouter(t, "go", `{"from":"laravel"}`)
	r.Handle(Route{Group: "catalog", Pattern: "GET /api/v1/catalog/{id}", Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.PathValue("id") == "legacy" {
			reqctx.ToLaravel(w, req)
			return
		}
		io.WriteString(w, `{"from":"go"}`)
	})})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/catalog/legacy", nil))
	if hits.Load() != 1 || rec.Body.String() != `{"from":"laravel"}` {
		t.Fatalf("expected Laravel to answer, hits %d body %q", hits.Load(), rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/catalog/7", nil))
	if hits.Load() != 1 || rec.Body.String() != `{"from":"go"}` {
		t.Fatalf("expected Go to answer, hits %d body %q", hits.Load(), rec.Body.String())
	}
	if s := r.statsFor("catalog"); s.Deferred.Load() != 1 || s.Go.Load() != 1 {
		t.Fatalf("stats go=%d deferred=%d", s.Go.Load(), s.Deferred.Load())
	}
}

func TestShadowSkipsComparisonWhenGoDefers(t *testing.T) {
	r, _ := newTestRouter(t, "shadow", `{"from":"laravel"}`)
	r.Handle(Route{Group: "catalog", Pattern: "GET /api/v1/catalog/{id}", Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		reqctx.ToLaravel(w, req)
	})})

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/catalog/legacy", nil))
	waitFor(t, func() bool { return r.statsFor("catalog").Deferred.Load() == 1 })
	if r.statsFor("catalog").Mismatch.Load() != 0 {
		t.Fatal("a deferred shadow request must not count as a mismatch")
	}
}

func TestCompareTreatsEqualNumbersAsEqual(t *testing.T) {
	if d := Compare(200, []byte(`{"a":[1,2.50,null]}`), 200, []byte(`{"a":[1.0,2.5,null]}`)); d != "" {
		t.Fatalf("expected equal, got %s", d)
	}
	if d := Compare(200, []byte(`{"a":1}`), 404, []byte(`{"a":1}`)); d == "" {
		t.Fatal("status difference not reported")
	}
	if d := Compare(200, []byte(`{"a":{"b":1}}`), 200, []byte(`{"a":{"c":1}}`)); d != "$.a.b: missing in Go" {
		t.Fatalf("unexpected diff %q", d)
	}
}

func TestInternalRoutesAreNotReachableThroughTheRouter(t *testing.T) {
	r, hits := newTestRouter(t, "go", `{}`)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/internal/events", nil))
	if rec.Code != http.StatusNotFound || hits.Load() != 0 {
		t.Fatalf("internal route reached Laravel: status %d hits %d", rec.Code, hits.Load())
	}
}

func TestStandaloneServesGoAndRefusesLaravel(t *testing.T) {
	r, err := New("", map[string]string{"*": "laravel"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	r.Handle(Route{Group: "catalog", Pattern: "GET /api/v1/catalog", Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"data":[]}`)
	})})
	r.Handle(Route{Group: "catalog", Pattern: "GET /api/v1/catalog/legacy", Handler: http.HandlerFunc(reqctx.ToLaravel)})

	for _, c := range []struct {
		path string
		code int
	}{{"/api/v1/catalog", http.StatusOK}, {"/api/v1/catalog/legacy", http.StatusServiceUnavailable}, {"/api/v1/unknown", http.StatusNotFound}} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.code {
			t.Errorf("%s: status %d, want %d", c.path, rec.Code, c.code)
		}
	}
}

func TestDeferredRequestKeepsBodyAfterGoReadsIt(t *testing.T) {
	var received string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		received = string(b)
		io.WriteString(w, `{}`)
	}))
	defer upstream.Close()
	r, err := New(upstream.URL, map[string]string{"catalog": "go"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	r.Handle(Route{Group: "catalog", Pattern: "POST /api/v1/catalog", Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		laravel.ReadInput(req)
		reqctx.ToLaravel(w, req)
	})})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/catalog", strings.NewReader(`{"plan_id":2}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || received != `{"plan_id":2}` {
		t.Fatalf("status %d, upstream got %q", rec.Code, received)
	}
}

func TestNativeRoutesIgnoreRouteModes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer upstream.Close()
	r, err := New(upstream.URL, map[string]string{"*": "laravel"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	r.Handle(Route{Group: "account", Pattern: "GET /native", Native: true, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/native", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("native route went to laravel: %d", rec.Code)
	}
}
