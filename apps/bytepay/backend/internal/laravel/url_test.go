package laravel

import (
	"encoding/json"
	"os"
	"testing"
)

func TestIsURLMatchesLaravel(t *testing.T) {
	raw, err := os.ReadFile("testdata/is_url.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		In    string `json:"in"`
		Any   bool   `json:"any"`
		HTTPS bool   `json:"https"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := IsURL(c.In); got != c.Any {
			t.Errorf("IsURL(%q) = %v, want %v", c.In, got, c.Any)
		}
		if got := IsURL(c.In, "https"); got != c.HTTPS {
			t.Errorf("IsURL(%q, https) = %v, want %v", c.In, got, c.HTTPS)
		}
	}
}
