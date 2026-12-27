package blade

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type expr interface{}

type literal struct{ value any }
type variable struct{ name string }
type property struct {
	target expr
	name   string
	safe   bool
}
type method struct {
	target expr
	name   string
	args   []expr
}
type index struct {
	target expr
	key    expr
}
type call struct {
	name string
	args []expr
}

type arrayLit struct {
	keys   []expr
	values []expr
}
type unary struct {
	op      string
	operand expr
}
type binary struct {
	op          string
	left, right expr
}
type ternary struct {
	cond, yes, no expr
}

type lexeme struct {
	kind string
	text string
}

func lex(src string) ([]lexeme, error) {
	var out []lexeme
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '$':
			j := i + 1
			for j < len(src) && isWord(src[j]) {
				j++
			}
			if j == i+1 {
				return nil, errors.New("expected a variable name after $")
			}
			out = append(out, lexeme{"var", src[i+1 : j]})
			i = j
		case c == '\'' || c == '"':
			j := i + 1
			var b strings.Builder
			for ; j < len(src) && src[j] != c; j++ {
				if src[j] == '\\' && j+1 < len(src) {
					next := src[j+1]
					if c == '\'' {
						if next == '\'' || next == '\\' {
							b.WriteByte(next)
							j++
							continue
						}
						b.WriteByte('\\')
						continue
					}
					switch next {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					case '"', '\\', '$':
						b.WriteByte(next)
					default:
						b.WriteByte('\\')
						b.WriteByte(next)
					}
					j++
					continue
				}
				if c == '"' && src[j] == '$' && j+1 < len(src) && (isWord(src[j+1]) || src[j+1] == '{') {
					return nil, errors.New("variables inside double-quoted strings are not supported")
				}
				b.WriteByte(src[j])
			}
			if j >= len(src) {
				return nil, errors.New("unclosed string")
			}
			out = append(out, lexeme{"str", b.String()})
			i = j + 1
		case c >= '0' && c <= '9':
			j := i
			for j < len(src) && (src[j] >= '0' && src[j] <= '9' || src[j] == '.') {
				j++
			}
			out = append(out, lexeme{"num", src[i:j]})
			i = j
		case isWord(c) || c == '\\':
			j := i
			for j < len(src) && (isWord(src[j]) || src[j] == '\\' || (src[j] == ':' && j+1 < len(src) && src[j+1] == ':')) {
				if src[j] == ':' {
					j += 2
					continue
				}
				j++
			}
			out = append(out, lexeme{"name", strings.TrimPrefix(src[i:j], "\\")})
			i = j
		default:
			ops := []string{"===", "!==", "?->", "??", "?:", "==", "!=", "<=", ">=", "&&", "||", "->", "=>", "?", ":", "(", ")", "[", "]", ",", ".", "+", "-", "*", "/", "%", "!", "<", ">"}
			matched := false
			for _, op := range ops {
				if strings.HasPrefix(src[i:], op) {
					out = append(out, lexeme{"op", op})
					i += len(op)
					matched = true
					break
				}
			}
			if !matched {
				return nil, fmt.Errorf("unexpected character %q", c)
			}
		}
	}
	return out, nil
}

type exprParser struct {
	toks []lexeme
	pos  int
}

func parseExpr(src string) (expr, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	if len(toks) == 0 {
		return nil, errors.New("empty expression")
	}
	p := &exprParser{toks: toks}
	e, err := p.ternary()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.toks) {
		return nil, fmt.Errorf("unexpected %q", p.toks[p.pos].text)
	}
	return e, nil
}

func (p *exprParser) peek(text string) bool {
	return p.pos < len(p.toks) && p.toks[p.pos].kind == "op" && p.toks[p.pos].text == text
}

func (p *exprParser) take(text string) bool {
	if p.peek(text) {
		p.pos++
		return true
	}
	return false
}

func (p *exprParser) expect(text string) error {
	if !p.take(text) {
		return fmt.Errorf("expected %q", text)
	}
	return nil
}

func (p *exprParser) ternary() (expr, error) {
	cond, err := p.coalesce()
	if err != nil {
		return nil, err
	}
	if p.take("?:") {
		no, err := p.ternary()
		if err != nil {
			return nil, err
		}
		return ternary{cond: cond, no: no}, nil
	}
	if p.take("?") {
		if p.take(":") {
			no, err := p.ternary()
			if err != nil {
				return nil, err
			}
			return ternary{cond: cond, no: no}, nil
		}
		yes, err := p.ternary()
		if err != nil {
			return nil, err
		}
		if err := p.expect(":"); err != nil {
			return nil, err
		}
		no, err := p.ternary()
		if err != nil {
			return nil, err
		}
		return ternary{cond: cond, yes: yes, no: no}, nil
	}
	return cond, nil
}

