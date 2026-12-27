package laravel

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	cases := []struct {
		remote, forwarded string
		trusted           []string
		want              string
	}{
		{"203.0.113.9:5000", "198.51.100.1", nil, "203.0.113.9"},
		{"10.0.0.2:5000", "198.51.100.1", []string{"10.0.0.0/8"}, "198.51.100.1"},
		{"10.0.0.2:5000", "198.51.100.1, 10.0.0.7", []string{"10.0.0.0/8"}, "198.51.100.1"},
		{"10.0.0.2:5000", "", []string{"*"}, "10.0.0.2"},
		{"10.0.0.2:5000", "10.0.0.5", []string{"10.0.0.0/8"}, "10.0.0.5"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = c.remote
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := ClientIP(r, c.trusted); got != c.want {
			t.Errorf("%s via %q: got %s, want %s", c.remote, c.forwarded, got, c.want)
		}
	}
}
