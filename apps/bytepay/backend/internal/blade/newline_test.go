package blade

import "testing"

func TestDirectivesSwallowTheirNewline(t *testing.T) {
	cases := []struct {
		src  string
		vars map[string]any
		want string
	}{
		{"- a: {{ $a }}\n@if($a)\n- b\n@endif\n- c\n\n@if($t === 'x')\nX\n@else\nY\n@endif\n", map[string]any{"a": "A", "t": "z"}, "- a: A\n- b\n- c\n\nY\n"},
		{"@if(true)\r\nZ\r\n@endif\r\nW", nil, "Z\r\nW"},
		{"@foreach($list as $i)\n{{ $i }}\n@endforeach\nend", map[string]any{"list": []any{int64(1), int64(2)}}, "1\n2\nend"},
	}
	for _, c := range cases {
		got, err := Render(c.src, &Env{Vars: c.vars})
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("render %q\n got %q\nwant %q", c.src, got, c.want)
		}
	}
}
