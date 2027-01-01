package blade

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

type Model interface {
	Prop(name string) (any, bool)
}

type Caller interface {
	Call(name string, args []any) (any, error)
}

type Lister interface {
	Items() []any
}

type Func func(env *Env, args []any) (any, error)

type Env struct {
	Vars  map[string]any
	Funcs map[string]Func
}

type RenderError struct{ Message string }

func (e *RenderError) Error() string { return e.Message }

func fail(format string, args ...any) error {
	return &RenderError{fmt.Sprintf(format, args...)}
}

func (t *Template) Render(env *Env) (string, error) {
	var b strings.Builder
	if err := renderNodes(&b, t.nodes, env); err != nil {
		return "", err
	}
	return b.String(), nil
}

func Render(src string, env *Env) (string, error) {
	t, err := Parse(src)
	if err != nil {
		return "", err
	}
	return t.Render(env)
}

func renderNodes(b *strings.Builder, nodes []node, env *Env) error {
	for _, n := range nodes {
		switch v := n.(type) {
		case textNode:
			b.WriteString(v.text)
		case echoNode:
			value, err := eval(v.expr, env, false)
			if err != nil {
				return err
			}
			s, err := ToString(value)
			if err != nil {
				return err
			}
			if !v.raw {
				s = escape(s)
			}
			b.WriteString(s)
		case ifNode:
			taken := false
			for _, br := range v.branches {
				ok, err := condition(br, env)
				if err != nil {
					return err
				}
				if ok {
					if err := renderNodes(b, br.body, env); err != nil {
						return err
					}
					taken = true
					break
				}
			}
			if !taken {
				if err := renderNodes(b, v.orElse, env); err != nil {
					return err
				}
			}
		case foreachNode:
			source, err := eval(v.source, env, false)
			if err != nil {
				return err
			}
			entries, err := iterate(source)
			if err != nil {
				return err
			}
			saved := map[string]any{}
			for _, name := range []string{v.key, v.val} {
				if name != "" {
					if old, ok := env.Vars[name]; ok {
						saved[name] = old
					}
				}
			}
			for _, kv := range entries {
				if v.key != "" {
					env.Vars[v.key] = kv.Key
				}
				env.Vars[v.val] = kv.Value
				if err := renderNodes(b, v.body, env); err != nil {
					return err
				}
			}
			for _, name := range []string{v.key, v.val} {
				if name == "" {
					continue
				}
				if old, ok := saved[name]; ok {
					env.Vars[name] = old
				} else {
					delete(env.Vars, name)
				}
			}
		}
	}
	return nil
}

func condition(br branch, env *Env) (bool, error) {
	switch br.kind {
	case "isset":
		v, err := eval(br.cond, env, true)
		return v != nil, err
	case "empty":
		v, err := eval(br.cond, env, true)
		return !Truthy(v), err
	}
	v, err := eval(br.cond, env, false)
	if err != nil {
		return false, err
	}
	if br.kind == "unless" {
		return !Truthy(v), nil
	}
	return Truthy(v), nil
}

func iterate(v any) ([]phpstr.KeyValue, error) {
	switch t := v.(type) {
	case nil:
		return nil, fail("foreach() argument must be of type array|object, null given")
	case []any:
		out := make([]phpstr.KeyValue, len(t))
		for i, item := range t {
			out[i] = phpstr.KeyValue{Key: strconv.Itoa(i), Value: item}
		}
		return out, nil
	case phpstr.OrderedObject:
		return t, nil
	case Lister:
		return iterate(t.Items())
	}
	return nil, fail("foreach() argument must be of type array|object")
}

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;").Replace(s)
}

func Truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case int64:
		return t != 0
	case int:
		return t != 0
	case float64:
		return t != 0
	case string:
		return t != "" && t != "0"
	case []any:
		return len(t) > 0
	case phpstr.OrderedObject:
		return len(t) > 0
	}
	return true
}

func ToString(v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case bool:
		if t {
			return "1", nil
		}
		return "", nil
	case int64:
		return strconv.FormatInt(t, 10), nil
	case int:
		return strconv.Itoa(t), nil
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10), nil
		}
		return money.FloatString(t), nil
	case string:
		return t, nil
	case fmt.Stringer:
		return t.String(), nil
	case []any, phpstr.OrderedObject:
		return "", fail("Array to string conversion")
	}
	return "", fail("Object could not be converted to string")
}

