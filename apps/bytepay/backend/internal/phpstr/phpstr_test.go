package phpstr

import (
	"encoding/json"
	"os"
	"testing"

	"nodebytehosting/bytepay-backend/internal/richtext"
)

type vectors struct {
	StripTags []struct{ Input, Output string } `json:"strip_tags"`
	Decode    []struct{ Input, Output string } `json:"decode"`
	Squish    []struct{ Input, Output string } `json:"squish"`
	Limit     []struct {
		Input  string `json:"input"`
		Limit  int    `json:"limit"`
		Output string `json:"output"`
	} `json:"limit"`
	Excerpt []struct {
		Input  string `json:"input"`
		Limit  int    `json:"limit"`
		Output string `json:"output"`
	} `json:"excerpt"`
}

func load(t *testing.T) vectors {
	t.Helper()
	raw, err := os.ReadFile("testdata/phpstr.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestStripTags(t *testing.T) {
	for _, c := range load(t).StripTags {
		if got := StripTags(c.Input); got != c.Output {
			t.Errorf("strip_tags(%q) = %q, want %q", c.Input, got, c.Output)
		}
	}
}

func TestHTMLEntityDecode(t *testing.T) {
	for _, c := range load(t).Decode {
		if got := HTMLEntityDecode(c.Input); got != c.Output {
			t.Errorf("html_entity_decode(%q) = %q, want %q", c.Input, got, c.Output)
		}
	}
}

func TestSquish(t *testing.T) {
	for _, c := range load(t).Squish {
		if got := Squish(c.Input); got != c.Output {
			t.Errorf("squish(%q) = %q, want %q", c.Input, got, c.Output)
		}
	}
}

func TestLimit(t *testing.T) {
	for _, c := range load(t).Limit {
		if got := Limit(c.Input, c.Limit); got != c.Output {
			t.Errorf("limit(%q, %d) = %q, want %q", c.Input, c.Limit, got, c.Output)
		}
	}
}

func TestExcerpt(t *testing.T) {
	for _, c := range load(t).Excerpt {
		html := ""
		if rendered := richtext.ToHTML(&c.Input); rendered != nil {
			html = *rendered
		}
		if got := Excerpt(html, c.Limit); got != c.Output {
			t.Errorf("excerpt(%q, %d) = %q, want %q", c.Input, c.Limit, got, c.Output)
		}
	}
}

func TestHeadline(t *testing.T) {
	raw, err := os.ReadFile("testdata/phpstr.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Headline []struct{ Input, Output string } `json:"headline"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Headline {
		if got := Headline(c.Input); got != c.Output {
			t.Errorf("headline(%q) = %q, want %q", c.Input, got, c.Output)
		}
	}
}

func TestFloatJSON(t *testing.T) {
	for value, want := range map[float64]string{10: "10.0", 12.49: "12.49", 0: "0.0", 1e20: "1.0e+20", -2.5: "-2.5"} {
		if got := JSONEncode(Float(value)); got != want {
			t.Errorf("%v: got %s, want %s", value, got, want)
		}
	}
}
