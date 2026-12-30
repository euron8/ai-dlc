package steer

import (
	"strconv"
	"time"

	regexp "ai-dlc/internal/base/lazyre"
)

// timeRe is the one grammar every flag and every record time is read by: a date, or a date, T, hours and
// minutes with optional seconds and fraction, and then Z, an offset, or no zone. A space may stand for the
// T only before a zone: with no zone the two spellings never meant the same instant.
var timeRe = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})(?:(?:T([0-9]{2}):([0-9]{2})(?::([0-9]{2})(?:\.([0-9]+))?)?(Z|[+-][0-9]{2}:?[0-9]{2})?)|(?: ([0-9]{2}):([0-9]{2})(?::([0-9]{2})(?:\.([0-9]+))?)?(Z|[+-][0-9]{2}:?[0-9]{2})))?$`)

// ParseTime reads a timestamp as milliseconds since 1970. A date alone is that day's start in UTC. A time
// with no zone is read in zoneless; nil reads it in UTC. ok is false for any other text and for a date or
// time that does not exist.
func ParseTime(s string, zoneless *time.Location) (ms int64, ok bool) {
	m := timeRe.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	if m[9] != "" {
		copy(m[4:9], m[9:14])
	}
	num := func(i int) int { n, _ := strconv.Atoi(m[i]); return n }
	year, month, day := num(1), num(2), num(3)
	if month < 1 || month > 12 || day < 1 {
		return 0, false
	}
	loc := time.UTC
	hour, min, sec, milli := 0, 0, 0, 0
	if m[4] != "" {
		hour, min = num(4), num(5)
		if m[6] != "" {
			sec = num(6)
		}
		if f := m[7]; f != "" {
			for len(f) < 3 {
				f += "0"
			}
			milli, _ = strconv.Atoi(f[:3])
		}
		if hour > 23 || min > 59 || sec > 59 {
			return 0, false
		}
		switch z := m[8]; {
		case z == "Z":
		case z == "":
			if zoneless != nil {
				loc = zoneless
			}
		default:
			oh, _ := strconv.Atoi(z[1:3])
			om, _ := strconv.Atoi(z[len(z)-2:])
			if oh > 23 || om > 59 {
				return 0, false
			}
			off := oh*3600 + om*60
			if z[0] == '-' {
				off = -off
			}
			loc = time.FixedZone("", off)
		}
	}
	t := time.Date(year, time.Month(month), day, hour, min, sec, milli*1e6, loc)
	// A day the month does not have rolls over into the next; such a date does not exist.
	if y, mo, d := t.Date(); y != year || int(mo) != month || d != day {
		return 0, false
	}
	return t.UnixMilli(), true
}

// formatTime writes milliseconds since 1970 as a UTC time ending in Z, with the fraction only when it is
// not zero.
func formatTime(ms int64) string {
	t := time.UnixMilli(ms).UTC()
	if ms%1000 == 0 {
		return t.Format("2006-01-02T15:04:05Z")
	}
	return t.Format("2006-01-02T15:04:05.000Z")
}

// capturedAtRe is the form the accepted-capture route asks of the citation's time: a time of day, minutes at
// least.
var capturedAtRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?(Z|[+-][0-9]{2}:[0-9]{2})?$`)
