package blade

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestPHPDateMatchesPHP(t *testing.T) {
	loc, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skip("timezone data unavailable")
	}
	f, err := os.Open("testdata/dates.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	layouts := []string{"F j, Y, g:i A", "M d, Y", "D, d M Y H:i:s O jS l N w z W t L y a h G e T P", `\T\o\d\a\y Y`}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var row []string
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		at, err := time.ParseInLocation("2006-01-02 15:04:05", row[0], loc)
		if err != nil {
			t.Fatal(err)
		}
		for i, layout := range layouts {
			if got := PHPDate(at, layout); got != row[i+1] {
				t.Errorf("%s %q:\n got  %q\n want %q", row[0], layout, got, row[i+1])
			}
		}
	}
}
