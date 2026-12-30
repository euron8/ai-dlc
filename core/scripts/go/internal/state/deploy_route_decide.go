package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The decisions of a deploy's route: which message of the operator answers a checkpoint, and which entry of the
// escalation files asks about it.

// deployReplyState is what an operator message is worth as an answer.
type deployReplyState int

const (
	deployReplyOwn       deployReplyState = iota // words of the operator's own
	deployReplyAbsent                            // no message has that heading
	deployReplyMalformed                         // its text may be cut
	deployReplyQuotes                            // it only repeats an earlier entry
)

// deployReplyRead finds the messages with a heading and judges them together. lines is what the operator wrote,
// quoted lines left out.
func deployReplyRead(entries []record.DecHistEntry, heading string) (lines []string, state deployReplyState) {
	n, bad, own := 0, false, false
	for _, e := range entries {
		if e.Heading != heading {
			continue
		}
		n++
		bad = bad || e.Malformed
		for _, l := range e.Lines {
			bad = bad || strings.IndexByte(l.Text, 0) >= 0
			if l.Quoted {
				continue
			}
			lines = append(lines, l.Text)
			own = own || strings.TrimFunc(l.Text, base.IsSpaceEither) != ""
		}
	}
	switch {
	case n == 0:
		return nil, deployReplyAbsent
	case bad:
		return nil, deployReplyMalformed
	case !own:
		return nil, deployReplyQuotes
	}
	return lines, deployReplyOwn
}

// deployReplyRefusal is why a message in that state releases nothing.
func deployReplyRefusal(state deployReplyState, heading string) string {
	switch state {
	case deployReplyAbsent:
		return record.HistoryRequestsName + " holds no message headed: " + heading
	case deployReplyMalformed:
		return "the entry of that message is malformed, so its text may be cut: " + heading + "; ask the operator to send the reply again and name that message"
	case deployReplyQuotes:
		return "that message only quotes an earlier entry and holds no words of the operator's own, so it answers nothing: " + heading
	}
	return ""
}

var (
	deployStampRe  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?Z$`)
	deployMinuteRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}Z$`)
)

// deployAskedAt is a filing time to the second. One written to the minute counts as the end of that minute, so
// that a message of the same minute is not taken for an answer. ok is false for a text that is no such time.
func deployAskedAt(s string) (string, bool) {
	switch {
	case deployStampRe.MatchString(s):
		return s[:19], true
	case deployMinuteRe.MatchString(s):
		return s[:16] + ":59", true
	}
	return "", false
}

// deployAnswersLater: a message's heading opens with its time, and that time is later than asked, a time
// deployAskedAt gave. A heading that opens with anything else is no later message.
func deployAnswersLater(heading, asked string) bool {
	at, _, _ := strings.Cut(heading, " ")
	return asked != "" && deployStampRe.MatchString(at) && at[:19] > asked
}

// deployLateLines are the lines a released decision's check adds below its answer about operator messages that
// came late.
func deployLateLines(printed string) string {
	_, more, ok := strings.Cut(printed, "\n")
	if ok && strings.HasPrefix(more, "LATE-OPERATOR-RECORD ") {
		return more
	}
	return ""
}

// deployRouting is what the escalation files hold, read once.
type deployRouting struct {
	entries []record.DecEntry // as a timed decision reads them
	parts   []record.DecEntry // as deployParts divides them
	raw     map[string][]byte
}

// deployParts divides an escalation file at its "## " lines alone. What stands above the first is a part too,
// and a "### " line is text of its part. Line is one more than in the file.
func deployParts(file string, data []byte) []record.DecEntry {
	text := strings.ReplaceAll("\n"+string(data), "\n### ", "\n ### ")
	return record.DecEntriesParse(file, []byte("## "+text))
}

var deployWindowRe = regexp.MustCompile(`(?m)^\*\*Veto window:\*\*.*?(DP-[0-9]+-[0-9]+)`)

// deployRouteEntry finds the newest decision that routes a sprint, and the filing time that governs it. The
// decision as an entry and the part of the file that quotes the route must be the same one: a heading inside a
// decision, or a decision under no heading, is an error, never an absent decision.
func deployRouteEntry(r deployRouting, to, n string) (e record.DecEntry, filed []string, found bool, err error) {
	e, found = record.DecEntryRoute(r.entries, to, n)
	part, inPart := record.DecEntryRoute(r.parts, to, n)
	if found {
		filed = append(filed, record.DecEntryFiledAt(e))
	}
	if !inPart {
		return e, filed, found, nil
	}
	id := ""
	for _, m := range deployWindowRe.FindAllStringSubmatch(strings.Join(part.Text, "\n"), -1) {
		id = m[1]
	}
	first := part.Line - 1
	// Without a decision e.ID is empty, and id never is.
	if e.ID != id || e.Reply != part.Reply || e.File != part.File || e.Line < first || e.Line >= first+len(part.Text) {
		return e, filed, found, fmt.Errorf("%s: the text that quotes ROUTE %s S%s is not one entry with the decision %s: each decision, with all its lines, belongs under a ## heading of its own", part.File, to, n, id)
	}
	// The reply names a message by its heading, byte for byte: a blank or a carriage return after it is part of
	// the name written there.
	for _, l := range part.Text {
		if rest, ok := strings.CutPrefix(l, "**Operator reply:**"); ok {
			e.Reply = strings.TrimLeft(rest, " ")
		}
	}
	return e, append(filed, record.DecEntryFiledAt(part)), true, nil
}

var retroRouteRe = regexp.MustCompile(`ROUTE retro S[0-9]`)

// What `retro merge` does about the checkpoint decision that routes a sprint to its retro.
type retroMergeHold int

const (
	retroMergeFree   retroMergeHold = iota // no such decision for this sprint
	retroMergeAsk                          // there is one: whether it is settled has to be asked
	retroMergeNoName                       // one is quoted, and the snapshot does not name this sprint
)

// retroMergeGuard decides from the two files and the snapshot's sprint, "" for none.
func retroMergeGuard(r deployRouting, sprint string) retroMergeHold {
	if sprint == "" {
		for _, data := range r.raw {
			if retroRouteRe.Match(data) {
				return retroMergeNoName
			}
		}
		return retroMergeFree
	}
	if _, _, found, err := deployRouteEntry(r, "retro", sprint); found || err != nil {
		return retroMergeAsk
	}
	return retroMergeFree
}

// retroMergeSays judges a merge by what GitHub says of the pull request afterwards, never by the exit of the
// merge command alone.
func retroMergeSays(state string, mergeExit int) (line string, merged bool) {
	switch {
	case state != "MERGED":
		if state == "" || !retroOneLine(state) {
			state = "state unreadable"
		}
		return "MERGE: HARD_BLOCK failed — " + state, false
	case mergeExit != 0:
		return "MERGE: merged — gh's local cleanup failed; 7a-post lands explicitly", true
	}
	return "MERGE: merged", true
}
