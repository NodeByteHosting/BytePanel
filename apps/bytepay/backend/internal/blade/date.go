package blade

import (
	"strconv"
	"strings"
	"time"
)

type Date struct{ time.Time }

func (d Date) String() string {
	return d.Format("2006-01-02 15:04:05")
}

func (d Date) Call(name string, args []any) (any, error) {
	switch name {
	case "format":
		layout, err := stringArg(args, 0)
		if err != nil {
			return nil, err
		}
		return PHPDate(d.Time, layout), nil
	case "toDateString":
		return d.Format("2006-01-02"), nil
	case "toDateTimeString":
		return d.String(), nil
	case "toIso8601String":
		return d.Format("2006-01-02T15:04:05-07:00"), nil
	case "timestamp", "getTimestamp":
		return d.Unix(), nil
	}
	return nil, fail("Call to undefined method Carbon::%s()", name)
}

func (d Date) Prop(name string) (any, bool) {
	switch name {
	case "year":
		return int64(d.Year()), true
	case "month":
		return int64(d.Month()), true
	case "day":
		return int64(d.Day()), true
	case "timestamp":
		return d.Unix(), true
	}
	return nil, false
}

func suffix(day int) string {
	if day%100 >= 11 && day%100 <= 13 {
		return "th"
	}
	switch day % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	}
	return "th"
}

func pad(n, width int) string {
	s := strconv.Itoa(n)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func PHPDate(t time.Time, layout string) string {
	var b strings.Builder
	for i := 0; i < len(layout); i++ {
		c := layout[i]
		if c == '\\' && i+1 < len(layout) {
			i++
			b.WriteByte(layout[i])
			continue
		}
		hour12 := t.Hour() % 12
		if hour12 == 0 {
			hour12 = 12
		}
		switch c {
		case 'd':
			b.WriteString(pad(t.Day(), 2))
		case 'D':
			b.WriteString(t.Weekday().String()[:3])
		case 'j':
			b.WriteString(strconv.Itoa(t.Day()))
		case 'l':
			b.WriteString(t.Weekday().String())
		case 'N':
			w := int(t.Weekday())
			if w == 0 {
				w = 7
			}
			b.WriteString(strconv.Itoa(w))
		case 'S':
			b.WriteString(suffix(t.Day()))
		case 'w':
			b.WriteString(strconv.Itoa(int(t.Weekday())))
		case 'z':
			b.WriteString(strconv.Itoa(t.YearDay() - 1))
		case 'W':
			_, week := t.ISOWeek()
			b.WriteString(pad(week, 2))
		case 'F':
			b.WriteString(t.Month().String())
		case 'M':
			b.WriteString(t.Month().String()[:3])
		case 'm':
			b.WriteString(pad(int(t.Month()), 2))
		case 'n':
			b.WriteString(strconv.Itoa(int(t.Month())))
		case 't':
			b.WriteString(strconv.Itoa(time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()))
		case 'L':
			y := t.Year()
			if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		case 'o':
			year, _ := t.ISOWeek()
			b.WriteString(strconv.Itoa(year))
		case 'Y':
			b.WriteString(strconv.Itoa(t.Year()))
		case 'y':
			b.WriteString(pad(t.Year()%100, 2))
		case 'a':
			b.WriteString(map[bool]string{true: "am", false: "pm"}[t.Hour() < 12])
		case 'A':
			b.WriteString(map[bool]string{true: "AM", false: "PM"}[t.Hour() < 12])
		case 'g':
			b.WriteString(strconv.Itoa(hour12))
		case 'G':
			b.WriteString(strconv.Itoa(t.Hour()))
		case 'h':
			b.WriteString(pad(hour12, 2))
		case 'H':
			b.WriteString(pad(t.Hour(), 2))
		case 'i':
			b.WriteString(pad(t.Minute(), 2))
		case 's':
			b.WriteString(pad(t.Second(), 2))
		case 'u':
			b.WriteString(pad(t.Nanosecond()/1000, 6))
		case 'v':
			b.WriteString(pad(t.Nanosecond()/1000000, 3))
		case 'e':
			b.WriteString(t.Location().String())
		case 'T':
			name, _ := t.Zone()
			b.WriteString(name)
		case 'O', 'P', 'p':
			_, offset := t.Zone()
			sign := "+"
			if offset < 0 {
				sign, offset = "-", -offset
			}
			if c == 'p' && offset == 0 {
				b.WriteByte('Z')
				break
			}
			sep := ""
			if c != 'O' {
				sep = ":"
			}
			b.WriteString(sign + pad(offset/3600, 2) + sep + pad(offset%3600/60, 2))
		case 'Z':
			_, offset := t.Zone()
			b.WriteString(strconv.Itoa(offset))
		case 'c':
			b.WriteString(t.Format("2006-01-02T15:04:05-07:00"))
		case 'r':
			b.WriteString(t.Format("Mon, 02 Jan 2006 15:04:05 -0700"))
		case 'U':
			b.WriteString(strconv.FormatInt(t.Unix(), 10))
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
