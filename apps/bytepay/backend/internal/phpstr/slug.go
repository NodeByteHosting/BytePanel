package phpstr

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var asciiMap = map[rune]string{
	'ß': "ss", 'æ': "ae", 'Æ': "AE", 'ø': "o", 'Ø': "O", 'đ': "d", 'Đ': "D", 'ł': "l", 'Ł': "L", 'þ': "th", 'Þ': "TH",
	'ð': "d", 'Ð': "D", 'œ': "oe", 'Œ': "OE", 'ı': "i", 'ħ': "h", 'Ħ': "H", 'ŋ': "n", 'Ŋ': "N",
	'‘': "'", '’': "'", '“': "\"", '”': "\"", '–': "-", '—': "-", '…': "...",
}

func ASCII(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if r < 128 {
			b.WriteRune(r)
			continue
		}
		if v, ok := asciiMap[r]; ok {
			b.WriteString(v)
		}
	}
	return b.String()
}

var (
	slugUnderscores = regexp.MustCompile(`_+`)
	slugInvalid     = regexp.MustCompile(`[^-\pL\pN\s]+`)
	slugSpaces      = regexp.MustCompile(`[-\s]+`)
)

func Slug(title string) string {
	title = ASCII(title)
	title = slugUnderscores.ReplaceAllString(title, "-")
	title = strings.ReplaceAll(title, "@", "-at-")
	title = slugInvalid.ReplaceAllString(strings.ToLower(title), "")
	title = slugSpaces.ReplaceAllString(title, "-")
	return strings.Trim(title, "-")
}
