package round

import (
	"strconv"
	"strings"
	"time"
)

// waitChainHead opens the name of a shell's marker: this, then the shell's process id.
const waitChainHead = ".shell-"

// waitChainName is the name of a shell's marker.
func waitChainName(pid int) string { return waitChainHead + strconv.Itoa(pid) }

// waitChainPid is the process a marker's name gives. ok is false for a name waitChainName does not write.
func waitChainPid(name string) (pid int, ok bool) {
	if !waitHasPrefix(name, waitChainHead) || !waitDigits(name[len(waitChainHead):]) {
		return 0, false
	}
	n, err := strconv.Atoi(name[len(waitChainHead):])
	return n, err == nil && n > 0 && waitChainName(n) == name
}

// waitChainStart writes the time a process started as a marker holds it: the day, the month, the day of the
// month with no zero or blank before it, the time and the year, one space between each, in the runner's zone.
// "" is a start that could not be read.
func waitChainStart(started time.Time, zone *time.Location) string {
	if started.IsZero() {
		return ""
	}
	return started.In(zone).Format("Mon Jan 2 15:04:05 2006")
}

// waitChainText is a marker's content, with no newline: the second it was written, then a space and the
// shell's start. With no start it is the second alone, which chains nothing.
func waitChainText(now int64, start string) []byte {
	s := strconv.FormatInt(now, 10)
	if start != "" {
		s += " " + start
	}
	return []byte(s)
}

// waitChainSame says whether a marker was left by the process that started at start: its first field is a
// second, in digits, and all that follows the first space is that start. A marker with one field, and a start
// that could not be read, are the same as nothing.
func waitChainSame(marker []byte, start string) bool {
	stamp, left, _ := strings.Cut(string(marker), " ")
	return start != "" && waitDigits(stamp) && left == start
}

// waitChainKeep is how many seconds a marker is kept once its shell is gone: the wait's length in whole
// minutes, and one minute more.
func waitChainKeep(quantum int64) int64 { return (quantum/60 + 1) * 60 }

// waitChainStale says whether a marker is older than that.
func waitChainStale(now int64, written time.Time, quantum int64) bool {
	return now-written.Unix() > waitChainKeep(quantum)
}
