package laravel

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

const maxBody = 8 << 20

func ReadInput(r *http.Request) phpstr.OrderedObject {
	return BufferInput(r)
}

func trimString(s string) string {
	return phpstr.Trim(s)
}

func ReadInputFrom(raw []byte) phpstr.OrderedObject {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return phpstr.OrderedObject{}
	}
	decoded, ok := phpstr.DecodeJSON(string(raw))
	if !ok {
		return phpstr.OrderedObject{}
	}
	switch v := clean("", decoded).(type) {
	case phpstr.OrderedObject:
		return v
	case []any:
		out := phpstr.OrderedObject{}
		for i, item := range v {
			out = append(out, phpstr.KeyValue{Key: itoa(i), Value: item})
		}
		return out
	}
	return phpstr.OrderedObject{}
}

func clean(key string, value any) any {
	switch v := value.(type) {
	case string:
		if neverTrim[key] {
			if v == "" {
				return nil
			}
			return v
		}
		trimmed := phpstr.Trim(v)
		if trimmed == "" {
			return nil
		}
		return trimmed
	case phpstr.OrderedObject:
		for i := range v {
			v[i].Value = clean(v[i].Key, v[i].Value)
		}
		return v
	case []any:
		for i := range v {
			v[i] = clean(key, v[i])
		}
		return v
	}
	return value
}

func Field(obj phpstr.OrderedObject, key string) (any, bool) {
	for _, kv := range obj {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return nil, false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func BufferInput(r *http.Request) phpstr.OrderedObject {
	if r.Body == nil {
		return phpstr.OrderedObject{}
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return phpstr.OrderedObject{}
	}
	return ReadInputFrom(raw)
}
