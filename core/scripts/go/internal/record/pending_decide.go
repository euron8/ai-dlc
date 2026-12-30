package record

import (
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// pendingLife is how long a marker counts, in seconds: a little longer than the longest wait of a hook.
const pendingLife = 305

// PendingHold is one tool call being held by a gate. File is its marker, or "" when none could be written.
type PendingHold struct {
	Gate, Session, ToolUse string
	File                   string
	guard                  *pendingGuard // set by PendingMark: the one removal of File
}

var pendingWord = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// pendingName is the marker's file name.
func pendingName(gate, session, toolUse string) (string, error) {
	for _, s := range []string{gate, session, toolUse} {
		if !pendingWord.MatchString(s) {
			return "", fmt.Errorf("gate marker: %q is not letters, digits, _ and -", s)
		}
	}
	return session + "." + toolUse + "." + gate, nil
}

// pendingOther says whether a marker's name is of the same session and another tool call. Two gates that hold
// one call share its id, so neither is an overlap to the other.
func pendingOther(name, session, toolUse string) bool {
	rest, ok := strings.CutPrefix(name, session+".")
	if !ok {
		return false
	}
	id, _, _ := strings.Cut(rest, ".")
	return id != toolUse
}

// pendingParse reads "<pid> <epoch>" from the marker's first line.
func pendingParse(data []byte) (pid int, epoch int64, ok bool) {
	line, _, _ := strings.Cut(string(data), "\n")
	f := base.FieldsAwk(line)
	if len(f) < 2 || strings.HasPrefix(f[0], "0") {
		return 0, 0, false
	}
	p, okPid := leaseDigits(f[0])
	epoch, okEpoch := leaseDigits(f[1])
	return int(p), epoch, okPid && okEpoch
}

// pendingLive says whether the process that wrote a marker at epoch still holds its call. started is zero when
// it is not known. A process that started after the marker was written is another one with the same pid; a
// start time is read in whole seconds and may be one off, as base's lock allows for too.
func pendingLive(epoch int64, now time.Time, alive bool, started time.Time) bool {
	if !alive || now.Unix()-epoch >= pendingLife {
		return false
	}
	return started.IsZero() || started.Unix() <= epoch+1
}
