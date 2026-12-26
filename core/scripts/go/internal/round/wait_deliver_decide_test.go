package round

import (
	"math"
	"testing"
)

func TestWaitDeliverWindow(t *testing.T) {
	for value, want := range map[string]int64{"": 180, "x": 180, "-9": 180, "60": 180, "180": 180, "181": 181, "0600": 600,
		"99999999999999999999": math.MaxInt64} {
		if got := waitDeliverWindow(value); got != want {
			t.Errorf("%q: %d", value, got)
		}
	}
}

func TestWaitJoinStored(t *testing.T) {
	for text, want := range map[string]waitJoinTime{"100": {100, true}, "": {}, "100 ": {}, "-1": {}, "1e3": {}, "٣": {},
		"99999999999999999999": {waitJoinNever, true}} {
		if at, ok := waitJoinStored(text); (waitJoinTime{at, ok}) != want {
			t.Errorf("%q: %d %v", text, at, ok)
		}
	}
}

func TestWaitJoinInstant(t *testing.T) {
	none := waitJoinTime{}
	at := func(n int64) waitJoinTime { return waitJoinTime{n, true} }
	for _, c := range []struct {
		name                string
		stored, since, want waitJoinTime
	}{
		{"neither", none, none, none},
		{"stored alone", at(500), none, at(500)},
		{"given alone", none, at(500), at(500)},
		{"an earlier one is taken", at(500), at(499), at(499)},
		{"a later one is not", at(500), at(501), at(500)},
		{"zero is an instant", at(500), at(0), at(0)},
		{"given: now", none, at(1000), at(1000)},
		{"given: not yet come", none, at(1001), at(1000)},
		{"stored: not yet come", at(1001), none, at(1000)},
		{"stored: past counting", at(waitJoinNever), at(5), at(waitJoinNever)},
	} {
		if got := waitJoinInstant(c.stored, c.since, 1000); got != c.want {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestWaitJoinSince(t *testing.T) {
	at := func(n int64) waitJoinTime { return waitJoinTime{n, true} }
	for _, c := range []struct {
		name        string
		since, want waitJoinTime
		dispatches  []int64
		late        int64
	}{
		{"nothing", waitJoinTime{}, waitJoinTime{}, nil, 0},
		{"no dispatch", at(9), at(9), nil, 0},
		{"the earliest dispatch", waitJoinTime{}, at(5), []int64{7, 5, 6}, 0},
		{"an equal instant", at(5), at(5), []int64{7, 5}, 0},
		{"an earlier instant", at(4), at(4), []int64{7, 5}, 0},
		{"a later instant", at(6), at(6), []int64{7, 5}, 1},
	} {
		if got, late := waitJoinSince(c.since, c.dispatches); got != c.want || late != c.late {
			t.Errorf("%s: %+v %d", c.name, got, late)
		}
	}
}

func TestWaitDeliverOnTime(t *testing.T) {
	for _, c := range []struct {
		size, mtime int64
		want        string
	}{{1, 100, ""}, {1, 101, ""}, {1, 99, waitDeliverUnchanged}, {0, 101, waitDeliverAbsent}} {
		if got := waitDeliverOnTime(c.size, c.mtime, 100); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

func TestWaitDeliverClose(t *testing.T) {
	for _, c := range []struct {
		name          string
		f             waitDeliverClosing
		class, reason string
	}{
		{"sealed", waitDeliverClosing{Marked: true, Seal: waitSealSealed}, WaitClassDelivered, ""},
		{"still", waitDeliverClosing{Marked: true, Seal: waitSealLegacy, Settled: true}, WaitClassDelivered, ""},
		{"not still", waitDeliverClosing{Marked: true, Seal: waitSealLegacy}, WaitClassUnsettled, waitDeliverUnsettled},
		{"no marker", waitDeliverClosing{Seal: waitSealSealed, Settled: true}, WaitClassUnfinished, waitDeliverUnfinished},
		{"header", waitDeliverClosing{Marked: true, Header: "x", Seal: waitSealSealed}, WaitClassUnfinished, waitDeliverHeader},
		{"broken", waitDeliverClosing{Marked: true, Seal: waitSealBroken, Settled: true}, WaitClassUnfinished, waitDeliverSealBroken},
		{"seal not judged", waitDeliverClosing{Marked: true, Settled: true}, WaitClassUnfinished, waitDeliverSealBroken},
		{"sealed, refused", waitDeliverClosing{Marked: true, Seal: waitSealSealed, Refusal: "x"}, WaitClassUnfinished, waitDeliverRefused},
		{"still, refused", waitDeliverClosing{Marked: true, Seal: waitSealLegacy, Refusal: "x", Settled: true}, WaitClassUnfinished, waitDeliverRefused},
	} {
		if class, reason := waitDeliverClose(c.f); class != c.class || reason != c.reason {
			t.Errorf("%s: %s %s", c.name, class, reason)
		}
	}
}

func TestWaitDeliverSettle(t *testing.T) {
	for _, c := range []struct {
		record                  string
		settled, fresh, revised bool
	}{
		{"h 819", true, false, false}, // one second past the window
		{"h 820", false, false, false},
		{"h 2000", false, false, false},
		{"g 1", false, true, true},
		{"", false, true, false},
		{"h", false, true, true},
		{"h x", false, true, true},
		{"h -5", false, true, true},
		{"h 1 2", false, true, true},
		{"h 99999999999999999999", false, false, false},
		{"h 0819", false, false, false},
		{"h 0", true, false, false},
		{"g 0819", false, true, true},
		{"H 1", false, true, true},
	} {
		settled, fresh, revised := waitDeliverSettle(c.record, "h", 1000, 180)
		if settled != c.settled || fresh != c.fresh || revised != c.revised {
			t.Errorf("%q: %v %v %v", c.record, settled, fresh, revised)
		}
	}
	if settled, _, _ := waitDeliverSettle(" 1", "", 1000, 180); settled {
		t.Error("a file with no hash is still")
	}
}

func TestWaitDeliverCount(t *testing.T) {
	for text, want := range map[string]int{"": 0, "0": 0, "3": 3, "007": 7, "-1": 0, "3 ": 0, "9223372036854775806": math.MaxInt - 1,
		"9223372036854775807": math.MaxInt, "9223372036854775808": math.MaxInt, "99999999999999999999": math.MaxInt} {
		if got := waitDeliverCount(text); got != want {
			t.Errorf("%q: %d", text, got)
		}
	}
}
