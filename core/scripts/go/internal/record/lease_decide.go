package record

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Lease is the wait lease: a wait that is running says until when it will be back, and which process it is.
type Lease struct {
	Until int64 // the second it runs out; 0 when the file holds none
	Pid   int   // the wait that may remove it; 0 when the file names none
}

// Live says whether a wait is running at a time.
func (l Lease) Live(now time.Time) bool { return l.Until > now.Unix() }

// leaseParse reads "<epoch> <pid>". The first field alone is the lease; a file with no pid is still one.
func leaseParse(data []byte) Lease {
	first, rest, _ := strings.Cut(strings.TrimRight(string(data), "\n"), " ")
	until, _ := leaseDigits(first)
	pid, _ := leaseDigits(rest)
	return Lease{Until: until, Pid: int(pid)}
}

// leaseDigits reads a number written in digits alone: no sign, no space.
func leaseDigits(s string) (int64, bool) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// leaseText is the file's content: no newline at its end.
func leaseText(l Lease) ([]byte, error) {
	if l.Until <= 0 || l.Pid <= 0 {
		return nil, fmt.Errorf("wait lease: until %d and pid %d must both be above 0", l.Until, l.Pid)
	}
	return []byte(fmt.Sprintf("%d %d", l.Until, l.Pid)), nil
}

// leaseOwned says whether the process may remove the lease.
func leaseOwned(l Lease, pid int) bool { return pid > 0 && l.Pid == pid }
