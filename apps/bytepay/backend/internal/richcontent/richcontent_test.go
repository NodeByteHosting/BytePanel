package richcontent

import (
	"encoding/json"
	"os"
	"testing"
)

var knownDifferences = map[string]bool{
	"<p>Nested <em>em <strong>strong</em> text</strong></p>": true,
}

func TestSafeHTMLMatchesLaravel(t *testing.T) {
	for _, file := range []string{"testdata/safe_html.json", "testdata/safe_html_2.json"} {
		checkCorpus(t, file)
	}
}

func checkCorpus(t *testing.T, file string) {
	raw, err := os.ReadFile(file)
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
		if knownDifferences[c.Src] {
			continue
		}
		if got := SafeHTML(c.Src); got != c.HTML {
			t.Errorf("SafeHTML(%q)\n got %q\nwant %q", c.Src, got, c.HTML)
		}
	}
}
