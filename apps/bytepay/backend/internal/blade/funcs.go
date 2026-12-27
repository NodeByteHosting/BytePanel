package blade

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

func stringArg(args []any, i int) (string, error) {
	if i >= len(args) {
		return "", fail("missing argument %d", i+1)
	}
	return ToString(args[i])
}

func Standard() map[string]Func {
	return map[string]Func{
		"count": func(_ *Env, args []any) (any, error) {
			if len(args) != 1 {
				return nil, fail("count() expects 1 argument")
			}
			switch t := args[0].(type) {
			case []any:
				return int64(len(t)), nil
			case phpstr.OrderedObject:
				return int64(len(t)), nil
			case Lister:
				return int64(len(t.Items())), nil
			}
			return nil, fail("count(): Argument #1 must be of type Countable|array")
		},
		"ucfirst": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			if err != nil || s == "" {
				return s, err
			}
			if s[0] >= 'a' && s[0] <= 'z' {
				return string(s[0]-32) + s[1:], nil
			}
			return s, nil
		},
		"strtoupper": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			return strings.ToUpper(s), err
		},
		"strtolower": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			return strings.ToLower(s), err
		},
		"trim": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			return strings.Trim(s, " \t\n\r\x00\x0B"), err
		},
		"number_format": func(_ *Env, args []any) (any, error) {
			if len(args) == 0 {
				return nil, fail("number_format() expects at least 1 argument")
			}
			f, ok := number(args[0])
			if !ok {
				return nil, fail("number_format(): Argument #1 must be of type float")
			}
			decimals := 0
			if len(args) > 1 {
				d, _ := number(args[1])
				decimals = int(d)
			}
			point, sep := ".", ","
			if len(args) > 2 {
				point, _ = ToString(args[2])
			}
			if len(args) > 3 {
				sep, _ = ToString(args[3])
			}
			return money.NumberFormat(f, int32(decimals), point, sep), nil
		},
		"e": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			return escape(s), err
		},
		"nl2br": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			return strings.ReplaceAll(s, "\n", "<br />\n"), err
		},
		"str::limit": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			if err != nil {
				return nil, err
			}
			limit := 100
			if len(args) > 1 {
				n, _ := number(args[1])
				limit = int(n)
			}
			end := "..."
			if len(args) > 2 {
				end, _ = ToString(args[2])
			}
			if utf8.RuneCountInString(s) <= limit {
				return s, nil
			}
			return strings.TrimRight(string([]rune(s)[:limit]), " ") + end, nil
		},
		"str::upper": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			return strings.ToUpper(s), err
		},
		"round": func(_ *Env, args []any) (any, error) {
			f, _ := number(args[0])
			p := 0.0
			if len(args) > 1 {
				p, _ = number(args[1])
			}
			scale := math.Pow(10, p)
			return math.Round(f*scale) / scale, nil
		},
		"intval": func(_ *Env, args []any) (any, error) {
			f, _ := number(args[0])
			return int64(f), nil
		},
		"strval": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			return s, err
		},
		"is_numeric": func(_ *Env, args []any) (any, error) {
			switch t := args[0].(type) {
			case int64, float64:
				return true, nil
			case string:
				return numericString.MatchString(t), nil
			}
			return false, nil
		},
		"str_repeat": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			n, _ := number(args[1])
			return strings.Repeat(s, int(n)), err
		},
		"strlen": func(_ *Env, args []any) (any, error) {
			s, err := stringArg(args, 0)
			return int64(len(s)), err
		},
		"implode": func(_ *Env, args []any) (any, error) {
			sep, err := stringArg(args, 0)
			if err != nil || len(args) < 2 {
				return nil, fail("implode() expects 2 arguments")
			}
			entries, err := iterate(args[1])
			if err != nil {
				return nil, err
			}
			parts := make([]string, len(entries))
			for i, kv := range entries {
				parts[i], _ = ToString(kv.Value)
			}
			return strings.Join(parts, sep), nil
		},
		"sprintf": func(_ *Env, args []any) (any, error) {
			format, err := stringArg(args, 0)
			if err != nil {
				return nil, err
			}
			var b strings.Builder
			n := 1
			for i := 0; i < len(format); i++ {
				if format[i] != '%' || i+1 >= len(format) {
					b.WriteByte(format[i])
					continue
				}
				i++
				switch format[i] {
				case '%':
					b.WriteByte('%')
				case 's', 'd':
					if n >= len(args) {
						return nil, fail("sprintf(): too few arguments")
					}
					if format[i] == 'd' {
						f, _ := number(args[n])
						b.WriteString(strconv.FormatInt(int64(f), 10))
					} else {
						s, _ := ToString(args[n])
						b.WriteString(s)
					}
					n++
				default:
					return nil, fail("sprintf(): unsupported format %%%c", format[i])
				}
			}
			return b.String(), nil
		},
	}
}
