package pricing

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"strconv"
)

const userMorph = `App\Models\User`

//go:embed countries.json
var countriesJSON []byte

var countries = func() [][2]string {
	var list [][2]string
	if err := json.Unmarshal(countriesJSON, &list); err != nil {
		panic(err)
	}
	return list
}()

type TaxRate struct {
	Name    string
	Rate    float64
	RateRaw string
	Country string
}

func UserTax(ctx context.Context, db *sql.DB, user int64) (*TaxRate, error) {
	var country sql.NullString
	err := db.QueryRowContext(ctx,
		`SELECT value FROM properties WHERE model_type = ? AND model_id = ? AND `+"`key`"+` = 'country' ORDER BY id LIMIT 1`, userMorph, user,
	).Scan(&country)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	var lookup any
	if country.Valid {
		value := country.String
		if value != "" && value != "0" {
			for _, pair := range countries {
				if pair[1] == value {
					if pair[0] != "" && pair[0] != "0" {
						value = pair[0]
					}
					break
				}
			}
		}
		lookup = value
	}

	var rate TaxRate
	var raw string
	err = db.QueryRowContext(ctx,
		`SELECT name, rate, country FROM tax_rates WHERE country IN (?, 'all') ORDER BY country = ? DESC LIMIT 1`, lookup, lookup,
	).Scan(&rate.Name, &raw, &rate.Country)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rate.Rate, _ = strconv.ParseFloat(raw, 64)
	rate.RateRaw = raw
	return &rate, nil
}

func Countries() [][2]string {
	return countries
}
