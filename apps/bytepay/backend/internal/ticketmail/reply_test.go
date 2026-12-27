package ticketmail

import (
	"encoding/json"
	"os"
	"testing"
)

func TestParseReplyMatchesPHP(t *testing.T) {
	raw, err := os.ReadFile("testdata/replies.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ In, Out string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := ParseReply(c.In); got != c.Out {
			t.Errorf("ParseReply(%q)\n got %q\nwant %q", c.In, got, c.Out)
		}
	}
}
