package hooks

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The advisor half of the recover gate: once the two reads are done the lead owes an advisor call after its
// read of the digest, before its first dispatch, write or gate command.

// lifeGateMaxDenies is how many messages of one recovery are refused before the stage stands down.
const lifeGateMaxDenies = 3

// lifeOwed is what the state file of the stage says.
type lifeOwed struct {
	Session string // whose recovery it was
	Denies  int    // messages refused so far
	Message string // the last one
	Expired int    // waits that ended with no transcript line
}

func lifeOwedRender(o lifeOwed) []byte {
	return []byte(fmt.Sprintf("session_id=%s\ndenies=%d\ndenied_msg=%s\nexpired=%d\n", lifeOneLine(o.Session), o.Denies, lifeOneLine(o.Message), o.Expired))
}

// lifeOwedParse reads the file. The first line of a key counts; a count that is none is 0.
func lifeOwedParse(data []byte) (o lifeOwed) {
	seen := map[string]bool{}
	for _, l := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(l, "=")
		if !ok || seen[key] {
			continue
		}
		seen[key] = true
		switch key {
		case "session_id":
			o.Session = value
		case "denies":
			o.Denies, _ = lifeCount(value)
		case "denied_msg":
			o.Message = value
		case "expired":
			o.Expired, _ = lifeCount(value)
		}
	}
	return o
}

// lifeGateScan is what the lead's transcript says for the stage.
type lifeGateScan struct {
	Advisor record.AdvisorState
	Digest  int    // line of the digest read that the advisor call must follow; 0 while the digest is not covered
	Tried   int    // line of the last digest read asked for since the compaction
	Next    int    // the first digest line no executed read delivered
	Total   int    // the digest's lines
	Path    string // the digest as the last read named it
	Seen    bool   // the judged call's own line is there
	Message string // the id of the message it is in, "" for none
}

// lifeGateScanOf reads the transcript for the call toolUse. A digest read counts by its result: a refused one
// delivered nothing.
func lifeGateScanOf(lines []record.TranscriptLine, toolUse string) lifeGateScan {
	s := lifeGateScan{Next: 1}
	asked := map[string]int{}
	var got []lifeSpan
	for _, l := range lines {
		s.Advisor = record.AdvisorStep(s.Advisor, l)
		if l.Type == "system" && l.Subtype == "compact_boundary" {
			s.Digest, s.Tried, s.Next, s.Total, s.Path = 0, 0, 1, 0, ""
			asked, got = map[string]int{}, nil
			continue
		}
		for _, b := range record.AdvisorBlocks(l) {
			if b.Type == "tool_use" && toolUse != "" && b.ID == toolUse {
				s.Seen, s.Message = true, lifeNoSpace(l.MessageID())
			}
			if b.Type == "tool_use" && b.Name == "Read" {
				path := lifeGateReadOf("Read", b.Fields["input"]).Path
				if !lifeIsDigest(path) {
					continue
				}
				s.Tried, s.Path = l.N, lifeOneLine(strings.TrimSuffix(path, "\n"))
				if s.Digest > 0 {
					s.Digest = l.N
				}
				if b.ID != "" {
					asked[b.ID] = l.N
				}
			}
			at := asked[b.ToolUseID]
			if b.Type != "tool_result" || at == 0 || b.IsError {
				continue
			}
			var result map[string]json.RawMessage
			if json.Unmarshal(l.Fields["toolUseResult"], &result) != nil {
				continue
			}
			part, ok := lifeFilePartOf(result["file"])
			if !ok || !lifeIsDigest(part.Path) {
				continue
			}
			got = append(got, lifeSpan{part.Start, part.Start + part.Lines - 1})
			s.Next, s.Total = lifeOpenLine(got, 1), part.Total
			if s.Digest == 0 && s.Next >= s.Total {
				s.Digest = at
			}
		}
	}
	return s
}

// A line end after the name is no part of it.
func lifeIsDigest(path string) bool {
	return strings.HasSuffix("/"+strings.TrimSuffix(path, "\n"), "/skills/ai-dlc/"+lifeDigestName)
}

func lifeNoSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x80 && base.IsSpaceC(byte(r)) {
			return -1
		}
		return r
	}, s)
}

// lifeGateDuty is what the lead owes by a scan.
type lifeGateDuty int

