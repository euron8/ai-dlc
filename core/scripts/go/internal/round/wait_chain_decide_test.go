package round

import (
	"testing"
	"time"
)

func TestWaitChainNames(t *testing.T) {
	if got := waitChainName(4711); got != ".shell-4711" {
		t.Errorf("the name of 4711 is %q", got)
	}
	for name, want := range map[string]int{".shell-4711": 4711, ".shell-": 0, ".shell-0": 0, ".shell-01": 0, ".shell-1x": 0, ".Shell-1": 0, "shell-1": 0} {
		if pid, ok := waitChainPid(name); ok != (want > 0) || ok && pid != want {
			t.Errorf("%q: %d %v", name, pid, ok)
		}
	}
}

func TestWaitChainText(t *testing.T) {
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		start string
		want  string
	}{
		{waitChainStart(at, time.UTC), "1000 Wed Jan 2 03:04:05 2030"},
		{waitChainStart(at.AddDate(0, 0, 10), time.UTC), "1000 Sat Jan 12 03:04:05 2030"},
		{waitChainStart(at, time.FixedZone("", -5*3600)), "1000 Tue Jan 1 22:04:05 2030"},
		{waitChainStart(time.Time{}, time.UTC), "1000"},
	} {
		if got := string(waitChainText(1000, tc.start)); got != tc.want {
			t.Errorf("%q, want %q", got, tc.want)
		}
	}
}

func TestWaitChainSame(t *testing.T) {
	const start = "Wed Jan 2 03:04:05 2030"
	for _, tc := range []struct {
		marker, start string
		want          bool
	}{
		{"1000 " + start, start, true},
		{"1000 Wed Jan 2 03:04:06 2030", start, false},
		{"1000 wed jan 2 03:04:05 2030", start, false},
		{"1000  " + start, start, false},
		{"x " + start, start, false},
		{" " + start, start, false},
		{"1000", start, false},
		{"", start, false},
		{"1000", "", false},
		{"1000 ", "", false},
		{"1000 " + start, "", false},
	} {
		if got := waitChainSame([]byte(tc.marker), tc.start); got != tc.want {
			t.Errorf("%q against %q: %v", tc.marker, tc.start, got)
		}
	}
}

func TestWaitChainStale(t *testing.T) {
	for _, tc := range []struct {
		quantum, age int64
		want         bool
	}{{600, 660, false}, {600, 661, true}, {30, 60, false}, {30, 61, true}, {90, 120, false}, {90, 121, true}} {
		if got := waitChainStale(10000, time.Unix(10000-tc.age, 0), tc.quantum); got != tc.want {
			t.Errorf("a wait of %d, a marker %d old: %v", tc.quantum, tc.age, got)
		}
	}
}
