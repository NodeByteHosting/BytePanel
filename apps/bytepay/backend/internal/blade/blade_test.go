package blade

import (
	"encoding/json"
	"os"
	"testing"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

func convert(v any) any {
	switch t := v.(type) {
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n
		}
		f, _ := t.Float64()
		return f
	case phpstr.OrderedObject:
		out := make(phpstr.OrderedObject, len(t))
		for i, kv := range t {
			out[i] = phpstr.KeyValue{Key: kv.Key, Value: convert(kv.Value)}
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = convert(item)
		}
		return out
	}
	return v
}

func TestMatchesLaravelBlade(t *testing.T) {
	rawCases, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	rawExpected, err := os.ReadFile("testdata/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	decoded, ok := phpstr.DecodeJSON(string(rawCases))
	if !ok {
		t.Fatal("cases.json is invalid")
	}
	var expected []struct {
		Out   *string `json:"out"`
		Error string  `json:"error"`
	}
	if err := json.Unmarshal(rawExpected, &expected); err != nil {
		t.Fatal(err)
	}
	for i, c := range decoded.([]any) {
		fields := c.(phpstr.OrderedObject)
		var tpl string
		vars := map[string]any{}
		for _, kv := range fields {
			switch kv.Key {
			case "tpl":
				tpl = kv.Value.(string)
			case "vars":
				if obj, ok := kv.Value.(phpstr.OrderedObject); ok {
					for _, v := range obj {
						vars[v.Key] = convert(v.Value)
					}
				}
			}
		}
		got, err := Render(tpl, &Env{Vars: vars, Funcs: Standard()})
		want := expected[i]
		if want.Out == nil {
			if err == nil {
				t.Errorf("case %d %q: Laravel failed (%s) but Go rendered %q", i, tpl, want.Error, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("case %d %q: %v", i, tpl, err)
			continue
		}
		if got != *want.Out {
			t.Errorf("case %d %q:\n got  %q\n want %q", i, tpl, got, *want.Out)
		}
	}
}

func TestRejectsArbitraryCode(t *testing.T) {
	for _, tpl := range []string{"{{ system('id') }}", "{{ $user->delete() }}", "{{ eval('1') }}", "@php echo 1; @endphp{{ 1 }}"} {
		if out, err := Render(tpl, &Env{Vars: map[string]any{"user": map[string]any{}}, Funcs: Standard()}); err == nil {
			t.Errorf("%q rendered %q, expected an error", tpl, out)
		}
	}
}