const (
	lifeDutyNone    lifeGateDuty = iota // nothing now: no digest read since the compaction, or the advisor is unavailable
	lifeDutyNoTool                      // the lead holds no advisor, so nothing is owed in this recovery
	lifeDutyDone                        // the advisor was called after the digest
	lifeDutyDigest                      // the rest of the digest, and then the advisor call
	lifeDutyAdvisor                     // the advisor call
)

func (d lifeGateDuty) owed() bool { return d == lifeDutyDigest || d == lifeDutyAdvisor }
func (d lifeGateDuty) over() bool { return d == lifeDutyDone || d == lifeDutyNoTool }

// duty: a lead that was granted the built-in advisor must call that one; one without it must consult.
func (s lifeGateScan) duty() lifeGateDuty {
	granted := s.Advisor.Grant == record.AdvisorGrantOn
	called := s.Advisor.Consult
	if granted {
		called = s.Advisor.Attempt
	}
	switch {
	case !granted && !s.Advisor.Held():
		return lifeDutyNoTool
	case s.Tried == 0:
		return lifeDutyNone
	case s.Digest > 0 && called > s.Digest:
		return lifeDutyDone
	case granted && s.Advisor.Result == record.AdvisorResultUnavailable:
		return lifeDutyNone
	case s.Digest == 0:
		return lifeDutyDigest
	}
	return lifeDutyAdvisor
}

// lifeGateMove is what a judged call does to the state file and to the call.
type lifeGateMove struct {
	Owed   lifeOwed // to write; unchanged when neither Drop nor Write is set
	Write  bool
	Drop   bool // the stage is over for this recovery
	Deny   bool
	Second bool // the second wait that ended with no line
}

// lifeGateAfter decides on the state as it is once the call can be judged, or once the wait for its line ended.
// Every call of one message counts as one refusal; a message with no id counts each time.
func lifeGateAfter(o lifeOwed, seen bool, message string) lifeGateMove {
	switch {
	case !seen:
		o.Expired++
		return lifeGateMove{Owed: o, Write: o.Expired < 2, Drop: o.Expired >= 2, Second: o.Expired >= 2}
	case message != "" && message == o.Message:
		return lifeGateMove{Owed: o, Deny: true}
	case o.Denies >= lifeGateMaxDenies:
		return lifeGateMove{Owed: o, Drop: true}
	}
	o.Denies++
	if message != "" {
		o.Message = message
	}
	return lifeGateMove{Owed: o, Write: true, Deny: true}
}

// The wait for the call's own transcript line. The harness either writes the lines of a message while its other
// calls are still being held, which another held call shows, or only after every hook returned, when waiting on
// sees nothing.

const (
	lifeGateNet   = 300 * time.Second
	lifeGateAlone = 15 * time.Second
	lifeGateRoom  = 15 * time.Second // left before the row's deadline to read the transcript once more and answer
)

// lifeGateWait is the wait so far.
type lifeGateWait struct {
	Start   time.Time
	Net     time.Duration // the longest wait, with another call held
	Overlap bool          // another gate call of the session was held at some look
	Looks   int
}

// lifeGateWaitFrom starts a wait. net is the environment's bound in whole seconds; it only shortens.
func lifeGateWaitFrom(now, deadline time.Time, net string) lifeGateWait {
	s := lifeGateWait{Start: now, Net: lifeGateNet}
	if n, ok := lifeCount(net); ok {
		s.Net = min(s.Net, time.Duration(n)*time.Second)
	}
	if !deadline.IsZero() {
		s.Net = min(s.Net, max(0, deadline.Sub(now)-lifeGateRoom))
	}
	return s
}

// next is how long to sleep before the next look. ended says that the wait is over, after bound.
func (s lifeGateWait) next(overlap bool, now time.Time) (to lifeGateWait, sleep, bound time.Duration, ended bool) {
	s.Overlap = s.Overlap || overlap
	bound = s.Net
	if !s.Overlap {
		bound = min(bound, lifeGateAlone)
	}
	left := bound - now.Sub(s.Start)
	if left <= 0 {
		return s, 0, bound, true
	}
	sleep = time.Second
	if s.Looks < 8 {
		sleep = 250 * time.Millisecond
	}
	s.Looks++
	return s, min(sleep, left), bound, false
}

// Which calls are held.

func lifeGateHolds(tool string, command string) bool {
	switch tool {
	case "Agent", "Task", "TaskCreate", "Write", "Edit", "MultiEdit", "NotebookEdit":
		return true
	case "Bash":
		return lifeGateCommand(command)
	}
	return false
}

