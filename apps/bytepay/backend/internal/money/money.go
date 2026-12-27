package money

import (
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

type Currency struct {
	Code   string
	Prefix string
	Suffix string
	Format string
}

type Money struct {
	Amount    string  `json:"amount"`
	Currency  *string `json:"currency"`
	Formatted string  `json:"formatted"`
}

func Make(amount float64, currency *Currency) Money {
	plain := NumberFormat(amount, 2, ".", "")
	if currency == nil {
		return Money{Amount: plain, Formatted: plain}
	}
	code := currency.Code
	return Money{Amount: plain, Currency: &code, Formatted: Format(amount, currency)}
}

func Format(amount float64, currency *Currency) string {
	var body string
	switch currency.Format {
	case "1.000,00":
		body = NumberFormat(amount, 2, ",", ".")
	case "1,000.00":
		body = NumberFormat(amount, 2, ".", ",")
	case "1 000,00":
		body = NumberFormat(amount, 2, ",", " ")
	case "1 000.00":
		body = NumberFormat(amount, 2, ".", " ")
	default:
		body = FloatString(amount)
	}
	return currency.Prefix + body + currency.Suffix
}

func Round(value float64, places int32) decimal.Decimal {
	pre, err := decimal.NewFromString(strconv.FormatFloat(value, 'e', 14, 64))
	if err != nil {
		return decimal.Zero
	}
	return roundHalfAwayFromZero(pre, places)
}

func NumberFormat(value float64, places int32, point, thousands string) string {
	rounded := Round(value, places)
	negative := rounded.IsNegative()
	digits := rounded.Abs().StringFixed(places)

	whole, fraction, _ := strings.Cut(digits, ".")
	var grouped strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteString(thousands)
		}
		grouped.WriteRune(c)
	}

	out := grouped.String()
	if places > 0 {
		out += point + fraction
	}
	if negative {
		out = "-" + out
	}
	return out
}

func FloatString(value float64) string {
	s := strconv.FormatFloat(value, 'g', 14, 64)
	mantissa, exponent, scientific := strings.Cut(s, "e")
	if !scientific {
		return s
	}
	if !strings.Contains(mantissa, ".") {
		mantissa += ".0"
	}
	sign := exponent[0]
	exponent = strings.TrimLeft(exponent[1:], "0")
	if exponent == "" {
		exponent = "0"
	}
	return mantissa + "E" + string(sign) + exponent
}

func roundHalfAwayFromZero(d decimal.Decimal, places int32) decimal.Decimal {
	if d.IsNegative() {
		return d.Neg().Round(places).Neg()
	}
	return d.Round(places)
}
