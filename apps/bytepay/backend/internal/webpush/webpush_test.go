package webpush

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	webpush "github.com/SherClockHolmes/webpush-go"
)

func TestPanelURL(t *testing.T) {
	app := "https://core.nodebyte.test"
	cases := map[string]any{
		"":                 nil,
		"/invoices/4":      "/invoices/4",
		"//evil.example/x": nil,
		"https://core.nodebyte.test/services/2?a=1": "/services/2?a=1",
		"https://CORE.nodebyte.test/admin/tickets":  "https://CORE.nodebyte.test/admin/tickets",
		"https://other.example/page":                "https://other.example/page",
		"javascript:alert(1)":                       nil,
		"relative/path":                             nil,
	}
	for in, want := range cases {
		if got := PanelURL(in, app); got != want {
			t.Errorf("PanelURL(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSendSignsAndEncrypts(t *testing.T) {
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusGone)
	}))
	defer srv.Close()

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	s := &Sender{appURL: "https://core.nodebyte.test", http: srv.Client()}
	result := s.sendWith(t.Context(), Subscription{Endpoint: srv.URL + "/push/abc", P256dh: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), Auth: base64.RawURLEncoding.EncodeToString(auth)}, []byte(`{"title":"x"}`), public, private)
	if result.OK || !result.Expired {
		t.Fatalf("410 should mark the subscription expired: %+v", result)
	}
	if got == nil {
		t.Fatal("no request reached the push service")
	}
	if got.Header.Get("Content-Encoding") != "aes128gcm" || got.Header.Get("TTL") != "2419200" {
		t.Fatalf("headers %v", got.Header)
	}
	if a := got.Header.Get("Authorization"); !strings.HasPrefix(a, "vapid t=") || !strings.Contains(a, "k="+public) {
		t.Fatalf("authorization %q", a)
	}
}
