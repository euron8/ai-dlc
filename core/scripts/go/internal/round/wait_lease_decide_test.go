package round

import (
	"testing"
	"time"

	"ai-dlc/internal/record"
)

func TestWaitLeaseRegNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		pid  int
		ok   bool
	}{
		{".lease-1", 1, true}, {".lease-4711", 4711, true},
		{".lease-", 0, false}, {".lease-0", 0, false}, {".lease-007", 0, false}, {".lease-12x", 0, false},
		{".lease--1", 0, false}, {".lease- 1", 0, false}, {".LEASE-1", 0, false}, {"x.lease-1", 0, false},
		{".lease-99999999999999999999", 0, false},
	} {
		pid, ok := waitLeaseRegPid(tc.name)
		if ok != tc.ok || ok && pid != tc.pid {
			t.Errorf("%q: %d %v", tc.name, pid, ok)
		}
	}
	if got := waitLeaseRegName(4711); got != ".lease-4711" {
		t.Errorf("the name of 4711 is %q", got)
	}
}

func TestWaitLeaseRegContent(t *testing.T) {
	if got := string(waitLeaseRegText(waitLeaseUntil(1000, 10))); got != "1030" {
		t.Errorf("a stamp at 1000 with polls of 10 is %q", got)
	}
	for text, want := range map[string]int64{
		"1030": 1030, "1030\n": 1030, "": 0, "\n": 0, " 1030": 0, "1030 ": 0, "1030 5": 0, "-5": 0, "+5": 0, "1e3": 0,
		"99999999999999999999": 0,
	} {
		if got := waitLeaseRegUntil([]byte(text)); got != want {
			t.Errorf("%q: %d, want %d", text, got, want)
		}
	}
}

func TestWaitLeaseRegLive(t *testing.T) {
	at := time.Unix(1000, 500)
	for _, tc := range []struct {
		what string
		r    waitLeaseReg
		want bool
	}{
		{"running", waitLeaseReg{1030, at, true, at.Add(-time.Hour)}, true},
		{"start not known", waitLeaseReg{1030, at, true, time.Time{}}, true},
		{"started in the second of its first stamp", waitLeaseReg{1030, at, true, time.Unix(1000, 0)}, true},
		{"started after the last stamp", waitLeaseReg{1030, at, true, time.Unix(1001, 0)}, false},
		{"process gone", waitLeaseReg{1030, at, false, time.Time{}}, false},
		{"run out this second", waitLeaseReg{1010, at, true, at.Add(-time.Hour)}, false},
		{"no registration", waitLeaseReg{}, false},
	} {
		if got := waitLeaseRegLive(tc.r, 1010); got != tc.want {
			t.Errorf("%s: %v", tc.what, got)
		}
	}
}

func TestWaitLeaseStampWhat(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, tc := range []struct {
		what    string
		l       record.Lease
		pidless bool
		want    string
	}{
		{"none", record.Lease{}, true, waitLeaseTake},
		{"own", record.Lease{Until: 1030, Pid: 7}, false, waitLeaseTake},
		{"another's", record.Lease{Until: 1030, Pid: 8}, false, waitLeaseAsk},
		{"another's, run out this second", record.Lease{Until: 1000, Pid: 8}, false, waitLeaseTake},
		{"live and names no process", record.Lease{Until: 1030}, true, waitLeaseLeave},
		{"run out and names no process", record.Lease{Until: 999}, true, waitLeaseTake},
		{"live and its process cannot be read", record.Lease{Until: 1030}, false, waitLeaseTake},
	} {
		if got := waitLeaseStampWhat(tc.l, tc.pidless, 7, now); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.what, got, tc.want)
		}
	}
	for text, want := range map[string]bool{"": true, "1030": true, "1030\n": true, "1030 ": true, "1030 7": false, "1030 x": false, "1030  7": false} {
		if got := waitLeasePidless([]byte(text)); got != want {
			t.Errorf("%q names no process: %v", text, got)
		}
	}
}
