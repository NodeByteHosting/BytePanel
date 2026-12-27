package attachments

import (
	"encoding/json"
	"os"
	"testing"
)

func TestDispositionMatchesLaravel(t *testing.T) {
	raw, err := os.ReadFile("testdata/disposition.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name   string `json:"name"`
		Header string `json:"header"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := Disposition(c.Name); got != c.Header {
			t.Errorf("Disposition(%q)\n got %q\nwant %q", c.Name, got, c.Header)
		}
	}
}
