package ticketmail

import (
	"regexp"
	"strings"
)

var (
	quoteLine      = regexp.MustCompile(`(?s)^>+`)
	signatureLine  = regexp.MustCompile(`(?s)(?:^\s*--|^\s*__|^-\w|^-- $)|(?:^Sent from (my|Mail) (?:\s*\w+){1,4}$)|(?:^={30,}$)$`)
	quoteHeaderSet = []*regexp.Regexp{
		regexp.MustCompile(`(?ms)^.{0,5}(On\b.{0,1000}?wrote(\s|\x{a0})?:)$`),
		regexp.MustCompile(`(?ms)^.{0,5}(Le\b.{0,1000}?écrit(\s|\x{a0})?:)$`),
		regexp.MustCompile(`(?ms)^.{0,5}(El.{0,1000}?escribió\s?:)$`),
		regexp.MustCompile(`(?ms)^.{0,5}(El.{0,1000}?ha escrit\s?:)$`),
		regexp.MustCompile(`(?ms)^.{0,5}(Il.{0,1000}?scritto(\s|\x{a0})?:)$`),
		regexp.MustCompile(`(?ms)^[\S\s]+ (написа(л|ла|в)+)+:$`),
		regexp.MustCompile(`(?ms)^\s*(Op\s.+?(schreef|geschreven).+:)$`),
		regexp.MustCompile(`(?ms)^\s*((W\sdniu|Dnia)\s.+?(pisze|napisał(\(a\))?):)$`),
		regexp.MustCompile(`(?m)^\s*(Den\s.+\sskrev\s.+:)$`),
		regexp.MustCompile(`(?m)^\s*(Am\s.+\sum\s.+\sschrieb\s.+:)$`),
		regexp.MustCompile(`(?ms)^(在.+写道：)$`),
		regexp.MustCompile(`(?m)^(20[0-9]{2}\..+\s작성:)$`),
		regexp.MustCompile(`(?m)^(20[0-9]{2}/.+のメッセージ:)$`),
		regexp.MustCompile(`(?m)^(.+\s<.+>\sschrieb:)$`),
		regexp.MustCompile(`(?m)^\s*(From\s?:.+\s?(\[|<).+(\]|>))`),
		regexp.MustCompile(`(?m)^\s*(发件人\s?:.+\s?(\[|<).+(\]|>))`),
		regexp.MustCompile(`(?m)^\s*(De\s?:.+\s?(\[|<).+(\]|>))`),
		regexp.MustCompile(`(?m)^\s*(Van\s?:.+\s?(\[|<).+(\]|>))`),
		regexp.MustCompile(`(?m)^\s*(Da\s?:.+\s?(\[|<).+(\]|>))`),
		regexp.MustCompile(`(?ms)^(20[0-9]{2}-(?:0?[1-9]|1[012])-(?:0?[0-9]|[1-2][0-9]|3[01]|[1-9])\s[0-2]?[0-9]:\d{2}\s.+?:)$`),
		regexp.MustCompile(`(?ms)^\s*([a-z]{3,4}\.\s.+\sskrev\s.+:)$`),
	}
)

type fragment struct {
	lines                     []string
	quoted, signature, hidden bool
}

func isQuoteHeader(line string) bool {
	for _, re := range quoteHeaderSet {
		if re.MatchString(line) {
			return true
		}
	}
	return false
}

func ParseReply(text string) string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	for _, re := range quoteHeaderSet {
		if m := re.FindStringSubmatch(text); m != nil && len(m) > 1 {
			text = strings.ReplaceAll(text, m[1], strings.ReplaceAll(m[1], "\n", " "))
		}
	}
	var fragments []*fragment
	add := func(f *fragment) {
		if f.quoted || f.signature || strings.Join(f.lines, "") == "" {
			f.hidden = true
		}
		fragments = append([]*fragment{f}, fragments...)
	}
	lines := strings.Split(text, "\n")
	var current *fragment
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimLeft(lines[i], "\n")
		if !signatureLine.MatchString(line) {
			line = strings.TrimRight(line, " \t\n\r\x00\x0B")
		}
		if current != nil {
			first := current.lines[0]
			if signatureLine.MatchString(first) {
				current.signature = true
				add(current)
				current = nil
			} else if line == "" && isQuoteHeader(first) {
				current.quoted = true
				add(current)
				current = nil
			}
		}
		quoted := quoteLine.MatchString(line)
		if current == nil || !(current.quoted == quoted || (current.quoted && (isQuoteHeader(line) || line == ""))) {
			if current != nil {
				add(current)
			}
			current = &fragment{quoted: quoted}
		}
		current.lines = append([]string{line}, current.lines...)
	}
	if current != nil {
		add(current)
	}
	var visible []string
	for _, f := range fragments {
		if !f.hidden {
			visible = append(visible, strings.TrimPrefix(strings.Join(f.lines, "\n"), "\n"))
		}
	}
	return strings.TrimRight(strings.Join(visible, "\n"), " \t\n\r\x00\x0B")
}
