package money

import (
	"encoding/json"
	"os"
	"testing"
)

type fixture struct {
	Value  float64 `json:"value"`
	Format *string `json:"format"`
	Money  Money   `json:"money"`
}

func TestMatchesLaravelMoney(t *testing.T) {
	raw, err := os.ReadFile("testdata/money.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []fixture
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}

	for _, c := range cases {
		var currency *Currency
		if c.Format != nil {
			currency = &Currency{Code: "TST", Prefix: "£", Suffix: " TST", Format: *c.Format}
		}
		got := Make(c.Value, currency)
		if got.Amount != c.Money.Amount || got.Formatted != c.Money.Formatted || !sameCode(got.Currency, c.Money.Currency) {
			format := "<nil>"
			if c.Format != nil {
				format = *c.Format
			}
			t.Errorf("value %v format %s: got %+v want %+v", c.Value, format, got, c.Money)
		}
	}
}

func sameCode(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
