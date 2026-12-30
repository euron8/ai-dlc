package hooks

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// The handoff guard's decisions over plain facts.

// lifeHandoffAsk is the operator's newest words on one line, and when they were given. words reads one line of
// the transcript as the operator's; a line that is no record at all takes nothing away.
func lifeHandoffAsk(recs []lifeRec, words func(lifeRec) string) (text, stamp string) {
	for i := len(recs) - 1; i >= 0; i-- {
		if t := words(recs[i]); t != "" {
			return strings.ReplaceAll(t, "\n", " "), recs[i].Stamp
		}
	}
	return "", ""
}

// lifeBesideResult is the text of a user line that carries a tool's result too, on one line; "" for any other
// line, a teammate's included.
func lifeBesideResult(r lifeRec) string {
	if r.Role != "user" || r.Line.Sidechain {
		return ""
	}
	var texts []string
	result := false
	for _, b := range r.Blocks {
		result = result || b.Type == "tool_result"
		if b.Type == "text" {
			texts = append(texts, lifeStr(b.Fields["text"]))
		}
	}
	if !result {
		return ""
	}
	return strings.ReplaceAll(strings.Join(texts, " "), "\n", " ")
}

// lifeVerbSaid is what the lead's calls of one verb printed, from the second since on. A call says something when it
// ended without an error, its last command is the verb, and beside it stands nothing but a cd: what any other command
// prints is not the verb's answer.
func lifeVerbSaid(recs []lifeRec, verb string, since int64) string {
	calls := map[string]bool{}
	var said []string
	for _, r := range recs {
		if r.Line.Sidechain {
			continue
		}
		for _, b := range r.Blocks {
			switch {
			case b.Type == "tool_use" && r.Role == "assistant" && b.Name == "Bash" && b.ID != "":
				if segs, _ := lifeCommandSegs(lifeStr(lifeObj(b.Fields["input"])["command"]), 0); len(segs) > 0 {
					last := len(segs) - 1
					_, runs := shcmdVerb(segs[last], verb)
					calls[b.ID] = runs && !slices.ContainsFunc(segs[:last], func(s FrameShellSeg) bool { return s.Prog() != "cd" })
				}
			case b.Type == "tool_result" && calls[b.ToolUseID] && !b.IsError:
				if at, ok := lifeStopTime(r.Stamp); ok && at >= since {
					said = append(said, shcmdAdvResultText(b.Fields["content"]))
				}
			}
		}
	}
	return strings.Join(said, "\n")
}

// lifePushedAt is the second a line of the push hook's record was written: 0 for no line, and a time no call reaches
// for one that names none.
func lifePushedAt(line string) int64 {
	f := base.FieldsBlank(line)
	if len(f) == 0 {
		return 0
	}
	at, err := strconv.ParseInt(f[0], 10, 64)
	if err != nil {
		return math.MaxInt64
	}
	return at
}

// lifeHandoffAnswered says whether words given at stamp came before a handoff completed at completedAt. The same
// second did not, nor did words with no readable time.
func lifeHandoffAnswered(stamp, completedAt string) bool {
	_, ok := lifeStopTime(stamp)
	_, done := lifeStopTime(completedAt)
	return ok && done && stamp[:19] < completedAt[:19]
}

// lifeStage is one step of the handoff as its arm reads it.
type lifeStage int

const (
	lifeStageUnread lifeStage = iota // it could not be read: never a finding, and never done
	lifeStageDone
	lifeStageOwed
)

// lifeHandoffFacts is what the guard is decided on, once a handoff is pending.
type lifeHandoffFacts struct {
	Transcript bool      // it was read
	Shut       bool      // it is there and could not be read
	Teammates  lifeStage // no row still reads as in flight
	Table      lifeStage // the table has a row, or no dispatch is outstanding
	Commit     lifeStage
	Push       lifeStage
	Resume     lifeStage // the reply holds the resume block
	Driver     lifeStage // the driver's signal is there and no older than the snapshot
	Marker     lifeStage // the entry marker is gone
	Refused    bool      // the push hook's own record says it refused this commit
	Waiting    bool      // a wait lease is live
	Pushing    bool      // a push of this session still runs in the background
	Run        lifeStopRun
	Most       int
}

type lifeHandoffAnswer int

const (
	lifeHandoffNone     lifeHandoffAnswer = iota // no handoff is asked for
	lifeHandoffHold                              // a step is owed
	lifeHandoffDone                              // every step was read as done
	lifeHandoffBlocked                           // the push was refused: the rest is the next session's
	lifeHandoffDeferred                          // a wait or a push still runs and will wake the lead
	lifeHandoffRelease                           // held as often as it may be
	lifeHandoffUnjudged                          // no step is owed, and one could not be read
)

