package base

import (
	"testing"
	"time"
)

func TestMtimeLine(t *testing.T) {
	at := time.Date(2020, 3, 4, 5, 6, 7, 999, time.FixedZone("x", 3600))
	if got, want := mtimeLine("1792126782", at, true), "1792126782\t1583294767\t2020-03-04T04:06:07Z"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := mtimeLine("a b", time.Time{}, false), "a b\tMISSING"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if mtimeExit(0) != 0 || mtimeExit(1) != 1 || mtimeExit(300) != 1 {
		t.Error("exit")
	}
}
