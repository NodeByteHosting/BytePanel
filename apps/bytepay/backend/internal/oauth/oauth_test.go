package oauth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDefuseMatchesPHP(t *testing.T) {
	raw, err := os.ReadFile("testdata/defuse.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Key     string
		Vectors []struct{ Plain, Cipher string }
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	key, _ := base64.StdEncoding.DecodeString(data.Key)
	for _, v := range data.Vectors {
		plain, err := DefuseDecryptWithPassword(v.Cipher, key)
		if err != nil {
			t.Fatalf("decrypting PHP ciphertext: %v", err)
		}
		if string(plain) != v.Plain {
			t.Fatalf("got %q want %q", plain, v.Plain)
		}
		again, err := DefuseEncryptWithPassword([]byte(v.Plain), key)
		if err != nil {
			t.Fatal(err)
		}
		round, err := DefuseDecryptWithPassword(again, key)
		if err != nil || string(round) != v.Plain {
			t.Fatalf("round trip failed: %v", err)
		}
	}
	if _, err := DefuseDecryptWithPassword(data.Vectors[0].Cipher, []byte("wrong")); err == nil {
		t.Fatal("wrong key accepted")
	}
	if _, err := DefuseDecryptWithPassword("zz", key); err == nil {
		t.Fatal("bad hex accepted")
	}
}

func TestJWTRoundTrip(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1762430000, 123456000)
	token, err := Sign(key, Claims{Audience: []string{"client"}, ID: "jti", Subject: "5", IssuedAt: now, NotAfter: now, Expires: now.AddDate(1, 0, 0), Scopes: []string{"profile"}})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[1])
	if want := `{"aud":"client","jti":"jti","iat":1762430000.123456,"nbf":1762430000.123456,"exp":1793966000.123456,"sub":"5","scopes":["profile"]}`; string(payload) != want {
		t.Fatalf("payload\n got %s\nwant %s", payload, want)
	}
	claims, err := Verify(&key.PublicKey, token, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "5" || claims.Audience[0] != "client" || claims.Scopes[0] != "profile" {
		t.Fatalf("claims %+v", claims)
	}
	if _, err := Verify(&key.PublicKey, token, now.AddDate(2, 0, 0)); err == nil {
		t.Fatal("expired token accepted")
	}
	if _, err := Verify(&key.PublicKey, token[:len(token)-2]+"xx", now); err == nil {
		t.Fatal("tampered token accepted")
	}
}