// lifeGateSpend bounds the bytes read of one command line, texts inside it included.
const lifeGateSpend = 1 << 16

// lifeGateCommand says whether a command line runs the gate's arms or its close, or changes the snapshot. It
// reads the line as a shell does, with the texts a shell or another program is given to run, and again as plain
// text cut at the separators, so that nothing the plain reading finds is missed.
func lifeGateCommand(command string) bool {
	command = string(lifeNoNul([]byte(command)))
	left := 8*len(command) + lifeGateSpend
	return lifeGateText(command, 0, &left)
}

func lifeGateText(text string, level int, left *int) bool {
	if *left -= len(text); *left < 0 || level > 8 {
		return lifeGateMentions(text)
	}
	if lifeGatePlain(text) {
		return true
	}
	cmd, segs, unread := shcmdRead(text)
	if unread && lifeGateMentions(text) {
		return true
	}
	again := func(t string) bool { return lifeGateText(t, level+1, left) }
	for i, s := range segs {
		if lifeGateRuns(s) {
			return true
		}
		shell := len(s.Words) == 0 && shcmdCommitShell(s) || frameShellShells[s.Prog()]
		for _, r := range s.Redirs {
			if shell && r.Op == "<<<" && again(r.Target.Text) {
				return true
			}
		}
		if shell && i > 0 && (segs[i-1].After == "|" || segs[i-1].After == "|&") && len(segs[i-1].Words) > 1 {
			printed := segs[i-1].Words[1:]
			if again(lifeJoinWords(printed)) || slices.ContainsFunc(printed, func(w FrameShellWord) bool { return w.Quoted && again(w.Text) }) {
				return true
			}
		}
		if slices.ContainsFunc(lifeGateGiven(s), again) {
			return true
		}
	}
	return slices.ContainsFunc(cmd.Heredocs, again)
}

// lifeGateGiven is the command lines a program is given to run as its arguments.
func lifeGateGiven(s FrameShellSeg) (texts []string) {
	prog := s.Prog()
	switch prog {
	case "find":
		for k, w := range s.Words {
			if w.Text == "-exec" || w.Text == "-execdir" || w.Text == "-ok" || w.Text == "-okdir" {
				texts = append(texts, lifeJoinWords(s.Words[k+1:]))
			}
		}
	case "eval", "trap", "watch", "ssh", "xargs", "parallel":
		k := 1
		for k < len(s.Words) && strings.HasPrefix(s.Words[k].Text, "-") {
			// An option's value is told from the command by what it looks like: a number or a placeholder.
			if k++; k < len(s.Words) && strings.Trim(s.Words[k].Text, "0123456789.{}") == "" {
				k++
			}
		}
		if prog == "ssh" {
			k++ // the host
		}
		if k < len(s.Words) {
			texts = append(texts, lifeJoinWords(s.Words[k:]))
		}
	}
	return texts
}

func lifeJoinWords(words []FrameShellWord) string {
	var list []string
	for _, w := range words {
		list = append(list, w.Text)
	}
	return strings.Join(list, " ")
}

// lifeGateRuns says whether one simple command is held. Asking for the snapshot verb's help is not.
func lifeGateRuns(s FrameShellSeg) bool {
	for _, verb := range []string{shcmdGateArms, shcmdGateClose} {
		if _, ok := shcmdVerb(s, verb); ok {
			return true
		}
	}
	if args, ok := shcmdOld(s, shcmdOldGateRun); ok {
		return shcmdHas(args, "arms") || shcmdHas(args, "close")
	}
	args, ok := shcmdOld(s, shcmdOldSnapUpdate)
	if !ok {
		args, ok = shcmdVerb(s, record.SnapshotUpdateVerb)
	}
	return ok && (len(args) == 0 || args[0].Text != "-h" && args[0].Text != "--help")
}

// lifeGatePlain reads the text with its quotes taken out, cut at every separator and line end.
func lifeGatePlain(text string) bool {
	text = strings.NewReplacer("'", "", `"`, "").Replace(text)
	for _, piece := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(";&|\n", r) }) {
		var words []FrameShellWord
		for _, w := range base.FieldsAwk(piece) {
			if len(words) == 0 && lifeGateBefore(w) {
				continue
			}
			words = append(words, FrameShellWord{Text: w})
		}
		if lifeGateRuns(FrameShellSeg{Words: words}) {
			return true
		}
	}
	return false
}

