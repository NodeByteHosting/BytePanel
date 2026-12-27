package laravel

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Signer struct {
	keys []string
}

func NewSigner(appKey string, previousKeys ...string) *Signer {
	return &Signer{keys: append([]string{appKey}, previousKeys...)}
}

func (s *Signer) Sign(path string, params url.Values, expires time.Time) string {
	all := url.Values{}
	for key, values := range params {
		all[key] = values
	}
	if !expires.IsZero() {
		all.Set("expires", strconv.FormatInt(expires.Unix(), 10))
	}

	query := make([]string, 0, len(all))
	for _, key := range slices.Sorted(maps.Keys(all)) {
		for _, value := range all[key] {
			query = append(query, rawURLEncode(key)+"="+rawURLEncode(value))
		}
	}

	original := strings.TrimSuffix(path+"?"+strings.Join(query, "&"), "?")
	separator := "?"
	if strings.Contains(original, "?") {
		separator = "&"
	}
	return original + separator + "signature=" + s.hash(s.keys[0], original)
}

func (s *Signer) Valid(path, rawQuery string, now time.Time) bool {
	var signature string
	kept := make([]string, 0)
	for _, part := range strings.Split(rawQuery, "&") {
		if part == "" {
			continue
		}
		name, value, _ := strings.Cut(part, "=")
		if name == "signature" {
			signature = value
			continue
		}
		kept = append(kept, part)
	}
	if signature == "" {
		return false
	}

	given, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}

	original := strings.TrimSuffix(path+"?"+strings.Join(kept, "&"), "?")
	matched := false
	for _, key := range s.keys {
		expected, _ := hex.DecodeString(s.hash(key, original))
		if hmac.Equal(expected, given) {
			matched = true
			break
		}
	}
	if !matched {
		return false
	}

	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return false
	}
	if raw := values.Get("expires"); raw != "" {
		expires, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || now.Unix() > expires {
			return false
		}
	}
	return true
}

func (s *Signer) hash(key, original string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(original))
	return hex.EncodeToString(h.Sum(nil))
}

func rawURLEncode(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}
