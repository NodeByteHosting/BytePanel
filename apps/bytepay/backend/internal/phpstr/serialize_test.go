package phpstr

import (
	"reflect"
	"testing"
)

func TestSerializeMatchesPHP(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{nil, `N;`},
		{true, `b:1;`},
		{false, `b:0;`},
		{int64(5), `i:5;`},
		{int64(-12), `i:-12;`},
		{0.1, `d:0.1;`},
		{1.0, `d:1;`},
		{1e25, `d:1.0E+25;`},
		{"héllo", `s:6:"héllo";`},
		{OrderedObject{{Key: "user_id", Value: int64(5)}, {Key: "remember", Value: true}}, `a:2:{s:7:"user_id";i:5;s:8:"remember";b:1;}`},
		{OrderedObject{{Key: "0", Value: int64(1)}, {Key: "a", Value: []any{int64(2), int64(3)}}}, `a:2:{i:0;i:1;s:1:"a";a:2:{i:0;i:2;i:1;i:3;}}`},
		{"2.50", `s:4:"2.50";`},
	}
	for _, c := range cases {
		got, err := Serialize(c.value)
		if err != nil || got != c.want {
			t.Errorf("%#v: got %q (%v), want %q", c.value, got, err, c.want)
		}
	}
}

func TestUnserializeRoundTrip(t *testing.T) {
	cases := map[string]any{
		`N;`:           nil,
		`b:1;`:         true,
		`i:-12;`:       int64(-12),
		`d:0.5;`:       0.5,
		`s:6:"héllo";`: "héllo",
		`s:3:"a"b";`:   `a"b`,
		`a:2:{s:7:"user_id";i:5;s:8:"remember";b:1;}`: OrderedObject{{Key: "user_id", Value: int64(5)}, {Key: "remember", Value: true}},
		`a:1:{i:0;a:0:{}}`:                            OrderedObject{{Key: "0", Value: OrderedObject{}}},
	}
	for raw, want := range cases {
		got, err := Unserialize(raw)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %#v (%v), want %#v", raw, got, err, want)
		}
	}
	for _, bad := range []string{``, `i:5`, `s:10:"short";`, `a:1:{i:0;}`, `O:8:"stdClass":0:{}`, `i:5;x`} {
		if _, err := Unserialize(bad); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
}