// lifeGateBefore says whether a word can stand in front of a program: a shell, an option, an assignment. A letter that is
// none in the C locale opens an assignment too.
func lifeGateBefore(w string) bool {
	switch w {
	case "bash", "sh", "env", "exec", "command", "time", "nohup":
		return true
	}
	return w[0] == '-' || (base.IsAlphaC(w[0]) || w[0] == '_' || w[0] >= 0x80) && strings.Contains(w, "=")
}

// lifeGateMentions says whether a text that was not read as commands names one that is held.
func lifeGateMentions(text string) bool {
	if strings.Contains(text, shcmdOldGateRun) || strings.Contains(text, shcmdOldSnapUpdate) {
		return true
	}
	verbs := []string{base.FieldsBlank(shcmdGateArms)[0], base.FieldsBlank(record.SnapshotUpdateVerb)[0]}
	return strings.Contains(text, shcmdEntry) && slices.ContainsFunc(verbs, func(v string) bool { return strings.Contains(text, v) })
}

// The texts of the advisor half.

func lifeGateRefusal(tool string, n int) string {
	return "so this " + lifeOneLine(tool) + " call -- a dispatch or a write -- is refused (message " + strconv.Itoa(n) + " of " +
		strconv.Itoa(lifeGateMaxDenies) + "; every call of a refused message is refused, and the message counts once). "
}

var lifeGateNoAdvisorText = "If you hold no advisor tool, say so in one line (RECOVERY-SKIP: advisor -- <why>) and retry: after " +
	strconv.Itoa(lifeGateMaxDenies) + " refused messages this stage stands down."

func lifeGateAdvisorText(s lifeGateScan, tool string, n int) string {
	ask := "You have no built-in advisor grant but hold " + record.AdvisorConsultTool + ": call " + record.AdvisorConsultTool +
		" in a message of its own, read its answer, then retry the same call. Any consult clears this, including one that errors. "
	if s.Advisor.Grant == record.AdvisorGrantOn {
		ask = "Call the advisor in a message of its own, read its answer, then retry the same call. Any advisor attempt clears " +
			"this, including one that errors; if the advisor answers 'unavailable' this gate stands down. You hold the built-in " +
			"advisor tool, so call it; a call to " + record.AdvisorConsultTool + " does not clear this. "
	}
	return "AI/DLC post-compact recovery: SKILL.md Rule 32 touchpoint R is owed. You read " + lifeDigestName + " after this " +
		"compaction and have made no advisor call since, " + lifeGateRefusal(tool, n) + ask + lifeGateNoAdvisorText +
		" Arming a wait-beat (Bash) is not refused and belongs before the advisor call."
}

// lifeGateDigestText names the next digest chunk. sizes are the digest's lines on disk; where it is shorter
// than the transcript says, the transcript's own count bounds the chunk.
func lifeGateDigestText(s lifeGateScan, sizes []int, tool string, n int) string {
	limit := max(1, min(s.Total-s.Next+1, lifeReadLines))
	if s.Next <= len(sizes) {
		_, limit = lifeChunkOf(sizes, s.Next, lifeSpan{})
	}
	covered := "cover none of it"
	if s.Next > 1 {
		covered = fmt.Sprintf("cover lines 1-%d of %d", s.Next-1, s.Total)
	}
	return "AI/DLC post-compact recovery: SKILL.md Rule 32 touchpoint R is owed and " + lifeDigestName + " is not yet read: the " +
		"executed Reads of it since this compaction " + covered + " (a denied Read loads nothing), " + lifeGateRefusal(tool, n) +
		fmt.Sprintf("Next: `Read %s offset=%d limit=%d`", s.Path, s.Next, limit) + ", then the following chunks to the end, then " +
		"the advisor in a message of its own; an advisor call before the digest is covered does not clear this. " + lifeGateNoAdvisorText
}

// lifeGateExpiredText is the line for a wait that ended with no transcript line. seconds is the bound it ended at.
func lifeGateExpiredText(seconds int, overlap, second bool, transcript string) string {
	s := FrameHoldSentence(seconds, overlap) + " (" + lifeOneLine(transcript) + ")"
	if second {
		return s + " for the second time in this recovery, so touchpoint R stands down for the rest of it"
	}
	return s + "; its message may still hold the advisor attempt, so touchpoint R is not enforced on this call"
}
