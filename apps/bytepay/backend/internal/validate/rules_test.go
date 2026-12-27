package validate

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

func TestRulesMatchLaravel(t *testing.T) {
	raw, err := os.ReadFile("testdata/rules.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Case      string          `json:"case"`
		Rules     string          `json:"rules"`
		Present   bool            `json:"present"`
		Value     json.RawMessage `json:"value"`
		Errors    []string        `json:"errors"`
		Exception bool            `json:"exception"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		value, _ := phpstr.DecodeJSON(string(c.Value))
		e := New(context.Background())
		err := e.Rules("properties.k", "Tax ID", value, c.Present, c.Rules)
		if c.Exception {
			if err == nil {
				t.Errorf("%s %q: laravel threw, go returned %v", c.Case, c.Rules, e.byName["properties.k"])
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %q: unexpected %v", c.Case, c.Rules, err)
			continue
		}
		got := e.byName["properties.k"]
		if !slices.Equal(got, c.Errors) && !(len(got) == 0 && len(c.Errors) == 0) {
			t.Errorf("%s %q:\n  laravel %q\n  go      %q", c.Case, c.Rules, c.Errors, got)
		}
	}
}
