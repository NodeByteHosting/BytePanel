package laravel

import (
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

type fixtures struct {
	AppKey    string `json:"app_key"`
	Encrypted []struct {
		Plain   string `json:"plain"`
		Payload string `json:"payload"`
	} `json:"encrypted"`
	Passwords []struct {
		Plain string `json:"plain"`
		Hash  string `json:"hash"`
	} `json:"passwords"`
	SignedRelative string `json:"signed_relative"`
	SessionToken   struct {
		Token string `json:"token"`
		Hash  string `json:"hash"`
	} `json:"session_token"`
}

func load(t *testing.T) fixtures {
	t.Helper()
	raw, err := os.ReadFile("testdata/laravel.json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixtures
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestDecryptsPayloadsMadeByLaravel(t *testing.T) {
	f := load(t)
	enc, err := NewEncrypter(f.AppKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range f.Encrypted {
		got, err := enc.DecryptString(c.Payload)
		if err != nil {
			t.Fatalf("decrypt %q: %v", c.Plain, err)
		}
		if got != c.Plain {
			t.Fatalf("got %q, want %q", got, c.Plain)
		}
	}
}

func TestEncryptRoundTripsAndRejectsTampering(t *testing.T) {
	f := load(t)
	enc, _ := NewEncrypter(f.AppKey)

	sealed, err := enc.EncryptString("sk_live_secret")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := enc.DecryptString(sealed)
	if err != nil || plain != "sk_live_secret" {
		t.Fatalf("round trip failed: %q %v", plain, err)
	}

	other, _ := NewEncrypter("base64:" + strings.Repeat("A", 43) + "=")
	if _, err := other.DecryptString(sealed); err != ErrInvalidMAC {
		t.Fatalf("wrong key should fail the MAC check, got %v", err)
	}
	if _, err := enc.DecryptString("bm90IGpzb24="); err != ErrInvalidPayload {
		t.Fatalf("garbage should be an invalid payload, got %v", err)
	}
}

func TestChecksLaravelPasswordHashes(t *testing.T) {
	f := load(t)
	for _, c := range f.Passwords {
		if !CheckPassword(c.Hash, c.Plain) {
			t.Fatalf("hash for %q did not verify", c.Plain)
		}
		if CheckPassword(c.Hash, c.Plain+"x") {
			t.Fatalf("wrong password verified for %q", c.Plain)
		}
	}

	hash, err := HashPassword("new password")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$2y$12$") || !CheckPassword(hash, "new password") {
		t.Fatalf("new hash is not Laravel-compatible: %s", hash)
	}
}

func TestSessionTokenHashMatchesLaravel(t *testing.T) {
	f := load(t)
	if got := SessionTokenHash(f.SessionToken.Token); got != f.SessionToken.Hash {
		t.Fatalf("got %s, want %s", got, f.SessionToken.Hash)
	}
}

func TestValidatesAndProducesLaravelSignedURLs(t *testing.T) {
	f := load(t)
	signer := NewSigner(f.AppKey)

	path, rawQuery, _ := strings.Cut(f.SignedRelative, "?")
	if !signer.Valid(path, rawQuery, time.Now()) {
		t.Fatal("Laravel-signed URL was rejected")
	}
	if signer.Valid(path, strings.Replace(rawQuery, "expires=", "expires=1", 1), time.Now()) {
		t.Fatal("tampered URL was accepted")
	}

	values, _ := url.ParseQuery(rawQuery)
	expires, _ := time.Parse(time.RFC3339, "1970-01-01T00:00:00Z")
	expires = expires.Add(time.Duration(mustInt(t, values.Get("expires"))) * time.Second)
	if got := signer.Sign(path, nil, expires); got != f.SignedRelative {
		t.Fatalf("signature differs from Laravel:\n got %s\nwant %s", got, f.SignedRelative)
	}

	expired := signer.Sign("/x", url.Values{"a": {"b c"}}, time.Now().Add(-time.Minute))
	p, q, _ := strings.Cut(expired, "?")
	if signer.Valid(p, q, time.Now()) {
		t.Fatal("expired URL was accepted")
	}
}

func mustInt(t *testing.T, raw string) int64 {
	t.Helper()
	var n int64
	for _, c := range raw {
		n = n*10 + int64(c-'0')
	}
	return n
}
