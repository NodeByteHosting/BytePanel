package main

import (
	"bytes"
	"encoding/json"
	"time"
)

var timestampLayouts = []string{"2006-01-02T15:04:05.000000Z", time.RFC3339Nano, "2006-01-02T15:04:05-07:00", "2006-01-02 15:04:05"}

func parseTimestamp(s string) (time.Time, bool) {
	for _, layout := range timestampLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

var coarseTimestamps = map[string]time.Duration{"last_activity": 70 * time.Second}

func align(a, b any) any {
	return alignWithin(a, b, 2*time.Second)
}

func alignWithin(a, b any, tolerance time.Duration) any {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			return b
		}
		for k, v := range y {
			if av, ok := x[k]; ok {
				within := 2 * time.Second
				if coarse, ok := coarseTimestamps[k]; ok {
					within = coarse
				}
				y[k] = alignWithin(av, v, within)
			}
		}
		return y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return b
		}
		for i := range y {
			y[i] = alignWithin(x[i], y[i], tolerance)
		}
		return y
	case string:
		y, ok := b.(string)
		if !ok || x == y {
			return b
		}
		ta, okA := parseTimestamp(x)
		tb, okB := parseTimestamp(y)
		if okA && okB {
			d := ta.Sub(tb)
			if d < 0 {
				d = -d
			}
			if d <= tolerance {
				return x
			}
		}
	}
	return b
}

func alignTimestamps(laravel, goBody []byte) []byte {
	var a, b any
	da := json.NewDecoder(bytes.NewReader(laravel))
	da.UseNumber()
	db := json.NewDecoder(bytes.NewReader(goBody))
	db.UseNumber()
	if da.Decode(&a) != nil || db.Decode(&b) != nil {
		return goBody
	}
	out, err := json.Marshal(align(a, b))
	if err != nil {
		return goBody
	}
	return out
}
