package gateways

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"nodebytehosting/bytepay-backend/internal/payments"
)

func sign(secret, timestamp, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "." + payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestValidStripeSignature(t *testing.T) {
	payload := `{"type":"payment_intent.succeeded"}`
	good := sign("whsec_a", "1700000000", payload)
	cases := []struct {
		name, header, secret string
		want                 bool
	}{
		{"valid", "t=1700000000,v1=" + good, "whsec_a", true},
		{"last v1 wins", "t=1700000000,v1=" + good + ",v1=deadbeef", "whsec_a", false},
		{"rotated secret", "t=1700000000,v0=x,v1=" + good, "whsec_a", true},
		{"wrong secret", "t=1700000000,v1=" + good, "whsec_b", false},
		{"missing timestamp", "v1=" + good, "whsec_a", false},
		{"empty header", "", "whsec_a", false},
		{"empty secret", "t=1700000000,v1=" + sign("", "1700000000", payload), "", false},
		{"tampered timestamp", "t=1700000001,v1=" + good, "whsec_a", false},
	}
	for _, c := range cases {
		if got := ValidStripeSignature([]byte(payload), c.header, c.secret); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCents(t *testing.T) {
	if got := payments.Cents(1200); got != int64(12) {
		t.Errorf("1200: got %#v", got)
	}
	if got := payments.Cents(1249); got != 12.49 {
		t.Errorf("1249: got %#v", got)
	}
}

func TestLooseEqualsID(t *testing.T) {
	cases := []struct {
		value any
		want  bool
	}{
		{"12", true}, {" 12", true}, {"12.0", true}, {"12abc", false}, {"13", false}, {nil, false}, {true, true}, {"", false},
	}
	for _, c := range cases {
		if got := looseEqualsID(c.value, 12); got != c.want {
			t.Errorf("%#v: got %v, want %v", c.value, got, c.want)
		}
	}
}
