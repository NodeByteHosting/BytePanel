package money

import (
	"context"
	"database/sql"
	"strings"
)

func LoadCurrencies(ctx context.Context, db *sql.DB, codes []string) (map[string]*Currency, error) {
	found := map[string]*Currency{}
	if len(codes) == 0 {
		return found, nil
	}
	args := make([]any, len(codes))
	for i, code := range codes {
		args[i] = code
	}
	rows, err := db.QueryContext(ctx, `SELECT code, prefix, suffix, format FROM currencies WHERE code IN (`+strings.TrimSuffix(strings.Repeat("?,", len(codes)), ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Currency
		var prefix, suffix, format sql.NullString
		if err := rows.Scan(&c.Code, &prefix, &suffix, &format); err != nil {
			return nil, err
		}
		c.Prefix, c.Suffix, c.Format = prefix.String, suffix.String, format.String
		found[c.Code] = &c
	}
	return found, rows.Err()
}
