package phpstr

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
)

var ErrUnserialize = errors.New("phpstr: invalid serialized value")

func serializeFloat(f float64) string {
	switch {
	case math.IsInf(f, 1):
		return "INF"
	case math.IsInf(f, -1):
		return "-INF"
	case math.IsNaN(f):
		return "NAN"
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	mantissa, exponent, scientific := strings.Cut(s, "e")
	if !scientific {
		return s
	}
	if !strings.Contains(mantissa, ".") {
		mantissa += ".0"
	}
	sign := exponent[0]
	exponent = strings.TrimLeft(exponent[1:], "0")
	return mantissa + "E" + string(sign) + exponent
}

func serializeKey(key string) string {
	if n, err := strconv.ParseInt(key, 10, 64); err == nil && strconv.FormatInt(n, 10) == key {
		return "i:" + key + ";"
	}
	return "s:" + strconv.Itoa(len(key)) + ":\"" + key + "\";"
}

func Serialize(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return "N;", nil
	case bool:
		if v {
			return "b:1;", nil
		}
		return "b:0;", nil
	case int:
		return "i:" + strconv.Itoa(v) + ";", nil
	case int64:
		return "i:" + strconv.FormatInt(v, 10) + ";", nil
	case float64:
		return "d:" + serializeFloat(v) + ";", nil
	case Float:
		return "d:" + serializeFloat(float64(v)) + ";", nil
	case json.Number:
		if n, err := strconv.ParseInt(v.String(), 10, 64); err == nil {
			return "i:" + strconv.FormatInt(n, 10) + ";", nil
		}
		f, err := v.Float64()
		if err != nil {
			return "", err
		}
		return "d:" + serializeFloat(f) + ";", nil
	case string:
		return "s:" + strconv.Itoa(len(v)) + ":\"" + v + "\";", nil
	case []any:
		var b strings.Builder
		b.WriteString("a:" + strconv.Itoa(len(v)) + ":{")
		for i, item := range v {
			inner, err := Serialize(item)
			if err != nil {
				return "", err
			}
			b.WriteString("i:" + strconv.Itoa(i) + ";" + inner)
		}
		b.WriteString("}")
		return b.String(), nil
	case OrderedObject:
		var b strings.Builder
		b.WriteString("a:" + strconv.Itoa(len(v)) + ":{")
		for _, kv := range v {
			inner, err := Serialize(kv.Value)
			if err != nil {
				return "", err
			}
			b.WriteString(serializeKey(kv.Key) + inner)
		}
		b.WriteString("}")
		return b.String(), nil
	}
	return "", errors.New("phpstr: cannot serialize value")
}

type unserializer struct {
	s   string
	pos int
}

func (u *unserializer) expect(c byte) error {
	if u.pos >= len(u.s) || u.s[u.pos] != c {
		return ErrUnserialize
	}
	u.pos++
	return nil
}

func (u *unserializer) until(c byte) (string, error) {
	end := strings.IndexByte(u.s[u.pos:], c)
	if end < 0 {
		return "", ErrUnserialize
	}
	out := u.s[u.pos : u.pos+end]
	u.pos += end + 1
	return out, nil
}

func (u *unserializer) value() (any, error) {
	if u.pos+1 >= len(u.s) {
		return nil, ErrUnserialize
	}
	kind := u.s[u.pos]
	if kind == 'N' {
		u.pos++
		return nil, u.expect(';')
	}
	u.pos++
	if err := u.expect(':'); err != nil {
		return nil, err
	}
	switch kind {
	case 'b':
		raw, err := u.until(';')
		if err != nil {
			return nil, err
		}
		return raw == "1", nil
	case 'i':
		raw, err := u.until(';')
		if err != nil {
			return nil, err
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, ErrUnserialize
		}
		return n, nil
	case 'd':
		raw, err := u.until(';')
		if err != nil {
			return nil, err
		}
		switch raw {
		case "INF":
			return math.Inf(1), nil
		case "-INF":
			return math.Inf(-1), nil
		case "NAN":
			return math.NaN(), nil
		}
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, ErrUnserialize
		}
		return f, nil
	case 's':
		raw, err := u.until(':')
		if err != nil {
			return nil, err
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || u.pos+n+2 > len(u.s) {
			return nil, ErrUnserialize
		}
		if err := u.expect('"'); err != nil {
			return nil, err
		}
		out := u.s[u.pos : u.pos+n]
		u.pos += n
		if err := u.expect('"'); err != nil {
			return nil, err
		}
		return out, u.expect(';')
	case 'a':
		raw, err := u.until(':')
		if err != nil {
			return nil, err
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return nil, ErrUnserialize
		}
		if err := u.expect('{'); err != nil {
			return nil, err
		}
		out := OrderedObject{}
		for i := 0; i < n; i++ {
			key, err := u.value()
			if err != nil {
				return nil, err
			}
			var name string
			switch k := key.(type) {
			case int64:
				name = strconv.FormatInt(k, 10)
			case string:
				name = k
			default:
				return nil, ErrUnserialize
			}
			item, err := u.value()
			if err != nil {
				return nil, err
			}
			out = append(out, KeyValue{Key: name, Value: item})
		}
		return out, u.expect('}')
	}
	return nil, ErrUnserialize
}

func Unserialize(s string) (any, error) {
	u := &unserializer{s: s}
	v, err := u.value()
	if err != nil {
		return nil, err
	}
	if u.pos != len(u.s) {
		return nil, ErrUnserialize
	}
	return v, nil
}
