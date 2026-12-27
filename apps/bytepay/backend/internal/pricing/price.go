package pricing

import (
	"strconv"

	"nodebytehosting/bytepay-backend/internal/money"
)

type Rules struct {
	TaxEnabled bool
	Exclusive  bool
	Tax        *TaxRate
}

type Price struct {
	Price       float64
	SetupFee    float64
	Tax         float64
	SetupFeeTax float64
	Discount    float64
	Original    float64
	Currency    *money.Currency
	Free        bool
}

func round2(value float64) float64 {
	f, _ := strconv.ParseFloat(money.NumberFormat(value, 2, ".", ""), 64)
	return f
}

func FreePrice(currency *money.Currency) Price {
	return Price{Free: true, Currency: currency}
}

func (r Rules) New(price, setupFee float64, currency *money.Currency, applyExclusive bool) Price {
	p := Price{Price: price, SetupFee: setupFee, Original: price, Currency: currency}
	if !r.TaxEnabled || r.Tax == nil {
		return p
	}
	rate := r.Tax.Rate
	if !r.Exclusive || !applyExclusive {
		p.Tax = round2(p.Price - (p.Price / (1 + rate/100)))
		if p.SetupFee != 0 {
			p.SetupFeeTax = round2(p.SetupFee - (p.SetupFee / (1 + rate/100)))
		}
		return p
	}
	p.Tax = round2(p.Price * rate / 100)
	p.Original = p.Price + p.Tax
	p.Price = round2(p.Price + p.Tax)
	if p.SetupFee != 0 {
		p.SetupFeeTax = round2(p.SetupFee * rate / 100)
		p.SetupFee = round2(p.SetupFee + p.SetupFeeTax)
	}
	return p
}

func (p Price) Total() float64 {
	return round2(p.Price + p.SetupFee)
}

func (p Price) TotalTax() float64 {
	return round2(p.Tax + p.SetupFeeTax)
}

func (p Price) Available() bool {
	return p.Currency != nil || p.Free
}
