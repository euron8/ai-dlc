package hooks

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/round"
)

// lifeSeries is what the convergence rule says about the review series that is live now.
type lifeSeries struct {
	Exit    int    // 0 another pass is permitted, or there is no series; 1 a stop, or no state; 2 the rule could not run
	State   string // the state word; "" when there is none
	GoOn    bool   // State is one of the words that permit another pass; any other word is a stop
	Pass    string // the pass the stop is about, with its directory: one name stands in more than one sprint
	Past    string // the pass right after Pass, when it ran past the stop at Pass; else ""
	Outcome string // why there is no state, or why the state is not the record's own
	Series  string // the series that was judged; "" when none is live
	Said    string // what the lead is told of the state, or why there is none
	Owes    bool   // the stop waits on a pass that owes its artifact_sha, which the lead puts in
	Again   string // the command that judges the series again, when the state was found with something unread; else ""
	Cut     string // with Again: that a command was cut off or the time ran out; "" when neither was seen
}

// lifeSeriesRead asks the convergence rule. A test puts its own in its place.
var lifeSeriesRead = lifeSeriesLive

// lifeSeriesLive asks through operConverge, the one way to the rule. A rule that panics could not run.
func lifeSeriesLive(w base.World, ask operConvergeAsk) (s lifeSeries) {
	defer func() {
		if v := recover(); v != nil {
			s = lifeSeries{Exit: 2, Outcome: round.ConvOutcomeCouldNotRun, Said: "the convergence rule stopped: " + fmt.Sprint(v)}
		}
	}()
	cut, run := "", w.Run
	w.Run = func(c base.Cmd) base.Out {
		out := run(c)
		if errors.Is(out.Err, base.ErrTimeout) && cut == "" && len(c.Argv) > 0 {
			cut = lifeBase(c.Argv[0]) + " was cut off before it answered"
		}
		return out
	}
	series, res := operConverge(w, ask)
	pass, past := operConvergeAt(res)
	if cut == "" && !ask.Deadline.IsZero() && !w.Now().Before(ask.Deadline) {
		cut = "the time for this check ran out"
	}
	seen := operConvergeOf(series, res)
	s = lifeSeries{Exit: seen.Exit, State: seen.State, GoOn: operConvergeGoes[seen.State], Pass: pass, Past: past,
		Outcome: seen.Outcome, Series: series, Said: seen.Why, Owes: seen.Owes}
	switch what := operConvergeStops[s.State]; {
	case s.State == lifeSeriesUnfilled || s.Owes:
		if s.Said = seen.Fix; s.Said == "" {
			s.Said = "The rule named no fix. Run `" + operAckConfirm(seen.Series) + "` and read the one it prints."
		}
	case s.Past != "":
		s.Said = operConvergePastSaid(seen)
	case what != "":
		s.Said = operAckFill(what, "{PASS}", seen.Pass, "{STATE}", s.State, "{CONFIRM}", operAckConfirm(seen.Series))
	}
	if s.State != "" && operConvergeUnread(res) {
		s.Again, s.Cut = operAckConfirm(seen.Series), cut
	}
	return s
}

// lifeSeriesAsk is what the rule is handed at a stop: the transcript when it was read, and the directory it stands
// in, where the session an operator spoke in may be another one.
func lifeSeriesAsk(w base.World, p Payload, planning string, opened bool) operConvergeAsk {
	ask := operConvergeAsk{Planning: planning}
	if !p.Deadline.IsZero() {
		ask.Deadline = p.Deadline.Add(-lifeStopRoom)
	}
	if p.TranscriptPath == "" {
		return ask
	}
	if opened {
		ask.Transcript = p.TranscriptPath
	}
	dir := "."
	if i := strings.LastIndexByte(p.TranscriptPath, '/'); i >= 0 {
		dir = p.TranscriptPath[:i+1]
	}
	if st, err := w.FS.Stat(dir); err == nil && st.IsDir {
		ask.TranscriptDir = dir
	}
	return ask
}

// lifeWithin gives the commands a reading starts the time that is left until then. What they say on standard
// error is not this program's.
func lifeWithin(w base.World, until time.Time) base.World {
	w.Stderr = &bytes.Buffer{}
	if until.IsZero() {
		return w
	}
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		left := until.Sub(w.Now())
		if left <= 0 {
			return base.Out{Exit: -1, Err: base.ErrTimeout}
		}
		if c.Timeout <= 0 || c.Timeout > left {
			c.Timeout = left
		}
		return run(c)
	}
	return w
}
