package record

import (
	"testing"
	"time"

	"ai-dlc/internal/base"
)

func TestPendingName(t *testing.T) {
	if n, err := pendingName("recover", "s-1", "toolu_01"); err != nil || n != "s-1.toolu_01.recover" {
		t.Errorf("%q %v", n, err)
	}
	for _, c := range [][3]string{{"", "s", "t"}, {"g", "", "t"}, {"g", "s", ""}, {"g", "s.x", "t"}, {"g", "s", "../t"}, {"g", "s", "t\n"}} {
		if n, err := pendingName(c[0], c[1], c[2]); err == nil {
			t.Errorf("%q gave %q", c, n)
		}
	}
	for name, want := range map[string]bool{
		"s.t2.recover": true, "s.t2.advisor": true, "s.t.recover": false, "s.t.advisor": false,
		"s2.t2.recover": false, ".s.t2.recover" + base.TempMark + "1": false,
	} {
		if pendingOther(name, "s", "t") != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

func TestPendingParse(t *testing.T) {
	for _, good := range []string{"12 1000\n", "12 1000", "12 1000 more\nline\n"} {
		if pid, epoch, ok := pendingParse([]byte(good)); !ok || pid != 12 || epoch != 1000 {
			t.Errorf("%q: %d %d %v", good, pid, epoch, ok)
		}
	}
	for _, bad := range []string{"", "\n", "12", "0 1000", "012 1000", "x 1000", "-12 1000", "12 soon", "\n12 1000"} {
		if _, _, ok := pendingParse([]byte(bad)); ok {
			t.Errorf("%q was read", bad)
		}
	}
}

func TestPendingLive(t *testing.T) {
	at := func(s int64) time.Time { return time.Unix(s, 0) }
	for _, c := range []struct {
		label   string
		now     int64
		alive   bool
		started time.Time
		want    bool
	}{
		{"just marked", 1000, true, at(990), true},
		{"304 seconds old", 1304, true, at(990), true},
		{"305 seconds old", 1305, true, at(990), false},
		{"dead", 1000, false, at(990), false},
		{"started in the marker's second", 1000, true, at(1000), true},
		{"one second of slack", 1001, true, at(1001), true},
		{"a later process with its pid", 1002, true, at(1002), false},
		{"start not known", 1000, true, time.Time{}, true},
	} {
		if got := pendingLive(1000, at(c.now), c.alive, c.started); got != c.want {
			t.Errorf("%s: %v", c.label, got)
		}
	}
}
