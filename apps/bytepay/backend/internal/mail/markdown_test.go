package mail

import (
	"encoding/json"
	"os"
	"testing"
)

func TestMarkdownMatchesLaravel(t *testing.T) {
	var samples, expected []string
	for name, target := range map[string]*[]string{"testdata/markdown.json": &samples, "testdata/markdown.expected.json": &expected} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, target); err != nil {
			t.Fatal(err)
		}
	}
	for i, src := range samples {
		got, err := Markdown(src)
		if err != nil {
			t.Fatal(err)
		}
		if got != expected[i] {
			t.Errorf("sample %d:\n got  %q\n want %q", i, got, expected[i])
		}
	}
}

func TestMarkdownEndsWithNewlineAfterHTMLBlock(t *testing.T) {
	got, err := Markdown("Hi\n<div class=\"action\">\n  <a>x</a>\n</div>")
	if err != nil {
		t.Fatal(err)
	}
	if want := "<p>Hi</p>\n<div class=\"action\">\n  <a>x</a>\n</div>\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownStrippedMatchesLeague(t *testing.T) {
	raw, err := os.ReadFile("testdata/markdown_strip.expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Src  string `json:"src"`
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got, err := MarkdownStripped(c.Src, true)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.HTML {
			t.Errorf("markdown %q\n got %q\nwant %q", c.Src, got, c.HTML)
		}
	}
}