func (p *exprParser) coalesce() (expr, error) {
	left, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.take("??") {
		right, err := p.coalesce()
		if err != nil {
			return nil, err
		}
		return binary{op: "??", left: left, right: right}, nil
	}
	return left, nil
}

func (p *exprParser) chain(next func() (expr, error), ops ...string) (expr, error) {
	left, err := next()
	if err != nil {
		return nil, err
	}
	for {
		matched := ""
		for _, op := range ops {
			if p.peek(op) {
				matched = op
				break
			}
		}
		if matched == "" {
			return left, nil
		}
		p.pos++
		right, err := next()
		if err != nil {
			return nil, err
		}
		left = binary{op: matched, left: left, right: right}
	}
}

func (p *exprParser) or() (expr, error)  { return p.chain(p.and, "||") }
func (p *exprParser) and() (expr, error) { return p.chain(p.compare, "&&") }
func (p *exprParser) compare() (expr, error) {
	return p.chain(p.concat, "===", "!==", "==", "!=", "<=", ">=", "<", ">")
}
func (p *exprParser) concat() (expr, error)   { return p.chain(p.additive, ".") }
func (p *exprParser) additive() (expr, error) { return p.chain(p.term, "+", "-") }
func (p *exprParser) term() (expr, error)     { return p.chain(p.unaryExpr, "*", "/", "%") }

func (p *exprParser) unaryExpr() (expr, error) {
	if p.take("!") {
		e, err := p.unaryExpr()
		return unary{op: "!", operand: e}, err
	}
	if p.take("-") {
		e, err := p.unaryExpr()
		return unary{op: "-", operand: e}, err
	}
	return p.postfix()
}

func (p *exprParser) args() ([]expr, error) {
	var out []expr
	if p.take(")") {
		return out, nil
	}
	for {
		e, err := p.ternary()
		if err != nil {
			return nil, err
		}
		out = append(out, e)
		if p.take(")") {
			return out, nil
		}
		if err := p.expect(","); err != nil {
			return nil, err
		}
	}
}

func (p *exprParser) postfix() (expr, error) {
	e, err := p.primary()
	if err != nil {
		return nil, err
	}
	for {
		switch {
		case p.peek("->") || p.peek("?->"):
			safe := p.toks[p.pos].text == "?->"
			p.pos++
			if p.pos >= len(p.toks) || p.toks[p.pos].kind != "name" {
				return nil, errors.New("expected a property name after ->")
			}
			name := p.toks[p.pos].text
			p.pos++
			if p.take("(") {
				args, err := p.args()
				if err != nil {
					return nil, err
				}
				e = method{target: e, name: name, args: args}
				continue
			}
			e = property{target: e, name: name, safe: safe}
		case p.take("["):
			key, err := p.ternary()
			if err != nil {
				return nil, err
			}
			if err := p.expect("]"); err != nil {
				return nil, err
			}
			e = index{target: e, key: key}
		default:
			return e, nil
		}
	}
}

func (p *exprParser) primary() (expr, error) {
	if p.pos >= len(p.toks) {
		return nil, errors.New("unexpected end of expression")
	}
	t := p.toks[p.pos]
	p.pos++
	switch t.kind {
	case "var":
		return variable{t.text}, nil
	case "str":
		return literal{t.text}, nil
	case "num":
		if strings.Contains(t.text, ".") {
			f, err := strconv.ParseFloat(t.text, 64)
			return literal{f}, err
		}
		n, err := strconv.ParseInt(t.text, 10, 64)
		return literal{n}, err
	case "name":
		switch strings.ToLower(t.text) {
		case "true":
			return literal{true}, nil
		case "false":
			return literal{false}, nil
		case "null":
			return literal{nil}, nil
		}
		if p.take("(") {
			args, err := p.args()
			if err != nil {
				return nil, err
			}
			return call{name: t.text, args: args}, nil
		}
		return nil, fmt.Errorf("unsupported constant %q", t.text)
	case "op":
		if t.text == "(" {
			e, err := p.ternary()
			if err != nil {
				return nil, err
			}
			return e, p.expect(")")
		}
		if t.text == "[" {
			return p.array()
		}
	}
	return nil, fmt.Errorf("unexpected %q", t.text)
}

func (p *exprParser) array() (expr, error) {
	a := arrayLit{}
	for !p.take("]") {
		value, err := p.ternary()
		if err != nil {
			return nil, err
		}
		var key expr
		if p.take("=>") {
			key = value
			if value, err = p.ternary(); err != nil {
				return nil, err
			}
		}
		a.keys = append(a.keys, key)
		a.values = append(a.values, value)
		if p.take("]") {
			break
		}
		if err := p.expect(","); err != nil {
			return nil, err
		}
	}
	return a, nil
}
