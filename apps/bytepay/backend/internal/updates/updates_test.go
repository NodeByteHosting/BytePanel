package updates

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.0.1", "1.0.0", true},
		{"1.10.0", "1.9.0", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "1.0.0-beta2", true},
		{"1.0.0-beta2", "1.0.0", false},
		{"1.0.0-beta10", "1.0.0-beta2", true},
		{"1.0.0-beta.2", "1.0.0-beta.10", false},
		{"1.0.0-rc1", "1.0.0-beta2", true},
		{"1.0.0", "development", false},
		{"1.0.0", "main@0123456", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestLatest(t *testing.T) {
	calls, broken := 0, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if broken {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		io.WriteString(w, `{"products":{"panel":{"stable":{"version":"9.0.0"}},"bytepay":{"stable":{"version":"1.0.0"},"beta":{"version":"1.1.0-beta1"}}}}`)
	}))
	defer server.Close()
	checker := New(server.URL)
	expect := func(running, want string, refresh, fails bool) {
		t.Helper()
		got, err := checker.Latest(context.Background(), running, refresh)
		if (err != nil) != fails {
			t.Fatalf("error = %v", err)
		}
		if got == nil || got.Version != want {
			t.Fatalf("running %s: got %+v, want %s", running, got, want)
		}
	}
	expect("0.9.0", "1.0.0", false, false)
	expect("1.0.0-beta1", "1.1.0-beta1", false, false)
	if calls != 1 {
		t.Errorf("asked %d times, want 1", calls)
	}
	broken = true
	expect("0.9.0", "1.0.0", true, true)
	expect("0.9.0", "1.0.0", false, false)
	if calls != 2 {
		t.Errorf("asked %d times, want 2", calls)
	}
}
