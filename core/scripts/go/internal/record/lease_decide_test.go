package record

import (
	"testing"
	"time"
)

func TestLeaseParse(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, c := range []struct {
		text string
		want Lease
		live bool
	}{
		{"1001 42", Lease{1001, 42}, true},
		{"1001 42\n", Lease{1001, 42}, true},
		{"1001", Lease{1001, 0}, true}, // written before leases named a pid
		{"1000 42", Lease{1000, 42}, false},
		{"999 42", Lease{999, 42}, false},
		{"", Lease{}, false},
		{"\n", Lease{}, false},
		{" 1001 42", Lease{}, false},
		{"soon 42", Lease{0, 42}, false},
		{"-1001 42", Lease{0, 42}, false},
		{"1001x 42", Lease{0, 42}, false},
		{"1001\n42", Lease{}, false},
		{"99999999999999999999 42", Lease{0, 42}, false},
		{"1001 42 7", Lease{1001, 0}, true},
	} {
		got := leaseParse([]byte(c.text))
		if got != c.want || got.Live(now) != c.live {
			t.Errorf("%q: %+v, live %v", c.text, got, got.Live(now))
		}
	}
	for _, bad := range []Lease{{}, {1, 0}, {0, 1}, {-1, 1}} {
		if _, err := leaseText(bad); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
	if leaseOwned(Lease{1, 0}, 0) || leaseOwned(Lease{1, 2}, 3) || !leaseOwned(Lease{1, 2}, 2) {
		t.Error("only the process the lease names owns it")
	}
}
