package hooks

import (
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

// The Stop check's ladder: the facts, the one decision over them, and the count of blocks in a row.

const (
	// lifeStopMost is how many blocks in a row the default block gives before it lets the stop through.
	lifeStopMost = 3
	// lifeStopWindow: two blocks closer together than this are one run when no tool call can be read.
	lifeStopWindow = 30
	// lifeStopCapEnv is the harness's own cap on blocks in a row, and lifeStopCap its value when unset.
	lifeStopCapEnv = "CLAUDE_CODE_STOP_HOOK_BLOCK_CAP"
	lifeStopCap    = 8
	// lifeStopRoom is the time a first append to the flow log may take, and a little more.
	lifeStopRoom = 12 * time.Second
	// lifeStopFar is the longest a wait lease or a background job is believed.
	lifeStopFar = 3600
	// lifeStopEvent is the flow log's kind of row for a series stop.
	lifeStopEvent = "ADVERSARIAL_STOP"
)

// lifeStopKind is whose session is stopping.
type lifeStopKind int

const (
	lifeKindUnknown lifeStopKind = iota // the transcript could not be read
	lifeKindLead
	lifeKindUpdater
	lifeKindPlain
)

// lifeStopKindOf composes the kind from what the transcript says. A lead whose transcript opens after a
// compaction has no marker, only the harness's list of the skills it was started with.
func lifeStopKindOf(f steer.SessionFacts) lifeStopKind {
	switch {
	case f.Marker == steer.MarkerUpdater:
		return lifeKindUpdater
	case f.Marker == steer.MarkerPipeline || f.AttachPipeline:
		return lifeKindLead
	}
	return lifeKindPlain
}

// other: the session is known to be no pipeline lead's.
func (k lifeStopKind) other() bool { return k == lifeKindUpdater || k == lifeKindPlain }

func (k lifeStopKind) String() string {
	return [...]string{"unknown", steer.SkillPipeline, steer.SkillUpdater, "none"}[k]
}

// lifeStopFacts is everything the ladder is decided on.
type lifeStopFacts struct {
	HeldOnce bool // the payload says a stop hook already blocked this stop
	Kind     lifeStopKind

	Handoff lifeHandoffAnswer // what the handoff guard says; its first value when no handoff is asked for
	Raised  bool              // the pause is the lead's own and says nothing to the operator

	Series       lifeSeries
	SeriesRaised bool // this stop of the series was given to the lead before

	Due         []string // the timed decisions whose time has passed
	SeriesPause bool     // the pause flag is the series stop's own, and no operator paused after it

	Paused   bool
	Snapshot bool
	Unread   string // why the flag or the snapshot could not be read; "" when both could. Snapshot is false when it was the one

	Beat    bool // a wait lease is live
	Job     lifeJob
	JobLive bool

	Run  lifeStopRun // the run of blocks this one would continue
	Most int
}

// lifeStopArm is the rung that decided.
type lifeStopArm int

const (
	lifeArmDefault lifeStopArm = iota // hold: the pipeline is active and nothing excuses the stop
	lifeArmHandoff                    // hold: a step of the handoff is owed
	lifeArmRaised                     // hold: the lead paused itself and did not say what it needs
	lifeArmSeries                     // hold: the review series stopped
	lifeArmDue                        // hold: a timed decision is due
	lifeArmUnread                     // hold once: the pause flag or the snapshot could not be read
	lifeArmUnreadPassed
	lifeArmHandoffBlocked  // let go: the push was refused, and the rest of the handoff is the next session's
	lifeArmHandoffReleased // let go: the guard held as often as it may
	lifeArmPaused
	lifeArmNoPipeline
	lifeArmOther
	lifeArmBeat
	lifeArmJob
	lifeArmUnkept // let go on a forced turn: the mark or the count that ends the holding cannot be written
	lifeArmStalled
)

// holds says whether the rung refuses the stop.
func (a lifeStopArm) holds() bool { return a <= lifeArmUnread }

// lifeStopStep is the ladder: the first rung that answers decides. HeldOnce is read by the due decision and
// by the rung for a state that could not be read, never by the series stop or the default block. A forced turn with
// the flag alone unread goes on to the rungs below, whose count ends the holding.
func lifeStopStep(f lifeStopFacts) lifeStopArm {
	switch {
	case f.Handoff == lifeHandoffHold:
		return lifeArmHandoff
	case f.Handoff == lifeHandoffBlocked:
		return lifeArmHandoffBlocked
	case f.Handoff == lifeHandoffRelease:
		return lifeArmHandoffReleased
	case lifeSeriesStops(f.Series) && !f.SeriesRaised:
		return lifeArmSeries
	case len(f.Due) > 0 && !f.HeldOnce && f.Kind == lifeKindLead && f.Unread == "" && (!f.Paused || f.SeriesPause):
		return lifeArmDue
	case f.Raised: // said only of a pause that stands
		return lifeArmRaised
	case f.Paused:
		return lifeArmPaused
	case f.Kind.other() && f.Snapshot:
		return lifeArmOther
	case f.Unread != "" && !f.Kind.other() && !f.HeldOnce:
		return lifeArmUnread
	case f.Unread != "" && !f.Kind.other() && !f.Snapshot:
		return lifeArmUnreadPassed
	case !f.Snapshot:
		return lifeArmNoPipeline
	case f.Beat:
		return lifeArmBeat
	case f.JobLive:
		return lifeArmJob
	case f.Run.Count > int64(f.Most):
		return lifeArmStalled
	}
	return lifeArmDefault
}

// lifeStopMostOf is the longest run of blocks, under the harness's cap so that this check lets go first. A cap
// of 0 or below is no cap; text that is no number of up to nine digits is the harness's default.
func lifeStopMostOf(raw string) int {
	n := lifeStopCap
	digits := strings.TrimPrefix(raw, "-")
	if v, err := strconv.Atoi(raw); err == nil && raw[0] != '+' && len(digits) <= 9 {
		n = v
	}
	if n > 0 && n < lifeStopMost {
		return n
	}
	return lifeStopMost
}

// lifeStopCount is the counter file: when the last block was, how many are in the run, the tool mark and the
// session it was written for.
type lifeStopCount struct {
	Last, Count   int64
	Mark, Session string
}

// lifeStopCountParse reads the four lines; a file with fewer has the rest empty, and a line that is no number
// reads as 0.
func lifeStopCountParse(data []byte) lifeStopCount {
	l := append(strings.Split(string(data), "\n"), "", "", "", "")
	num := func(s string) int64 {
		if s == "" || strings.Trim(s, "0123456789") != "" {
			return 0
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0
		}
		return n
	}
	return lifeStopCount{Last: num(l[0]), Count: num(l[1]), Mark: l[2], Session: l[3]}
}

func lifeStopCountRender(c lifeStopCount) []byte {
	return []byte(strconv.FormatInt(c.Last, 10) + "\n" + strconv.FormatInt(c.Count, 10) + "\n" +
		lifeStopField(c.Mark) + "\n" + lifeStopField(c.Session) + "\n")
}

// lifeStopRun is the counter after this block, and why it stands where it does.
type lifeStopRun struct {
	lifeStopCount
	First  bool   // no block was recorded before
	Gap    int64  // seconds since the last block
	Tool   string // yes, no or unknown: a tool call since the last block
	Signal string // what continued the run: tool, session, time; or reset
}

// lifeStopRunNext continues the run on no new tool call, or on a short gap; only both a tool call and a longer
// gap start a new one. With no tool mark on either side the session decides, and with no session the gap alone.
func lifeStopRunNext(prev lifeStopCount, now int64, mark, session string) lifeStopRun {
	mark, session = lifeStopField(mark), lifeStopField(session)
	r := lifeStopRun{First: prev.Last == 0, Gap: now - prev.Last, Tool: "unknown"}
	r.lifeStopCount = lifeStopCount{Last: now, Count: prev.Count + 1, Mark: mark, Session: session}
	if mark != "" && prev.Mark != "" {
		r.Tool = "yes"
		if mark == prev.Mark {
			r.Tool = "no"
		}
	}
	switch {
	case r.Tool == "no":
		r.Signal = "tool"
	case r.Tool == "unknown" && prev.Session != "" && session != "":
		r.Signal = "session"
		if prev.Session != session {
			r.Count, r.Signal = 1, "reset"
		}
	case r.Gap < lifeStopWindow:
		r.Signal = "time"
	default:
		r.Count, r.Signal = 1, "reset"
	}
	return r
}

// why is the released run in words.
func (r lifeStopRun) why(most int) string {
	n := strconv.FormatInt(r.Count, 10)
	switch r.Signal {
	case "tool":
		return "no tool call across " + n + " consecutive blocks (the last with none since the previous block, at any spacing); stall confirmed"
	case "session":
		return n + " consecutive blocks in one session with the transcript unreadable (at any spacing); stall confirmed"
	}
	return strconv.Itoa(most) + " consecutive rapid-fire blocks (within " + strconv.Itoa(lifeStopWindow) + "s of each other); stall confirmed"
}

// lifeStopLease says whether a wait lease is live: it runs out in the future, and no further off than a wait
// can be.
func lifeStopLease(l record.Lease, now time.Time) bool {
	return l.Live(now) && l.Until-now.Unix() <= lifeStopFar
}

// lifeDueText names due decisions, each file after those that stand in it.
func lifeDueText(due []record.DecEntry, show func(path string) string) string {
	var b strings.Builder
	for i, e := range due {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(e.OpenID)
		if i == len(due)-1 || due[i+1].File != e.File {
			b.WriteString(" (" + show(e.File) + ")")
		}
	}
	return b.String()
}

// lifeStopDue is the timed decisions that are due, each id once. An id is judged in the first file that
// has an entry for it, so that an archived copy never speaks for an entry that is still in the live file.
func lifeStopDue(entries []record.DecEntry, now time.Time) []record.DecEntry {
	home, told := map[string]string{}, map[string]bool{}
	var due []record.DecEntry
	for _, e := range entries {
		for _, id := range []string{e.ID, e.OpenID} {
			if _, ok := home[id]; !ok && id != "" {
				home[id] = e.File
			}
		}
		if id := e.OpenID; id != "" && home[id] == e.File && !told[id] && record.DecEntryDue(e, now) {
			told[id] = true
			due = append(due, e)
		}
	}
	return due
}

// lifeSeriesUnfilled is the stop that is the lead's to lift: a resolution record is not filled in, or a pass cannot be
// judged as it is written. No pause is raised for it.
const lifeSeriesUnfilled = round.ConvStateUnfilled

// lifeSeriesStops says whether the state stops the series: every word does but those that permit another pass,
// whatever the exit is.
func lifeSeriesStops(s lifeSeries) bool { return s.State != "" && !s.GoOn }

// lifeSeriesKnown says whether the state is a stop that is adjudicated and that this check can describe.
func lifeSeriesKnown(state string) bool { return operConvergeStops[state] != "" }

// lifePauseIsStop says whether the flow log's newest series stop is newer than the operator's newest pause. Two in
// one second, or a pause with no time, leave the stop standing: the lead is then held once and no more.
func lifePauseIsStop(log []byte) bool {
	stop, stopped := record.OperLogNewest(log, lifeStopEvent)
	pause, paused := record.OperLogNewest(log, record.OperKindPause)
	return stopped && !(paused && pause.TimeOK && stop.TimeOK && pause.Time.After(stop.Time))
}

// lifeSeriesMark is what is kept about the last stop of a series that was given to the lead.
func lifeSeriesMark(s lifeSeries) string {
	mark := lifeStopField(s.State) + "\t" + lifeStopField(s.Pass)
	if s.Owes { // with the sha put in the same stop can stand for what comes next, and is given to the lead again
		mark += "\t" + round.ConvValueOwes
	}
	return mark
}

// lifeSeriesClears says whether the mark goes: only when a state was obtained and it names no stop.
func lifeSeriesClears(s lifeSeries) bool { return s.State != "" && s.GoOn && s.Exit != 2 }

// lifeSeriesUnjudged says whether there is no state and a word on why: the rule could not run, the sprint did not
// resolve, or there is no pass to judge.
func lifeSeriesUnjudged(s lifeSeries) bool {
	return !lifeSeriesStops(s) && (s.Exit == 2 || s.State == "" && (s.Exit != 0 || s.Outcome != ""))
}

// lifeStopField is a value as it stands on one line of a file that others search as text: no line end, no NUL,
// and nothing that is not UTF-8.
func lifeStopField(s string) string {
	return strings.ToValidUTF8(strings.ReplaceAll(lifeOneLine(s), "\x00", " "), "?")
}

// lifeStopTime reads a record's own time, to the second. Only a UTC time with seconds and a closing Z is one.
func lifeStopTime(s string) (int64, bool) {
	if len(s) < 20 || s[10] != 'T' || !strings.HasSuffix(s, "Z") {
		return 0, false
	}
	ms, ok := steer.ParseTime(s, time.UTC)
	if !ok || ms < 0 {
		return 0, false
	}
	return ms / 1000, true
}

// lifeStopBlank says whether a text holds nothing but white space.
func lifeStopBlank(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return !base.IsSpaceEither(r) }) < 0
}
