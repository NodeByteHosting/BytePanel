package phpstr

import (
	"encoding/json"
	"os"
	"testing"
)

func TestQueryMatchesPHP(t *testing.T) {
	raw, err := os.ReadFile("testdata/query.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct{ Raw, Parsed, Cleaned string }
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	keep := map[string]bool{"current_password": true, "password": true, "password_confirmation": true}
	for _, v := range vectors {
		parsed := ParseQuery(v.Raw)
		if got := BuildQuery(parsed); got != v.Parsed {
			t.Errorf("%q parsed:\n got %q\nwant %q", v.Raw, got, v.Parsed)
		}
		if got := BuildQuery(CleanQuery(parsed, "", keep)); got != v.Cleaned {
			t.Errorf("%q cleaned:\n got %q\nwant %q", v.Raw, got, v.Cleaned)
		}
	}
}
