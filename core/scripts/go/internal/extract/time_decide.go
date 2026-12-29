package extract

import (
	"strconv"
	"time"
)

func isoTime(ms int64) string { return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05Z") }

func hours(ms int64) float64 { return float64(ms) / 3.6e6 }

func itoa(n int) string { return strconv.Itoa(n) }
