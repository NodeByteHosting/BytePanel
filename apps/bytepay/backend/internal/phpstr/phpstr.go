package phpstr

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/width"
)

//go:embed entities.json
var entitiesJSON []byte

var entities = func() map[string]string {
	out := map[string]string{}
	if err := json.Unmarshal(entitiesJSON, &out); err != nil {
		panic(err)
	}
	return out
}()

const asciiSpace = " \t\n\v\f\r"

func isSpace(b byte) bool {
	return strings.IndexByte(asciiSpace, b) >= 0
}

func StripTags(s string) string {
	var out strings.Builder
	state, depth := 0, 0
	var inQ, lc byte
	br := 0
	at := func(i int) byte {
		if i < 0 || i >= len(s) {
			return 0
		}
		return s[i]
	}
	toggleQuote := func(i int) {
		c := s[i]
		if i != 0 && (inQ == 0 || c == inQ) {
			if inQ != 0 {
				inQ = 0
			} else {
				inQ = c
			}
		}
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		switch state {
		case 0:
			switch c {
			case 0:
			case '<':
				if inQ != 0 {
					break
				}
				if isSpace(at(i + 1)) {
					out.WriteByte(c)
					break
				}
				lc = '<'
				state = 1
			case '>':
				if depth > 0 {
					depth--
					break
				}
				if inQ != 0 {
					break
				}
				out.WriteByte(c)
			default:
				out.WriteByte(c)
			}
		case 1:
			switch c {
			case '<':
				if inQ != 0 {
					break
				}
				if isSpace(at(i + 1)) {
					break
				}
				depth++
			case '>':
				if depth > 0 {
					depth--
					break
				}
				if inQ != 0 {
					break
				}
				lc = '>'
				inQ, state = 0, 0
			case '"', '\'':
				toggleQuote(i)
			case '!':
				if at(i-1) == '<' {
					state = 3
					lc = c
				}
			case '?':
				if at(i-1) == '<' {
					br = 0
					state = 2
				}
			}
		case 2:
			switch c {
			case '(':
				if lc != '"' && lc != '\'' {
					lc = '('
					br++
				}
			case ')':
				if lc != '"' && lc != '\'' {
					lc = ')'
					br--
				}
			case '>':
				if depth > 0 {
					depth--
					break
				}
				if inQ != 0 {
					break
				}
				if br == 0 && lc != '"' && at(i-1) == '?' {
					inQ, state = 0, 0
				}
			case '"', '\'':
				if i >= 1 && s[i-1] != '\\' {
					if lc == c {
						lc = 0
					} else if lc != '\\' {
						lc = c
					}
				}
				toggleQuote(i)
			case 'l', 'L':
				if i > 4 && (at(i-1) == 'm' || at(i-1) == 'M') && (at(i-2) == 'x' || at(i-2) == 'X') && at(i-3) == '?' && at(i-4) == '<' {
					state = 1
				}
			}
		case 3:
			switch c {
			case '>':
				if depth > 0 {
					depth--
					break
				}
				if inQ != 0 {
					break
				}
				inQ, state = 0, 0
			case '"', '\'':
				toggleQuote(i)
			case '-':
				if i >= 2 && s[i-1] == '-' && s[i-2] == '!' {
					state = 4
				}
			case 'E', 'e':
				if i > 6 && strings.EqualFold(s[i-6:i], "doctyp") {
					state = 1
				}
			}
		case 4:
			if c == '>' && i >= 2 && s[i-1] == '-' && s[i-2] == '-' {
				inQ, state = 0, 0
			}
		}
	}
	return out.String()
}

func cpAllowed(cp int64) bool {
	return (cp >= 0x20 && cp <= 0x7E) ||
		cp == 0x0A || cp == 0x09 || cp == 0x0D ||
		(cp >= 0xA0 && cp <= 0xD7FF) ||
		(cp >= 0xE000 && cp <= 0x10FFFF)
}

