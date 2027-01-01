package state

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const (
	sessionSliceDefault = 480 * time.Second
	sessionPollDefault  = 15 * time.Second
	// sessionProbeLimit bounds one run of the project's probe, which runs under the box's one suite lock.
	sessionProbeLimit = 480 * time.Second
	sessionTailLines  = 40
	sessionAdmitTag   = record.SuiteLineTag
	// sessionAdmittedEnv is set on the suite of an admitted run, and on nothing else by this package.
	sessionAdmittedEnv = record.SuiteAdmittedEnv
)

// sessionAdmitArgs is the verb's arguments.
type sessionAdmitArgs struct {
	Ticket, Sprint, Capture string
	Command                 []string
}

// sessionAdmitParse reads them. A flag with no value or an empty one, a sprint that is not a number, a
// ticket that could not name one file and be printed in one word, and no command are all refused.
func sessionAdmitParse(args []string) (a sessionAdmitArgs, why string) {
	for len(args) > 0 && args[0] != "--" {
		var to *string
		switch args[0] {
		case "--ticket":
			to = &a.Ticket
		case "--sprint":
			to = &a.Sprint
		case "--capture":
			to = &a.Capture
		default:
			return a, "unknown argument " + args[0]
		}
		if len(args) < 2 || args[1] == "" || args[1] == "--" {
			return a, args[0] + " needs a value"
		}
		*to = args[1]
		args = args[2:]
	}
	if len(args) < 2 {
		return a, "no suite command after --"
	}
	a.Command = args[1:]
	if a.Sprint != "" && !sessionDigits(a.Sprint) {
		return a, "--sprint takes a number"
	}
	for i := 0; i < len(a.Ticket); i++ {
		if c := a.Ticket[i]; c <= ' ' || c > '~' || c == '/' {
			return a, "bad ticket: it takes letters, digits and marks other than a slash"
		}
	}
	return a, ""
}

func sessionDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// sessionSeconds reads a number of seconds from the environment; "" is the default.
func sessionSeconds(value string, def time.Duration) (time.Duration, bool) {
	if value == "" {
		return def, true
	}
	n, err := strconv.Atoi(value)
	if !sessionDigits(value) || err != nil || n > 86400 {
		return 0, false
	}
	return time.Duration(n) * time.Second, true
}

// sessionRefusals reads a ticket's count. Text that is no number counts none, as before; a number too large
// to hold is past any budget.
func sessionRefusals(text string) int {
	s := strings.TrimRight(text, "\n")
	if !sessionDigits(s) {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return SessionMaxRefusals
	}
	return n
}

// What one look at the box came to, and what the probe answered.
type sessionLook int

const (
	sessionLookBusy     sessionLook = iota // another suite holds the lock
	sessionLookRefused                     // the probe refuses
	sessionLookAdmitted                    // the probe admits, and the lock is held
	sessionLookError                       // the probe answered neither
)

// sessionProbeJudge reads the probe's exit: 0 admits, 3 refuses, anything else is an error of the probe.
func sessionProbeJudge(ran bool, exit int) sessionLook {
	switch {
	case ran && exit == 0:
		return sessionLookAdmitted
	case ran && exit == 3:
		return sessionLookRefused
	}
	return sessionLookError
}

// sessionPause is how long to wait before the next look; stop is true when the slice is over. The wait
// never runs past the slice's end, and never spins.
func sessionPause(now, deadline time.Time, poll time.Duration) (wait time.Duration, stop bool) {
	left := deadline.Sub(now)
	if left <= 0 {
		return 0, true
	}
	if poll < time.Second {
		poll = time.Second
	}
	if poll > left {
		poll = left
	}
	return poll, false
}

// sessionSpent is the ticket's count after a slice that ended without admission: only a refusal of the
// probe spends it, a held lock does not.
func sessionSpent(last sessionLook, n int) int {
	if last == sessionLookRefused {
		return n + 1
	}
	return n
}

// sessionEscalation is the entry the lead appends to the pending escalations, byte for byte in the form its
// readers parse. command is quoted for the shell.
func sessionEscalation(verb, sprint, ticket, probe, command string, now time.Time) string {
	n := strconv.Itoa(SessionMaxRefusals)
	return "## [SUITE-ADMISSION] [S" + sprint + "] [" + ticket + "] - " + now.UTC().Format("2006-01-02T15:04Z") + "\n" +
		"**Status:** HARD_BLOCK\n**Blocker type:** missing requirement\n" +
		"**Context:** Running the suite through " + sessionProgram + verb + "; the consumer-declared admission probe refused " + n + " consecutive slices.\n" +
		"**Evidence observed:** probe `" + base.ShownName(probe) + "` refused " + n + " slices for ticket " + ticket + "; command: " + command + "\n" +
		"**Assertion (beyond evidence):** none -- assertion equals evidence.\n" +
		"**Decision/Question:** Wait longer, free capacity, or run the suite without admission? (premise: the probe refusals above; cite this entry by " + sessionPending + ":<line> when asking)\n" +
		"**Options:** free capacity then re-invoke (Recommended); wait; run without admission.\n" +
		"**Impact if skipped:** the suite run, and the story that needs it, does not happen.\n"
}

// sessionPending is where the lead keeps open escalations.
const sessionPending = "docs/" + "escalations/pending.md"

var sessionCountsRE = regexp.MustCompile(`[0-9]+ (passed|failed)|[0-9]+ tests? `)

// sessionCaptureText is the summary of one suite run that is committed as evidence: the command as a shell
// can run it again, the commit it ran at, the runner's own counts line, the last lines of the log, and
// where the whole log is.
func sessionCaptureText(command, head string, dirty bool, exit int, log []byte, logPath string) string {
	lines := bytes.Split(log, []byte("\n"))
	if len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	counts := fmt.Sprintf("exit=%d lines=%d", exit, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		if sessionCountsRE.Match(lines[i]) {
			counts = string(lines[i])
			break
		}
	}
	tail := lines
	if len(tail) > sessionTailLines {
		tail = tail[len(tail)-sessionTailLines:]
	}
	if dirty {
		head += " (+dirty)"
	}
	var b strings.Builder
	b.WriteString("$ " + command + "\nhead: " + head + "\n" + counts + "\n")
	for _, l := range tail {
		b.Write(l)
		b.WriteByte('\n')
	}
	b.WriteString("full log: " + logPath + "\n")
	return b.String()
}
