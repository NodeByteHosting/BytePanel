package links

import (
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
)

var originShape = regexp.MustCompile(`(?i)^https?://[^/?#\s]+$`)

type Pair struct {
	Key, Value string
}

type Links struct {
	signer   *laravel.Signer
	panelURL string
}

func New(signer *laravel.Signer, panelURL string) *Links {
	return &Links{signer: signer, panelURL: strings.TrimRight(panelURL, "/")}
}

func (l *Links) Base(r *http.Request) string {
	if origin := r.Header.Get("X-Panel-Origin"); origin != "" && originShape.MatchString(origin) {
		return strings.TrimRight(origin, "/")
	}
	return l.panelURL
}

func (l *Links) To(r *http.Request, path string, query []Pair) string {
	base := l.Base(r)
	if base == "" {
		return ""
	}
	link := base + "/" + strings.TrimLeft(path, "/")
	if len(query) == 0 {
		return link
	}
	parts := make([]string, len(query))
	for i, p := range query {
		parts[i] = URLEncode(p.Key) + "=" + URLEncode(p.Value)
	}
	return link + "?" + strings.Join(parts, "&")
}

func (l *Links) Verification(r *http.Request, user int64, email string, now time.Time) string {
	id := strconv.FormatInt(user, 10)
	sum := sha1.Sum([]byte(email))
	hash := hex.EncodeToString(sum[:])
	signed := l.signer.Sign("/api/v1/client/auth/email/verify/"+id+"/"+url.PathEscape(hash), nil, now.Add(60*time.Minute))
	_, rawQuery, _ := strings.Cut(signed, "?")
	values, _ := url.ParseQuery(rawQuery)
	return l.To(r, "/verify-email", []Pair{{"id", id}, {"hash", hash}, {"expires", values.Get("expires")}, {"signature", values.Get("signature")}})
}

func URLEncode(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{c})))
		}
	}
	return b.String()
}
