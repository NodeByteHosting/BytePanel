package blade

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type node interface{}

type textNode struct{ text string }

type echoNode struct {
	expr expr
	raw  bool
}

type branch struct {
	cond expr
	kind string
	body []node
}

type ifNode struct {
	branches []branch
	orElse   []node
}

type foreachNode struct {
	source   expr
	key, val string
	body     []node
}

type Template struct {
	nodes []node
}

type SyntaxError struct {
	Line    int
	Message string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("template line %d: %s", e.Line, e.Message)
}

var directive = regexp.MustCompile(`^@(if|elseif|else|endif|isset|endisset|unless|endunless|foreach|endforeach|empty|endempty|php|endphp|include|extends|section|yield|component|inject|eval)\b`)

type parser struct {
	src  string
	pos  int
	line int
}

func lineAt(src string, pos int) int {
	return strings.Count(src[:pos], "\n") + 1
}

func balanced(src string, start int) (int, error) {
	depth := 0
	quote := byte(0)
	for i := start; i < len(src); i++ {
		c := src[i]
		if quote != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i, nil
			}
		}
	}
	return 0, errors.New("unclosed parenthesis")
}

type token struct {
	kind string
	arg  string
	text string
	raw  bool
	line int
}

func tokenize(src string) ([]token, error) {
	var out []token
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			out = append(out, token{kind: "text", text: text.String()})
			text.Reset()
		}
	}
	for i := 0; i < len(src); {
		rest := src[i:]
		switch {
		case strings.HasPrefix(rest, "{{--"):
			end := strings.Index(rest, "--}}")
			if end < 0 {
				return nil, &SyntaxError{lineAt(src, i), "unclosed {{-- comment"}
			}
			i += end + 4
		case strings.HasPrefix(rest, "@{{"):
			text.WriteString("{{")
			i += 3
		case strings.HasPrefix(rest, "@@"):
			text.WriteString("@")
			i += 2
		case strings.HasPrefix(rest, "{!!"):
			end := strings.Index(rest[3:], "!!}")
			if end < 0 {
				return nil, &SyntaxError{lineAt(src, i), "unclosed {!!"}
			}
			flush()
			out = append(out, token{kind: "echo", arg: strings.TrimSpace(rest[3 : 3+end]), raw: true, line: lineAt(src, i)})
			i += 3 + end + 3
		case strings.HasPrefix(rest, "{{"):
			end := strings.Index(rest[2:], "}}")
			if end < 0 {
				return nil, &SyntaxError{lineAt(src, i), "unclosed {{"}
			}
			flush()
			out = append(out, token{kind: "echo", arg: strings.TrimSpace(rest[2 : 2+end]), line: lineAt(src, i)})
			i += 2 + end + 2
		case rest[0] == '@' && (i == 0 || !isWord(src[i-1])) && directive.MatchString(rest):
			name := directive.FindStringSubmatch(rest)[1]
			flush()
			j := i + 1 + len(name)
			k := j
			for k < len(src) && (src[k] == ' ' || src[k] == '\t') {
				k++
			}
			arg := ""
			if k < len(src) && src[k] == '(' {
				close, err := balanced(src, k)
				if err != nil {
					return nil, &SyntaxError{lineAt(src, i), "@" + name + ": " + err.Error()}
				}
				arg = strings.TrimSpace(src[k+1 : close])
				j = close + 1
			}
			out = append(out, token{kind: name, arg: arg, line: lineAt(src, i)})
			if strings.HasPrefix(src[j:], "\r\n") {
				j += 2
			} else if strings.HasPrefix(src[j:], "\n") {
				j++
			}
			i = j
		default:
			text.WriteByte(rest[0])
			i++
		}
	}
	flush()
	return out, nil
}

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

type builder struct {
	tokens []token
	pos    int
}

func (b *builder) block(stop ...string) ([]node, string, error) {
	var nodes []node
	for b.pos < len(b.tokens) {
		t := b.tokens[b.pos]
		for _, s := range stop {
			if t.kind == s {
				return nodes, s, nil
			}
		}
		b.pos++
		switch t.kind {
		case "text":
			nodes = append(nodes, textNode{t.text})
		case "echo":
			e, err := parseExpr(t.arg)
			if err != nil {
				return nil, "", &SyntaxError{t.line, err.Error()}
			}
			nodes = append(nodes, echoNode{expr: e, raw: t.raw})
		case "if", "unless", "isset", "empty":
			n, err := b.conditional(t)
			if err != nil {
				return nil, "", err
			}
			nodes = append(nodes, n)
		case "foreach":
			n, err := b.loop(t)
			if err != nil {
				return nil, "", err
			}
			nodes = append(nodes, n)
		case "php", "endphp", "include", "extends", "section", "yield", "component", "inject", "eval":
			return nil, "", &SyntaxError{t.line, "@" + t.kind + " is not allowed in templates"}
		default:
			return nil, "", &SyntaxError{t.line, "unexpected @" + t.kind}
		}
	}
	if len(stop) > 0 {
		return nil, "", errors.New("missing @" + stop[len(stop)-1])
	}
	return nodes, "", nil
}

func (b *builder) conditional(open token) (node, error) {
	end := map[string]string{"if": "endif", "unless": "endunless", "isset": "endisset", "empty": "endempty"}[open.kind]
	cond, err := conditionExpr(open)
	if err != nil {
		return nil, err
	}
	n := ifNode{}
	current := branch{cond: cond, kind: open.kind}
	for {
		stops := []string{"else", end}
		if open.kind == "if" {
			stops = []string{"elseif", "else", end}
		}
		body, stop, err := b.block(stops...)
		if err != nil {
			return nil, &SyntaxError{open.line, err.Error()}
		}
		current.body = body
		n.branches = append(n.branches, current)
		t := b.tokens[b.pos]
		b.pos++
		switch stop {
		case "elseif":
			cond, err := conditionExpr(t)
			if err != nil {
				return nil, err
			}
			current = branch{cond: cond, kind: "if"}
		case "else":
			body, _, err := b.block(end)
			if err != nil {
				return nil, &SyntaxError{open.line, err.Error()}
			}
			n.orElse = body
			b.pos++
			return n, nil
		default:
			return n, nil
		}
	}
}

func conditionExpr(t token) (expr, error) {
	e, err := parseExpr(t.arg)
	if err != nil {
		return nil, &SyntaxError{t.line, "@" + t.kind + ": " + err.Error()}
	}
	return e, nil
}

var loopHead = regexp.MustCompile(`^(.*)\s+as\s+\$(\w+)(?:\s*=>\s*\$(\w+))?$`)

func (b *builder) loop(open token) (node, error) {
	m := loopHead.FindStringSubmatch(open.arg)
	if m == nil {
		return nil, &SyntaxError{open.line, "@foreach needs \"<list> as $item\""}
	}
	source, err := parseExpr(m[1])
	if err != nil {
		return nil, &SyntaxError{open.line, "@foreach: " + err.Error()}
	}
	n := foreachNode{source: source, val: m[2]}
	if m[3] != "" {
		n.key, n.val = m[2], m[3]
	}
	body, _, err := b.block("endforeach")
	if err != nil {
		return nil, &SyntaxError{open.line, err.Error()}
	}
	b.pos++
	n.body = body
	return n, nil
}

func Parse(src string) (*Template, error) {
	tokens, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	b := &builder{tokens: tokens}
	nodes, _, err := b.block()
	if err != nil {
		return nil, err
	}
	return &Template{nodes: nodes}, nil
}
