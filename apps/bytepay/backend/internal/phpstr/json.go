package phpstr

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

func JSONEncode(value any) string {
	var buf bytes.Buffer
	encodeValue(&buf, value)
	return buf.String()
}

func DecodeJSON(raw string) (any, bool) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	v, err := decodeOrdered(dec)
	if err != nil {
		return nil, false
	}
	return v, true
}

type OrderedObject []KeyValue

type KeyValue struct {
	Key   string
	Value any
}

func decodeOrdered(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := OrderedObject{}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				value, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				obj = append(obj, KeyValue{Key: fmt.Sprint(keyTok), Value: value})
			}
			_, err := dec.Token()
			return obj, err
		case '[':
			list := []any{}
			for dec.More() {
				value, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, value)
			}
			_, err := dec.Token()
			return list, err
		}
	}
	return tok, nil
}

func encodeValue(buf *bytes.Buffer, value any) {
	switch v := value.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if v {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case json.Number:
		buf.WriteString(phpNumber(v))
	case float64:
		buf.WriteString(phpNumber(json.Number(strconv.FormatFloat(v, 'g', -1, 64))))
	case Float:
		buf.WriteString(v.JSON())
	case int64:
		buf.WriteString(strconv.FormatInt(v, 10))
	case int:
		buf.WriteString(strconv.Itoa(v))
	case string:
		encodeString(buf, v)
	case []any:
		buf.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			encodeValue(buf, item)
		}
		buf.WriteByte(']')
	case OrderedObject:
		if len(v) == 0 {
			buf.WriteString("[]")
			return
		}
		sequential := true
		for i, kv := range v {
			if kv.Key != strconv.Itoa(i) {
				sequential = false
				break
			}
		}
		if sequential {
			list := make([]any, len(v))
			for i, kv := range v {
				list[i] = kv.Value
			}
			encodeValue(buf, list)
			return
		}
		buf.WriteByte('{')
		for i, kv := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			encodeString(buf, kv.Key)
			buf.WriteByte(':')
			encodeValue(buf, kv.Value)
		}
		buf.WriteByte('}')
	default:
		encoded, _ := json.Marshal(v)
		buf.Write(encoded)
	}
}

func phpNumber(n json.Number) string {
	s := n.String()
	if !strings.ContainsAny(s, ".eE") {
		if _, err := strconv.ParseInt(s, 10, 64); err == nil {
			return s
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	exp := 0
	if f != 0 {
		exp = len(strconv.FormatFloat(absFloat(f), 'f', 0, 64)) - 1
		if absFloat(f) < 1 {
			mantissa := strconv.FormatFloat(f, 'e', -1, 64)
			e := strings.Index(mantissa, "e")
			exp, _ = strconv.Atoi(mantissa[e+1:])
		}
	}
	if exp < -4 || exp >= 15 {
		out := strconv.FormatFloat(f, 'e', -1, 64)
		mant, ex, _ := strings.Cut(out, "e")
		if !strings.Contains(mant, ".") {
			mant += ".0"
		}
		sign := ex[0]
		digits := strings.TrimLeft(ex[1:], "0")
		if digits == "" {
			digits = "0"
		}
		return mant + "e" + string(sign) + digits
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func absFloat(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func encodeString(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '/':
			buf.WriteString(`\/`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			switch {
			case r < 0x20:
				fmt.Fprintf(buf, `\u%04x`, r)
			case r < 0x80:
				buf.WriteRune(r)
			case r == utf8.RuneError:
				buf.WriteString(`�`)
			case r > 0xFFFF:
				r -= 0x10000
				fmt.Fprintf(buf, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
			default:
				fmt.Fprintf(buf, `\u%04x`, r)
			}
		}
	}
	buf.WriteByte('"')
}
