package round

import (
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/record"
)

// waitLeasePolls is how many polls a lease lasts past the stamp that wrote it. A wait that was killed leaves its
// lease to run out by itself, that long after its last stamp.
const waitLeasePolls = 3

// waitLeaseRegHead opens the name of a wait's registration: this, then the wait's process id.
const waitLeaseRegHead = ".lease-"

// waitLeaseUntil is the second a lease stamped now runs out.
func waitLeaseUntil(now, poll int64) int64 { return now + waitLeasePolls*poll }

// waitLeaseRegName is the name of a process's registration.
func waitLeaseRegName(pid int) string { return waitLeaseRegHead + strconv.Itoa(pid) }

// waitLeaseRegPid is the process a registration's name gives. ok is false for a name that is not written as
// waitLeaseRegName writes it.
func waitLeaseRegPid(name string) (pid int, ok bool) {
	if !waitHasPrefix(name, waitLeaseRegHead) || !waitDigits(name[len(waitLeaseRegHead):]) {
		return 0, false
	}
	n, err := strconv.Atoi(name[len(waitLeaseRegHead):])
	return n, err == nil && n > 0 && waitLeaseRegName(n) == name
}

// waitLeaseRegText is a registration's content: the second the lease runs out, in digits, with no newline.
func waitLeaseRegText(until int64) []byte { return []byte(strconv.FormatInt(until, 10)) }

// waitLeaseRegUntil reads a registration: digits alone, newlines at its end aside. 0 is "names no second".
func waitLeaseRegUntil(data []byte) int64 {
	s := strings.TrimRight(string(data), "\n")
	if !waitDigits(s) {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// waitLeasePidless says whether a lease file's bytes hold nothing after their first field: a lease that names
// no process, as opposed to one whose process cannot be read.
func waitLeasePidless(data []byte) bool {
	_, rest, _ := strings.Cut(strings.TrimRight(string(data), "\n"), " ")
	return rest == ""
}

// waitLeaseReg is what is known of a registration.
type waitLeaseReg struct {
	Until   int64     // the second it runs out; 0 when there is none
	Written time.Time // when it was last written
	Alive   bool      // its process exists
	Started time.Time // when that process started; the zero time when that cannot be read
}

// waitLeaseRegLive says whether a wait stands behind a registration: it has not run out, its process exists,
// and that process is not one that started after the registration was last written, which can only be a later
// process given the same id. Whole seconds are compared: a start is known to no finer unit.
func waitLeaseRegLive(r waitLeaseReg, now int64) bool {
	if r.Until <= now || !r.Alive {
		return false
	}
	return r.Started.IsZero() || r.Started.Unix() <= r.Written.Unix()
}

// The three things a stamp does with the lease it finds.
const (
	waitLeaseTake  = "take"  // write it: none, no lease's text, run out, or this process's own
	waitLeaseLeave = "leave" // it is live and names no process: only the wait that wrote it can say it is over
	waitLeaseAsk   = "ask"   // it is live and names another process: take it only when no wait stands behind that one
)

// waitLeaseStampWhat decides that. pidless is waitLeasePidless of the bytes l was read from.
func waitLeaseStampWhat(l record.Lease, pidless bool, self int, now time.Time) string {
	switch {
	case !l.Live(now) || l.Pid == self:
		return waitLeaseTake
	case l.Pid > 0:
		return waitLeaseAsk
	case pidless:
		return waitLeaseLeave
	}
	return waitLeaseTake
}
