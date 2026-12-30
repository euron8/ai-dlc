package state

import (
	"fmt"
	"slices"
	"strconv"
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
	// A damaged entry can hold, as an entry of its own, a copy of a later heading over another body.
	var first []record.DecHistLine
	damaged, later, differ := false, false, false
	for _, e := range entries {
		if e.Heading != heading {
			damaged = damaged || e.Malformed
			continue
		}
		n++
		if n == 1 {
			first = e.Lines
		} else {
			later = later || damaged
			differ = differ || !slices.EqualFunc(first, e.Lines, func(a, b record.DecHistLine) bool { return a.Text == b.Text })
		}
		damaged = damaged || e.Malformed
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
	case bad, later && differ:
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

// deployMergeParse reads the one line DeployRecordMerge writes: the pull request, its head and the squash commit.
func deployMergeParse(text string) (m deployMerge, ok bool) {
	lines := retroLines(text)
	if len(lines) != 1 {
		return m, false
	}
	f := base.FieldsBlank(lines[0])
	if len(f) != 3 || !retroDigits(f[0]) || !retroHex40Re.MatchString(f[1]) || !retroHex40Re.MatchString(f[2]) {
		return m, false
	}
	return deployMerge{f[0], f[1], f[2]}, true
}

// deployView is one status view that is there.
type deployView struct {
	name string
	file record.SprintFile
}

// deployNextPlan is what is still to be done before the snapshot can name the next sprint.
type deployNextPlan struct {
	already     bool // the snapshot and every view hold the next sprint: nothing is to be done
	close, roll bool
	noAnchors   bool // the anchors file is not there
	anchor      bool // the sprint has no entry in it
	merge       deployMerge
}

func deployNextSprint(n string) string { return strconv.Itoa(retroAtoi(n) + 1) }

// deployNextDecide reads off the snapshot's sprint and the views where the route of sprint n to the next one stands. why is a
// state that no stop of the route leaves.
func deployNextDecide(n, sprint string, views []deployView) (p deployNextPlan, why string) {
	at, next := retroAtoi(n), deployNextSprint(n)
	if sprint != n && sprint != next {
		return p, fmt.Sprintf("the snapshot's sprint_id is %q, neither %s nor %s", sprint, n, next)
	}
	if len(views) == 0 {
		return p, "no status view is there"
	}
	ahead := 0
	for _, v := range views {
		switch {
		case !v.file.HasSprint:
			return p, fmt.Sprintf("the %s view carries no sprint", v.name)
		case v.file.Sprint == at+1:
			ahead++
		case v.file.Sprint == at:
		default:
			return p, fmt.Sprintf("the %s view holds sprint %d, neither %s nor %s", v.name, v.file.Sprint, n, next)
		}
	}
	if sprint == next {
		if ahead < len(views) {
			return p, fmt.Sprintf("the snapshot's sprint_id is %s and a status view still holds sprint %s", next, n)
		}
		return deployNextPlan{already: true}, ""
	}
	// The close runs over a closed sprint too: it refuses a criterion deferred since, and it takes the place of the evidence of
	// an earlier route. Once a view holds the next sprint, the closed one is frozen and is not closed again.
	return deployNextPlan{close: ahead == 0, roll: ahead < len(views)}, ""
}

// deployPhased is the close reason of a sprint that shipped as one phase of a plan.
const deployPhased = "phased"

// deployAnchor is a sprint's entry in the anchors file.
type deployAnchor struct {
	found       bool
	reason, sha string
}

func (a deployAnchor) phased() bool { return a.found && a.reason == deployPhased }

// says is the entry in words.
func (a deployAnchor) says() string {
	switch {
	case !a.found:
		return "no entry"
	case a.reason == "":
		return "an entry with no close_reason"
	}
	return fmt.Sprintf("an entry with close_reason %q", a.reason)
}

// deployAnchorOf finds a sprint's newest entry, by its number.
func deployAnchorOf(entries []record.CloseAnchorsEntry, n string) (a deployAnchor) {
	for _, e := range entries {
		v := e.Get("sprint")
		if v == n || retroDigits(v) && strings.TrimLeft(v, "0") == strings.TrimLeft(n, "0") {
			a = deployAnchor{true, e.Get("close_reason"), e.Get("sha")}
		}
	}
	return a
}

// deploySameCommit says whether an entry's commit name, which can be a short one, names that commit.
func deploySameCommit(sha, full string) bool {
	sha = base.LowerASCII(sha)
	return sha != "" && (strings.HasPrefix(full, sha) || strings.HasPrefix(sha, full))
}

// deployEvidence is the closure evidence of a sprint that is routed to the next one. It does not name the release: a rerun on
// another one has to give the same text, or the roll refuses a freeze that an earlier run wrote.
func deployEvidence(m deployMerge, next string) string {
	return fmt.Sprintf("PR #%s, squash %s; routed to sprint %s", m.PR, m.Squash, next)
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
