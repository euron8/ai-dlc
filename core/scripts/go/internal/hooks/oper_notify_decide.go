package hooks

import (
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/record"
)

const (
	operNotifyIdle = "idle_prompt"
	operNotifyBell = "\a"
	operNotifyMost = 10 * time.Second // the longest osascript may take
	operNotifyLeft = 5 * time.Second  // kept back from the deadline: a command stopped at its limit may take four seconds more to end
)

// operNotifyText is the message on one line: each control character is a space.
func operNotifyText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7F && r <= 0x9F {
			return ' '
		}
		return r
	}, s)
}

// operNotifySay says whether an idle prompt is announced.
func operNotifySay(waiting, open bool) bool { return !waiting || open }

func operNotifyAnyOpen(entries []record.DecEntry) bool {
	return slices.ContainsFunc(entries, record.DecEntryOpen)
}

// operNotifyLimit is how long osascript may take: operNotifyMost, or what is left to the deadline less
// operNotifyLeft when that is shorter. Zero or less: there is no time to start it.
func operNotifyLimit(now, deadline time.Time) time.Duration {
	return min(operNotifyMost, deadline.Sub(now)-operNotifyLeft)
}

// operNotifyArgv gives the message as an argument of a fixed script. The "--" keeps a message that opens with
// a dash from being read as an option, which could be a script.
func operNotifyArgv(text string) []string {
	return []string{"osascript", "-e", "on run argv", "-e", `display notification (item 1 of argv) with title "Claude Code"`, "-e", "end run", "--", text}
}
