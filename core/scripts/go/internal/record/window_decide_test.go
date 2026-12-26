package record

import (
	"math"
	"testing"
	"time"
)

func TestWindowParse(t *testing.T) {
	for raw, want := range map[string]int64{
		"400k": 400000, "1m": 1000000, "1M": 1000000, " 400 K\n": 400000, "1.5m": 1500000, ".5m": 500000,
		"100": 100000, "1000": 1000000, "99": 99, "1001": 1001, "400000": 400000, "0": 0, "0k": 0, "0400": 400000, "0050000": 20480,
		"400kk": 400000, "400km": 400000000, "400mk": 400000, "1e3k": 1000000, "1ek": 1000, "1.2.3m": 1200000, "4o0k": 4000,
		"400,000k": 400000, "+400k": 400000, "-5k": -5000, "0x190k": 400000, "0x1.8p3k": 12000, "0xk": 0,
		"m": 0, "k": 0, "xm": 0, "--5k": 0, "autok": 0, "nank": 0,
		"infk": math.MaxInt64, "1e999k": math.MaxInt64, "99999999999999999999k": math.MaxInt64, "-99999999999999999999k": math.MinInt64,
		"99999999999999999999": math.MaxInt64, "0777777777777777777777777": math.MaxInt64,
	} {
		if got, ok := WindowParse(raw); !ok || got != want {
			t.Errorf("%q: %d %v, want %d", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"", " ", "auto", "AUTO", "4o0", "400kb", "1e3", "0x190", "1.5", "-1", "0900000", "08"} {
		if got, ok := WindowParse(raw); ok {
			t.Errorf("%q was read as %d", raw, got)
		}
	}
}

func TestWindowRuntime(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, c := range []struct {
		label, text string
		window, max int64
	}{
		{"fresh", `{"session_id":"s","ts":1000,"target":262144,"window":300000}`, 262144, 300000},
		{"at the age limit", `{"session_id":"s","ts":940,"target":262144.9}`, 262144, 0},
		{"no model window", `{"session_id":"s","ts":1000.5,"target":5,"window":null}`, 5, 0},
		{"past the age limit", `{"session_id":"s","ts":939,"target":262144}`, 0, 0},
		{"from the future", `{"session_id":"s","ts":1061,"target":262144}`, 0, 0},
		{"another session's", `{"session_id":"t","ts":1000,"target":262144}`, 0, 0},
		{"no session", `{"ts":1000,"target":262144}`, 0, 0},
		{"no time", `{"session_id":"s","target":262144}`, 0, 0},
		{"a time in quotes", `{"session_id":"s","ts":"1000","target":262144}`, 0, 0},
		{"null target", `{"session_id":"s","ts":1000,"target":null}`, 0, 0},
		{"zero target", `{"session_id":"s","ts":1000,"target":0}`, 0, 0},
		{"negative target", `{"session_id":"s","ts":1000,"target":-5}`, 0, 0},
		{"target in quotes", `{"session_id":"s","ts":1000,"target":"262144"}`, 0, 0},
		{"half written", `{"session_id":"s","ts":1000,"target":26`, 0, 0},
		{"a list", `[]`, 0, 0},
		{"empty", ``, 0, 0},
	} {
		a, ok := windowRuntime([]byte(c.text), "s", now, 60)
		if ok != (c.window > 0) || a.Window != c.window || a.ModelMax != c.max || a.Known != ok {
			t.Errorf("%s: %+v %v", c.label, a, ok)
		}
	}
	if _, ok := windowRuntime([]byte(`{"session_id":"","ts":1000,"target":5}`), "", now, 60); ok {
		t.Error("a caller with no session was answered")
	}
	if windowAge("") != 60 || windowAge("5m") != 60 || windowAge("7") != 7 || windowAge("0") != 0 {
		t.Error("the age limit")
	}
}

func TestWindowInRange(t *testing.T) {
	for n, want := range map[int64]bool{0: false, 49999: false, 50000: true, 2000000: true, 2000001: false} {
		if WindowInRange(n) != want {
			t.Errorf("%d", n)
		}
	}
}