// lifeHandoffStep is the guard: its answer, and the steps owed in the order of the procedure. The first is the
// one the lead is told of.
func lifeHandoffStep(f lifeHandoffFacts) (answer lifeHandoffAnswer, owed []string) {
	blocked := f.Refused && f.Push == lifeStageOwed
	if blocked {
		f.Push, f.Resume, f.Driver, f.Marker = lifeStageDone, lifeStageDone, lifeStageDone, lifeStageDone
		if !f.Transcript && f.Table == lifeStageUnread {
			f.Table = lifeStageDone // a refused push ends the handoff here whether or not the transcript was read
		}
	}
	unjudged := !f.Transcript && !blocked
	resume := "step 4: no delimited resume block"
	if f.Shut {
		resume = "step 4: the transcript is there and cannot be read, so no resume block was seen"
	}
	for _, a := range []struct {
		arm lifeStage
		why string
	}{
		{f.Teammates, "step 1: a teammate's row still reads in-flight"},
		{f.Table, "step 1: the teammates table is empty while a dispatched teammate has no stop record"},
		{f.Commit, "step 2: the commit has not landed"},
		{f.Push, "step 3: the push has not landed"},
		{f.Resume, resume},
		{f.Driver, "step 4: the driver was not signalled"},
		{f.Marker, "step 5: the entry marker was not cleared"},
	} {
		if a.arm == lifeStageOwed {
			owed = append(owed, a.why)
		}
		unjudged = unjudged || a.arm == lifeStageUnread
	}
	swept := f.Teammates != lifeStageOwed && f.Table != lifeStageOwed && f.Commit != lifeStageOwed
	switch {
	case len(owed) == 0 && blocked && !unjudged:
		return lifeHandoffBlocked, nil
	case len(owed) == 0 && unjudged:
		return lifeHandoffUnjudged, nil
	case len(owed) == 0:
		return lifeHandoffDone, nil
	case f.Waiting, f.Pushing && f.Push == lifeStageOwed && swept:
		return lifeHandoffDeferred, owed
	case f.Run.Count > int64(f.Most):
		return lifeHandoffRelease, owed
	}
	return lifeHandoffHold, owed
}

// ends says whether the guard's answer is the stop's: nothing after it is judged.
func (a lifeHandoffAnswer) ends() bool {
	return a == lifeHandoffHold || a == lifeHandoffBlocked || a == lifeHandoffRelease
}

// lifeHandoffAfter is what the answer does to the guard's three records: the completion stamp, the record that
// the guard was armed, and the count of its blocks.
func lifeHandoffAfter(a lifeHandoffAnswer) (stamp, disarm, clear bool) {
	return a == lifeHandoffDone, a == lifeHandoffDone || a == lifeHandoffRelease, a != lifeHandoffHold && a != lifeHandoffDeferred
}

// lifeHandoffArmed says whether an earlier stop of this session armed the guard: the record's first line is the
// session, and the pipeline is still paused.
func lifeHandoffArmed(armed []byte, session string, paused bool) bool {
	first, _, _ := strings.Cut(string(armed), "\n")
	return paused && session != "" && first == session
}

var (
	lifeRuleRe   = regexp.MustCompile(`^[[:space:]]*-{4,}[[:space:]]*$`)
	lifeResumeRe = regexp.MustCompile(`^[[:space:]]*/` + steer.SkillPipeline + `[[:space:]]+resume[[:space:]]*$`)
)

// lifeResumeBlock says whether a reply holds the resume command alone on a line between two rules of hyphens.
func lifeResumeBlock(reply string) bool {
	opened, seen := false, false
	for _, l := range strings.Split(reply, "\n") {
		switch {
		case lifeRuleRe.MatchString(l):
			if seen {
				return true
			}
			opened = true
		case opened && lifeResumeRe.MatchString(l):
			seen = true
		}
	}
	return false
}

// lifePushFar is how long a push that went to the background is believed to run, in seconds: the longest push on
// record, less the ten minutes it ran in the foreground first.
const lifePushFar = 3604 - 600

// lifePushRe is a push at the place of a command, in a text whose quotes were emptied.
var lifePushRe = regexp.MustCompile(`(?:^|[;&|(\n])[ \t]*(?:env[ \t]+)?(?:[A-Za-z_][A-Za-z0-9_]*=[^ \t;&|]*[ \t]+)*git(?:[ \t]+-C[ \t]+[^ \t;&|]+)?[ \t]+push(?:[ \t;&|)]|$)`)

// lifePushNewest is the newest push of the lead's that went to the background and whose end the harness did not
// queue: its task and its age. ID is "" when there is none, or when the newest has no readable time.
func lifePushNewest(recs []lifeRec, now int64) lifeJob {
	type task struct{ use, id, stamp string }
	var (
		pushes = map[string]bool{}
		tasks  []task
		lines  []record.TranscriptLine
	)
	for _, r := range recs {
		if r.Line.Sidechain {
			continue
		}
		lines = append(lines, r.Line)
		id := lifeStr(r.Result["backgroundTaskId"])
		for _, b := range r.Blocks {
			switch {
			case b.Type == "tool_use" && b.Name == "Bash" && b.ID != "":
				bare := lifeDoubleRe.ReplaceAllString(lifeQuotedRe.ReplaceAllString(lifeStr(lifeObj(b.Fields["input"])["command"]), `''`), `""`)
				pushes[b.ID] = pushes[b.ID] || lifePushRe.MatchString(bare)
			case b.Type == "tool_result" && b.ToolUseID != "" && id != "":
				tasks = append(tasks, task{b.ToolUseID, id, r.Stamp})
			}
		}
	}
	ended := map[string]bool{}
	for _, n := range record.LifeNotices(lines, "").Named {
		ended[n.Task] = true
	}
	for i := len(tasks) - 1; i >= 0; i-- {
		t := tasks[i]
		if !pushes[t.use] || ended[t.id] {
			continue
		}
		at, ok := lifeStopTime(t.stamp)
		if !ok || at > now {
			return lifeJob{}
		}
		return lifeJob{ID: t.id, Age: now - at}
	}
	return lifeJob{}
}
