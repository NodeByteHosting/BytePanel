package phpstr

import (
	"net/url"
	"strconv"
	"strings"
)

func queryDecode(s string) string {
	s = strings.ReplaceAll(s, "+", " ")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			n, _ := strconv.ParseUint(s[i+1:i+3], 16, 8)
			b.WriteByte(byte(n))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func IsIntKey(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	digits := s
	if s[0] == '-' {
		digits = s[1:]
	}
	if digits == "" || (digits[0] == '0' && len(digits) > 1) || (s[0] == '-' && digits == "0") {
		return false
	}
	for i := 0; i < len(digits); i++ {
		if !isDigit(digits[i]) {
			return false
		}
	}
	_, err := strconv.ParseInt(s, 10, 64)
	return err == nil
}

func nextIndex(obj OrderedObject) string {
	next := int64(0)
	for _, kv := range obj {
		if IsIntKey(kv.Key) {
			n, _ := strconv.ParseInt(kv.Key, 10, 64)
			if n >= next {
				next = n + 1
			}
		}
	}
	return strconv.FormatInt(next, 10)
}

func setKey(obj OrderedObject, key string, value any) OrderedObject {
	for i, kv := range obj {
		if kv.Key == key {
			obj[i].Value = value
			return obj
		}
	}
	return append(obj, KeyValue{Key: key, Value: value})
}

func getKey(obj OrderedObject, key string) (any, bool) {
	for _, kv := range obj {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return nil, false
}

func splitName(name string) (string, []string) {
	name = strings.TrimLeft(name, " ")
	open := strings.IndexByte(name, '[')
	base := name
	if open >= 0 {
		base = name[:open]
	}
	fix := func(s string) string {
		return strings.NewReplacer(" ", "_", ".", "_").Replace(s)
	}
	if open < 0 {
		return fix(base), nil
	}
	if !strings.Contains(name[open:], "]") {
		return fix(base) + "_" + name[open+1:], nil
	}
	var indexes []string
	rest := name[open:]
	for len(rest) > 0 && rest[0] == '[' {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			break
		}
		indexes = append(indexes, rest[1:end])
		rest = rest[end+1:]
	}
	return fix(base), indexes
}

func assign(obj OrderedObject, indexes []string, value string) OrderedObject {
	key := indexes[0]
	if key == "" {
		key = nextIndex(obj)
	}
	if len(indexes) == 1 {
		return setKey(obj, key, value)
	}
	child, _ := getKey(obj, key)
	nested, ok := child.(OrderedObject)
	if !ok {
		nested = OrderedObject{}
	}
	return setKey(obj, key, assign(nested, indexes[1:], value))
}

func ParseQuery(raw string) OrderedObject {
	out := OrderedObject{}
	for _, pair := range strings.Split(raw, "&") {
		if pair == "" {
			continue
		}
		name, value, _ := strings.Cut(pair, "=")
		name, value = queryDecode(name), queryDecode(value)
		base, indexes := splitName(name)
		if base == "" {
			continue
		}
		out = assign(out, append([]string{base}, indexes...), value)
	}
	return out
}

func CleanQuery(obj OrderedObject, prefix string, keep map[string]bool) OrderedObject {
	out := make(OrderedObject, 0, len(obj))
	for _, kv := range obj {
		path := kv.Key
		if prefix != "" {
			path = prefix + "." + kv.Key
		}
		switch v := kv.Value.(type) {
		case OrderedObject:
			out = append(out, KeyValue{Key: kv.Key, Value: CleanQuery(v, path, keep)})
		case string:
			if !keep[path] {
				v = Trim(v)
			}
			if v == "" {
				out = append(out, KeyValue{Key: kv.Key, Value: nil})
			} else {
				out = append(out, KeyValue{Key: kv.Key, Value: v})
			}
		default:
			out = append(out, kv)
		}
	}
	return out
}

func queryEncode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "~", "%7E")
}

func buildQuery(obj OrderedObject, prefix string, parts []string) []string {
	for _, kv := range obj {
		key := queryEncode(kv.Key)
		if prefix != "" {
			key = prefix + "%5B" + key + "%5D"
		}
		switch v := kv.Value.(type) {
		case nil:
		case OrderedObject:
			parts = buildQuery(v, key, parts)
		case bool:
			if v {
				parts = append(parts, key+"=1")
			} else {
				parts = append(parts, key+"=0")
			}
		case string:
			parts = append(parts, key+"="+queryEncode(v))
		case int:
			parts = append(parts, key+"="+strconv.Itoa(v))
		case int64:
			parts = append(parts, key+"="+strconv.FormatInt(v, 10))
		case float64:
			parts = append(parts, key+"="+queryEncode(Float(v).JSON()))
		}
	}
	return parts
}

func BuildQuery(obj OrderedObject) string {
	return strings.Join(buildQuery(obj, "", nil), "&")
}
