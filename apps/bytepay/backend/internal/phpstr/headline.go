package phpstr

import (
	"strings"
	"unicode"
)

var caseIgnorable = map[rune]bool{
	'\'': true, '.': true, ':': true, '^': true, '`': true, 0x00A8: true, 0x00AD: true, 0x00AF: true, 0x00B4: true,
	0x00B7: true, 0x00B8: true, 0x2018: true, 0x2019: true, 0x2024: true, 0xFE52: true, 0xFF07: true, 0xFF0E: true,
}

func isCaseIgnorable(r rune) bool {
	return caseIgnorable[r] || unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

func isCased(r rune) bool {
	return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r)
}

func titleCase(s string) string {
	var out strings.Builder
	titleMode := false
	for _, r := range s {
		switch {
		case titleMode:
			out.WriteRune(unicode.ToLower(r))
		case r == 'ß':
			out.WriteString("Ss")
		default:
			out.WriteRune(unicode.ToTitle(r))
		}
		if !isCaseIgnorable(r) {
			titleMode = isCased(r)
		}
	}
	return out.String()
}

func ucsplit(s string) []string {
	var parts []string
	start := 0
	for i, r := range s {
		if i > 0 && unicode.IsUpper(r) {
			parts = append(parts, s[start:i])
			start = i
		}
	}
	if start < len(s) {
		parts = append(parts, s[start:])
	}
	return parts
}

func Headline(value string) string {
	parts := strings.Split(value, " ")
	var titled []string
	if len(parts) > 1 {
		for _, p := range parts {
			titled = append(titled, titleCase(p))
		}
	} else {
		for _, p := range ucsplit(strings.Join(parts, "_")) {
			titled = append(titled, titleCase(p))
		}
	}
	collapsed := strings.NewReplacer("-", "_", " ", "_").Replace(strings.Join(titled, "_"))
	var words []string
	for _, w := range strings.Split(collapsed, "_") {
		if w != "" && w != "0" {
			words = append(words, w)
		}
	}
	return strings.Join(words, " ")
}
