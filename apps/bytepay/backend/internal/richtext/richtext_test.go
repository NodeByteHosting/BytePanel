package richtext

import (
	"encoding/json"
	"os"
	"testing"
)

func TestMatchesLaravelRichContent(t *testing.T) {
	raw, err := os.ReadFile("testdata/richtext.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Input *string `json:"input"`
		HTML  *string `json:"html"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}

	for _, c := range cases {
		got := ToHTML(c.Input)
		if (got == nil) != (c.HTML == nil) || (got != nil && *got != *c.HTML) {
			t.Errorf("input %q\n want %s\n  got %s", deref(c.Input), show(c.HTML), show(got))
		}
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func show(s *string) string {
	if s == nil {
		return "<nil>"
	}
	b, _ := json.Marshal(*s)
	return string(b)
}

func TestMatchesLaravelTicketMarkdown(t *testing.T) {
	raw, err := os.ReadFile("testdata/ticket.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Input string `json:"input"`
		HTML  string `json:"html"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := TicketHTML(c.Input); got != c.HTML {
			t.Errorf("input %q\n want %s\n  got %s", c.Input, show(&c.HTML), show(&got))
		}
	}
}
