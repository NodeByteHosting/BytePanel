package links

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
)

func TestURLEncodeMatchesPHP(t *testing.T) {
	cases := map[string]string{
		"a.b-c_d":            "a.b-c_d",
		"jo~e+x@mail.test":   "jo%7Ee%2Bx%40mail.test",
		"two words/é":        "two+words%2F%C3%A9",
		"":                   "",
		"!*'();:@&=+$,/?#[]": "%21%2A%27%28%29%3B%3A%40%26%3D%2B%24%2C%2F%3F%23%5B%5D",
	}
	for in, want := range cases {
		if got := URLEncode(in); got != want {
			t.Errorf("URLEncode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBasePrefersPanelOrigin(t *testing.T) {
	l := New(laravel.NewSigner("key"), "https://panel.test/")
	r := httptest.NewRequest("POST", "/", nil)
	if got := l.Base(r); got != "https://panel.test" {
		t.Fatalf("Base = %q", got)
	}
	r.Header.Set("X-Panel-Origin", "https://other.test")
	if got := l.Base(r); got != "https://other.test" {
		t.Fatalf("Base = %q", got)
	}
	r.Header.Set("X-Panel-Origin", "https://other.test/path")
	if got := l.Base(r); got != "https://panel.test" {
		t.Fatalf("Base = %q", got)
	}
}

func TestVerificationLinkValidates(t *testing.T) {
	signer := laravel.NewSigner("base64:dGVzdC1rZXk=")
	l := New(signer, "https://panel.test")
	now := time.Now()
	link := l.Verification(httptest.NewRequest("POST", "/", nil), 7, "user@example.test", now)
	parsed, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(link, "https://panel.test/verify-email?id=7&hash=") {
		t.Fatalf("unexpected link %q", link)
	}
	q := parsed.Query()
	path := "/api/v1/client/auth/email/verify/" + q.Get("id") + "/" + q.Get("hash")
	raw := "expires=" + q.Get("expires") + "&signature=" + q.Get("signature")
	if !signer.Valid(path, raw, now) {
		t.Fatal("signature did not validate")
	}
	if signer.Valid(path, raw, now.Add(61*time.Minute)) {
		t.Fatal("expired signature validated")
	}
}
