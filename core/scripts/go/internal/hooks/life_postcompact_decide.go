package hooks

import (
	"strconv"

	"ai-dlc/internal/base"
)

// What the compaction log says of the recovery: whether its text reached the lead.
const (
	lifePostYes      = "yes"
	lifePostNo       = "no"
	lifePostDegraded = "degraded-persisted" // given, but too long: the harness put a file path in its place
)

// lifePostRecovery reads what the marker says for a session. A marker of another session is not this
// compaction's. One that does not say how long the block was, or whether it arrived whole, credits nothing.
func lifePostRecovery(m lifeMarker, session string) (recovery, size string) {
	if lifeForeign(m, session) {
		return lifePostNo, ""
	}
	if n, err := strconv.Atoi(m.InjectedBytes); err != nil || n <= 0 || !base.IsDigitC(m.InjectedBytes[0]) {
		return lifePostNo, ""
	}
	switch m.Degraded {
	case "no":
		return lifePostYes, m.InjectedBytes
	case "yes":
		return lifePostDegraded, m.InjectedBytes
	}
	return lifePostNo, ""
}

// lifePostText is the line the operator sees.
func lifePostText(trigger, recovery, size, snapshot string) string {
	text := "AI/DLC: compaction (" + lifeOneLine(trigger) + "); "
	switch recovery {
	case lifePostYes:
		return text + "recovery directive injected (" + size + " characters)."
	case lifePostDegraded:
		return text + "recovery directive was " + size + " characters -- Claude Code stubbed it. Read " + snapshot +
			" before continuing (native Read, in consecutive offset/limit chunks of at most 16 KB covering the whole file, never ctx_*)."
	}
	return text + "recovery hook did not fire -- verify state before continuing."
}
