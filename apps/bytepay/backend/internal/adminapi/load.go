package adminapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

type row struct {
	res       *resource
	values    map[string]any
	relations map[string][]*row
	loaded    map[string]bool
}

func (r *row) id() string {
	return fmt.Sprint(r.values["id"])
}

type loader struct {
	ctx      context.Context
	db       *sql.DB
	location *time.Location
}

func (l *loader) query(res *resource, sqlText string, args ...any) ([]*row, error) {
	rows, err := l.db.QueryContext(l.ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	var out []*row
	for rows.Next() {
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := map[string]any{}
		for i, col := range columns {
			if _, dup := m[col]; dup {
				continue
			}
			m[col] = convert(values[i], types[i].DatabaseTypeName())
		}
		out = append(out, &row{res: res, values: m, relations: map[string][]*row{}, loaded: map[string]bool{}})
	}
	return out, rows.Err()
}

func convert(v any, dbType string) any {
	if v == nil {
		return nil
	}
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	s, isString := v.(string)
	if !isString {
		return v
	}
	switch strings.ToUpper(strings.TrimPrefix(strings.ToUpper(dbType), "UNSIGNED ")) {
	case "INT", "BIGINT", "TINYINT", "SMALLINT", "MEDIUMINT", "YEAR":
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
	case "FLOAT", "DOUBLE":
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
	}
	return s
}

const isoLayout = "2006-01-02T15:04:05.000000Z"

func (l *loader) value(a attr, v any) any {
	if v == nil {
		return nil
	}
	switch a.cast {
	case asInt:
		switch t := v.(type) {
		case int64:
			return t
		case string:
			n, _ := strconv.ParseInt(t, 10, 64)
			return n
		}
	case asDateTime, asDate:
		if tm, ok := v.(time.Time); ok {
			local := time.Date(tm.Year(), tm.Month(), tm.Day(), tm.Hour(), tm.Minute(), tm.Second(), tm.Nanosecond(), l.location)
			if a.cast == asDate {
				local = time.Date(tm.Year(), tm.Month(), tm.Day(), 0, 0, 0, 0, l.location)
			}
			return local.UTC().Format(isoLayout)
		}
		s := fmt.Sprint(v)
		layout := "2006-01-02 15:04:05"
		if len(s) == 10 {
			layout = "2006-01-02"
		}
		parsed, err := time.ParseInLocation(layout, s, l.location)
		if err != nil {
			return s
		}
		if a.cast == asDate {
			parsed = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, l.location)
		}
		return parsed.UTC().Format(isoLayout)
	case asDecimal2:
		f, err := strconv.ParseFloat(fmt.Sprint(v), 64)
		if err != nil {
			return v
		}
		return money.NumberFormat(f, 2, ".", "")
	case asFloat:
		f, err := strconv.ParseFloat(fmt.Sprint(v), 64)
		if err != nil {
			return v
		}
		return f
	case asArray:
		decoded, ok := phpstr.DecodeJSON(fmt.Sprint(v))
		if !ok {
			return nil
		}
		return decoded
	}
	return v
}

func ids(rows []*row, column string) []any {
	seen := map[string]bool{}
	var out []any
	for _, r := range rows {
		v := r.values[column]
		if v == nil {
			continue
		}
		key := fmt.Sprint(v)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, v)
	}
	return out
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func (l *loader) load(parents []*row, path []string) error {
	if len(parents) == 0 || len(path) == 0 {
		return nil
	}
	res := parents[0].res
	rel, ok := res.relation(path[0])
	if !ok {
		return fmt.Errorf("Call to undefined relationship [%s] on model [%s].", path[0], res.model)
	}
	target := resources[rel.target]
	if !parents[0].loaded[rel.name] {
		if err := l.loadRelation(parents, rel, target); err != nil {
			return err
		}
	}
	if len(path) == 1 {
		return nil
	}
	var children []*row
	for _, p := range parents {
		children = append(children, p.relations[rel.name]...)
	}
	return l.load(children, path[1:])
}

func (l *loader) loadRelation(parents []*row, rel relation, target *resource) error {
	for _, p := range parents {
		p.loaded[rel.name] = true
		p.relations[rel.name] = nil
	}
	switch rel.kind {
	case belongsTo:
		keys := ids(parents, rel.key)
		if len(keys) == 0 {
			return nil
		}
		found, err := l.query(target, "SELECT * FROM `"+target.table+"` WHERE `"+target.table+"`.`id` IN ("+placeholders(len(keys))+")", keys...)
		if err != nil {
			return err
		}
		byID := map[string]*row{}
		for _, f := range found {
			byID[f.id()] = f
		}
		for _, p := range parents {
			if v := p.values[rel.key]; v != nil {
				if f, ok := byID[fmt.Sprint(v)]; ok {
					p.relations[rel.name] = []*row{f}
				}
			}
		}
	case hasMany, morphMany:
		keys := ids(parents, "id")
		if len(keys) == 0 {
			return nil
		}
		sqlText := "SELECT * FROM `" + target.table + "` WHERE `" + target.table + "`.`" + rel.key + "` IN (" + placeholders(len(keys)) + ")"
		args := keys
		if rel.kind == morphMany {
			column := rel.other
			if column == "" {
				column = "model_type"
			}
			sqlText = "SELECT * FROM `" + target.table + "` WHERE `" + target.table + "`.`" + rel.key + "` IN (" + placeholders(len(keys)) + ") AND `" + target.table + "`.`" + column + "` = ?"
			args = append(append([]any{}, keys...), rel.morph)
		}
		if rel.orderBy != "" {
			sqlText += " ORDER BY `" + rel.orderBy + "` ASC"
		}
		found, err := l.query(target, sqlText, args...)
		if err != nil {
			return err
		}
		byParent := map[string][]*row{}
		for _, f := range found {
			k := fmt.Sprint(f.values[rel.key])
			byParent[k] = append(byParent[k], f)
		}
		for _, p := range parents {
			p.relations[rel.name] = byParent[p.id()]
		}
	case throughInvoiceItems:
		keys := ids(parents, "id")
		if len(keys) == 0 {
			return nil
		}
		found, err := l.query(target, "SELECT `invoices`.*, `invoice_items`.`reference_id` AS laravel_through_key FROM `invoices` INNER JOIN `invoice_items` ON `invoice_items`.`invoice_id` = `invoices`.`id` WHERE `reference_type` = ? AND `invoice_items`.`reference_id` IN ("+placeholders(len(keys))+")",
			append([]any{rel.morph}, keys...)...)
		if err != nil {
			return err
		}
		byParent := map[string][]*row{}
		for _, f := range found {
			k := fmt.Sprint(f.values["laravel_through_key"])
			byParent[k] = append(byParent[k], f)
		}
		for _, p := range parents {
			p.relations[rel.name] = byParent[p.id()]
		}
	}
	return nil
}

func jsonValue(v any) any {
	if s, ok := v.(string); ok {
		return s
	}
	if n, ok := v.(json.Number); ok {
		return n
	}
	return v
}