func HTMLEntityDecode(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '&' || i+3 > len(s) {
			out.WriteByte(s[i])
			i++
			continue
		}
		if decoded, next, ok := entityAt(s, i); ok {
			out.WriteString(decoded)
			i = next
			continue
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

func entityAt(s string, i int) (string, int, bool) {
	j := i + 1
	if s[j] == '#' {
		j++
		hex := j < len(s) && (s[j] == 'x' || s[j] == 'X')
		if hex {
			j++
		}
		start := j
		for j < len(s) && (isDigit(s[j]) || (hex && isHex(s[j]))) {
			j++
		}
		if j == start || j >= len(s) || s[j] != ';' {
			return "", 0, false
		}
		base := 10
		if hex {
			base = 16
		}
		code, err := strconv.ParseInt(s[start:j], base, 64)
		if err != nil || code > 0x10FFFF || !cpAllowed(code) {
			return "", 0, false
		}
		return string(rune(code)), j + 1, true
	}
	start := j
	for j < len(s) && (isDigit(s[j]) || (s[j]|0x20 >= 'a' && s[j]|0x20 <= 'z')) {
		j++
	}
	if j == start || j >= len(s) || s[j] != ';' {
		return "", 0, false
	}
	decoded, ok := entities["&"+s[start:j]+";"]
	if !ok {
		return "", 0, false
	}
	return decoded, j + 1, true
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func isHex(b byte) bool { return isDigit(b) || (b|0x20 >= 'a' && b|0x20 <= 'f') }

var invisible = func() map[rune]bool {
	out := map[rune]bool{}
	for _, r := range []rune{0x0009, 0x0020, 0x00A0, 0x00AD, 0x034F, 0x061C, 0x115F, 0x1160, 0x17B4, 0x17B5, 0x180E,
		0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A, 0x200B, 0x200C, 0x200D,
		0x200E, 0x200F, 0x202F, 0x205F, 0x2060, 0x2061, 0x2062, 0x2063, 0x2064, 0x2065, 0x206A, 0x206B, 0x206C, 0x206D,
		0x206E, 0x206F, 0x3000, 0x2800, 0x3164, 0xFEFF, 0xFFA0, 0x1D159, 0x1D173, 0x1D174, 0x1D175, 0x1D176, 0x1D177,
		0x1D178, 0x1D179, 0x1D17A, 0xE0020, ' ', '\n', '\r', '\t', '\v', 0} {
		out[r] = true
	}
	return out
}()

func pcreSpace(r rune) bool {
	return r == '\t' || r == '\n' || r == '\v' || r == '\f' || r == '\r' || unicode.Is(unicode.Z, r)
}

func Trim(s string) string {
	strip := func(r rune) bool { return pcreSpace(r) || invisible[r] }
	return strings.TrimFunc(s, strip)
}

func Squish(s string) string {
	var out strings.Builder
	inRun := false
	for _, r := range Trim(s) {
		if pcreSpace(r) || r == 0x3164 || r == 0x1160 {
			if !inRun {
				out.WriteByte(' ')
				inRun = true
			}
			continue
		}
		inRun = false
		out.WriteRune(r)
	}
	return out.String()
}

func runeWidth(r rune) int {
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	}
	return 1
}

func StrWidth(s string) int {
	n := 0
	for _, r := range s {
		n += runeWidth(r)
	}
	return n
}

func Limit(s string, limit int) string {
	if StrWidth(s) <= limit {
		return s
	}
	var out strings.Builder
	used := 0
	for _, r := range s {
		w := runeWidth(r)
		if used+w > limit {
			break
		}
		used += w
		out.WriteRune(r)
	}
	return strings.TrimRight(out.String(), " \t\n\r\x00\x0B") + "..."
}

var anyTag = regexp.MustCompile(`<[^>]+>`)

func Excerpt(html string, limit int) string {
	spaced := anyTag.ReplaceAllString(html, " $0 ")
	return Limit(Squish(HTMLEntityDecode(StripTags(spaced))), limit)
}
