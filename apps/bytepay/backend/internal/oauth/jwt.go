package oauth

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

type Claims struct {
	Audience []string
	ID       string
	Subject  string
	IssuedAt time.Time
	NotAfter time.Time
	Expires  time.Time
	Scopes   []string
}

func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return strings.TrimRight(b.String(), "\n")
}

func phpDate(t time.Time) string {
	micro := t.Nanosecond() / 1000
	if micro == 0 {
		return strconv.FormatInt(t.Unix(), 10)
	}
	f, _ := strconv.ParseFloat(strconv.FormatInt(t.Unix(), 10)+"."+leftPad(strconv.Itoa(micro), 6), 64)
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func leftPad(s string, n int) string {
	for len(s) < n {
		s = "0" + s
	}
	return s
}

func b64(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

func Sign(key *rsa.PrivateKey, c Claims) (string, error) {
	header := `{"typ":"JWT","alg":"RS256"}`
	var aud string
	if len(c.Audience) == 1 {
		aud = jsonString(c.Audience[0])
	} else {
		parts := make([]string, len(c.Audience))
		for i, a := range c.Audience {
			parts[i] = jsonString(a)
		}
		aud = "[" + strings.Join(parts, ",") + "]"
	}
	scopes := make([]string, len(c.Scopes))
	for i, s := range c.Scopes {
		scopes[i] = jsonString(s)
	}
	payload := `{"aud":` + aud + `,"jti":` + jsonString(c.ID) + `,"iat":` + phpDate(c.IssuedAt) + `,"nbf":` + phpDate(c.NotAfter) +
		`,"exp":` + phpDate(c.Expires) + `,"sub":` + jsonString(c.Subject) + `,"scopes":[` + strings.Join(scopes, ",") + `]}`
	signing := b64([]byte(header)) + "." + b64([]byte(payload))
	digest := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signing + "." + b64(sig), nil
}

var ErrInvalidToken = errors.New("oauth: access token could not be verified")

func numericDate(raw json.RawMessage) (time.Time, bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return time.Time{}, false, nil
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err != nil {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			n = json.Number(s)
		} else {
			return time.Time{}, false, ErrInvalidToken
		}
	}
	whole, frac, _ := strings.Cut(n.String(), ".")
	sec, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return time.Time{}, false, ErrInvalidToken
	}
	micro := 0
	if frac != "" {
		frac = (frac + "000000")[:6]
		micro, _ = strconv.Atoi(frac)
	}
	return time.Unix(sec, int64(micro)*1000), true, nil
}

func Verify(key *rsa.PublicKey, token string, now time.Time) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}
	headerRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var header struct {
		Alg string `json:"alg"`
	}
	if json.Unmarshal(headerRaw, &header) != nil || header.Alg != "RS256" {
		return nil, ErrInvalidToken
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig) != nil {
		return nil, ErrInvalidToken
	}
	payloadRaw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var payload struct {
		Aud    json.RawMessage `json:"aud"`
		Jti    string          `json:"jti"`
		Sub    string          `json:"sub"`
		Iat    json.RawMessage `json:"iat"`
		Nbf    json.RawMessage `json:"nbf"`
		Exp    json.RawMessage `json:"exp"`
		Scopes []string        `json:"scopes"`
	}
	if json.Unmarshal(payloadRaw, &payload) != nil {
		return nil, ErrInvalidToken
	}
	c := &Claims{ID: payload.Jti, Subject: payload.Sub, Scopes: payload.Scopes}
	var single string
	if json.Unmarshal(payload.Aud, &single) == nil {
		c.Audience = []string{single}
	} else if json.Unmarshal(payload.Aud, &c.Audience) != nil {
		c.Audience = nil
	}
	iat, hasIat, err := numericDate(payload.Iat)
	if err != nil {
		return nil, err
	}
	nbf, hasNbf, err := numericDate(payload.Nbf)
	if err != nil {
		return nil, err
	}
	exp, hasExp, err := numericDate(payload.Exp)
	if err != nil {
		return nil, err
	}
	if hasIat && iat.After(now) {
		return nil, ErrInvalidToken
	}
	if hasNbf && nbf.After(now) {
		return nil, ErrInvalidToken
	}
	if hasExp && !now.Before(exp) {
		return nil, ErrInvalidToken
	}
	c.IssuedAt, c.NotAfter, c.Expires = iat, nbf, exp
	return c, nil
}

func NewUUIDv7() string {
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	b[0], b[1], b[2], b[3], b[4], b[5] = byte(ms>>40), byte(ms>>32), byte(ms>>24), byte(ms>>16), byte(ms>>8), byte(ms)
	rand.Read(b[6:])
	b[6] = (b[6] & 0x0f) | 0x70
	b[8] = (b[8] & 0x3f) | 0x80
	const hexdigits = "0123456789abcdef"
	out := make([]byte, 0, 36)
	for i, v := range b {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out = append(out, '-')
		}
		out = append(out, hexdigits[v>>4], hexdigits[v&0x0f])
	}
	return string(out)
}

const alnum = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func RandomString(n int) string {
	out := make([]byte, n)
	buf := make([]byte, 1)
	for i := 0; i < n; {
		rand.Read(buf)
		if int(buf[0]) >= 256-256%len(alnum) {
			continue
		}
		out[i] = alnum[int(buf[0])%len(alnum)]
		i++
	}
	return string(out)
}

func Identifier() string {
	b := make([]byte, 40)
	rand.Read(b)
	const hexdigits = "0123456789abcdef"
	out := make([]byte, 80)
	for i, v := range b {
		out[i*2], out[i*2+1] = hexdigits[v>>4], hexdigits[v&0x0f]
	}
	return string(out)
}