var numericString = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?[ \t\n\r\v\f]*$`)

func number(v any) (float64, bool) {
	switch t := v.(type) {
	case nil:
		return 0, true
	case bool:
		if t {
			return 1, true
		}
		return 0, true
	case int64:
		return float64(t), true
	case int:
		return float64(t), true
	case float64:
		return t, true
	case string:
		if numericString.MatchString(t) {
			f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
			return f, true
		}
		return 0, false
	}
	return 0, false
}

func looseEquals(a, b any) bool {
	if a == nil || b == nil {
		return !Truthy(a) && !Truthy(b) && (a == nil || isEmptyScalar(a)) && (b == nil || isEmptyScalar(b))
	}
	if sa, ok := a.(string); ok {
		if sb, ok := b.(string); ok {
			if numericString.MatchString(sa) && numericString.MatchString(sb) {
				x, _ := number(sa)
				y, _ := number(sb)
				return x == y
			}
			return sa == sb
		}
	}
	if ba, ok := a.(bool); ok {
		return ba == Truthy(b)
	}
	if bb, ok := b.(bool); ok {
		return bb == Truthy(a)
	}
	x, okA := number(a)
	y, okB := number(b)
	if okA && okB {
		return x == y
	}
	sa, errA := ToString(a)
	sb, errB := ToString(b)
	return errA == nil && errB == nil && sa == sb
}

func isEmptyScalar(v any) bool {
	switch t := v.(type) {
	case string:
		return t == ""
	case bool:
		return !t
	case int64:
		return t == 0
	case float64:
		return t == 0
	}
	return false
}

func strictEquals(a, b any) bool {
	switch x := a.(type) {
	case int64:
		y, ok := b.(int64)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case nil:
		return b == nil
	}
	return a == b
}

func compare(a, b any) (int, error) {
	x, okA := number(a)
	y, okB := number(b)
	if okA && okB {
		switch {
		case x < y:
			return -1, nil
		case x > y:
			return 1, nil
		}
		return 0, nil
	}
	sa, err := ToString(a)
	if err != nil {
		return 0, err
	}
	sb, err := ToString(b)
	if err != nil {
		return 0, err
	}
	return strings.Compare(sa, sb), nil
}

func arithmetic(op string, a, b any) (any, error) {
	x, okA := number(a)
	y, okB := number(b)
	if !okA || !okB {
		return nil, fail("Unsupported operand types for %s", op)
	}
	_, intA := a.(int64)
	_, intB := b.(int64)
	switch op {
	case "+":
		if intA && intB {
			return a.(int64) + b.(int64), nil
		}
		return x + y, nil
	case "-":
		if intA && intB {
			return a.(int64) - b.(int64), nil
		}
		return x - y, nil
	case "*":
		if intA && intB {
			return a.(int64) * b.(int64), nil
		}
		return x * y, nil
	case "/":
		if y == 0 {
			return nil, fail("Division by zero")
		}
		if intA && intB && a.(int64)%b.(int64) == 0 {
			return a.(int64) / b.(int64), nil
		}
		return x / y, nil
	case "%":
		if int64(y) == 0 {
			return nil, fail("Modulo by zero")
		}
		return int64(x) % int64(y), nil
	}
	return nil, fail("unknown operator %s", op)
}

var errUndefined = errors.New("undefined")

func eval(e expr, env *Env, quiet bool) (any, error) {
	switch v := e.(type) {
	case literal:
		return v.value, nil
	case variable:
		value, ok := env.Vars[v.name]
		if !ok {
			if quiet {
				return nil, nil
			}
			return nil, fail("Undefined variable $%s", v.name)
		}
		return value, nil
	case property:
		target, err := eval(v.target, env, quiet)
		if err != nil {
			return nil, err
		}
		if target == nil {
			if quiet || v.safe {
				return nil, nil
			}
			return nil, fail("Attempt to read property \"%s\" on null", v.name)
		}
		return prop(target, v.name, quiet)
	case method:
		target, err := eval(v.target, env, quiet)
		if err != nil {
			return nil, err
		}
		args, err := evalArgs(v.args, env)
		if err != nil {
			return nil, err
		}
		c, ok := target.(Caller)
		if !ok {
			if target == nil {
				return nil, fail("Call to a member function %s() on null", v.name)
			}
			return nil, fail("Call to undefined method %s()", v.name)
		}
		return c.Call(v.name, args)
	case index:
		target, err := eval(v.target, env, quiet)
		if err != nil {
			return nil, err
		}
		key, err := eval(v.key, env, false)
		if err != nil {
			return nil, err
		}
		k, err := ToString(key)
		if err != nil {
			return nil, err
		}
		switch t := target.(type) {
		case phpstr.OrderedObject:
			for _, kv := range t {
				if kv.Key == k {
					return kv.Value, nil
				}
			}
		case []any:
			if i, err := strconv.Atoi(k); err == nil && i >= 0 && i < len(t) {
				return t[i], nil
			}
		case map[string]any:
			if value, ok := t[k]; ok {
				return value, nil
			}
		case Model:
			if value, ok := t.Prop(k); ok {
				return value, nil
			}
		case nil:
			if quiet {
				return nil, nil
			}
			return nil, fail("Trying to access array offset on value of type null")
		}
		if quiet {
			return nil, nil
		}
		return nil, fail("Undefined array key \"%s\"", k)
	case arrayLit:
		out := phpstr.OrderedObject{}
		next := int64(0)
		for i, valueExpr := range v.values {
			value, err := eval(valueExpr, env, quiet)
			if err != nil {
				return nil, err
			}
			key := strconv.FormatInt(next, 10)
			if v.keys[i] != nil {
				raw, err := eval(v.keys[i], env, quiet)
				if err != nil {
					return nil, err
				}
				if key, err = ToString(raw); err != nil {
					return nil, err
				}
			}
			if n, err := strconv.ParseInt(key, 10, 64); err == nil && n >= next {
				next = n + 1
			}
			replaced := false
			for j := range out {
				if out[j].Key == key {
					out[j].Value, replaced = value, true
				}
			}
			if !replaced {
				out = append(out, phpstr.KeyValue{Key: key, Value: value})
			}
		}
		return out, nil
	case call:
		fn, ok := env.Funcs[strings.ToLower(v.name)]
		if !ok {
			return nil, fail("%s() is not allowed in templates", v.name)
		}
		args, err := evalArgs(v.args, env)
		if err != nil {
			return nil, err
		}
		return fn(env, args)
	case unary:
		operand, err := eval(v.operand, env, quiet)
		if err != nil {
			return nil, err
		}
		if v.op == "!" {
			return !Truthy(operand), nil
		}
		return arithmetic("-", int64(0), operand)
	case ternary:
		if v.yes == nil {
			cond, err := eval(v.cond, env, false)
			if err != nil {
				return nil, err
			}
			if Truthy(cond) {
				return cond, nil
			}
			return eval(v.no, env, quiet)
		}
		cond, err := eval(v.cond, env, false)
		if err != nil {
			return nil, err
		}
		if Truthy(cond) {
			return eval(v.yes, env, quiet)
		}
		return eval(v.no, env, quiet)
	case binary:
		if v.op == "??" {
			left, err := eval(v.left, env, true)
			if err != nil {
				return nil, err
			}
			if left != nil {
				return left, nil
			}
			return eval(v.right, env, quiet)
		}
		left, err := eval(v.left, env, quiet)
		if err != nil {
			return nil, err
		}
		if v.op == "&&" && !Truthy(left) {
			return false, nil
		}
		if v.op == "||" && Truthy(left) {
			return true, nil
		}
		right, err := eval(v.right, env, quiet)
		if err != nil {
			return nil, err
		}
		switch v.op {
		case "&&", "||":
			return Truthy(right), nil
		case ".":
			a, err := ToString(left)
			if err != nil {
				return nil, err
			}
			b, err := ToString(right)
			if err != nil {
				return nil, err
			}
			return a + b, nil
		case "==":
			return looseEquals(left, right), nil
		case "!=":
			return !looseEquals(left, right), nil
		case "===":
			return strictEquals(left, right), nil
		case "!==":
			return !strictEquals(left, right), nil
		case "<", ">", "<=", ">=":
			c, err := compare(left, right)
			if err != nil {
				return nil, err
			}
			return map[string]bool{"<": c < 0, ">": c > 0, "<=": c <= 0, ">=": c >= 0}[v.op], nil
		}
		return arithmetic(v.op, left, right)
	}
	return nil, fail("unsupported expression")
}

func evalArgs(list []expr, env *Env) ([]any, error) {
	out := make([]any, len(list))
	for i, a := range list {
		v, err := eval(a, env, false)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func prop(target any, name string, quiet bool) (any, error) {
	switch t := target.(type) {
	case Model:
		if value, ok := t.Prop(name); ok {
			return value, nil
		}
	case phpstr.OrderedObject:
		for _, kv := range t {
			if kv.Key == name {
				return kv.Value, nil
			}
		}
	case map[string]any:
		if value, ok := t[name]; ok {
			return value, nil
		}
	default:
		if quiet {
			return nil, nil
		}
		return nil, fail("Attempt to read property \"%s\" on %T", name, target)
	}
	if quiet {
		return nil, nil
	}
	return nil, fail("Undefined property: %s", name)
}
