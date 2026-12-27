package hooks

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// operConvergeAsk is what the convergence rule is handed for one dispatch.
type operConvergeAsk struct {
	Planning      string    // the directory that holds the sprints' directories
	Transcript    string    // the session's transcript; "" when it cannot be read
	TranscriptDir string    // the directory it stands in; "" when that is no directory
	Deadline      time.Time // the latest time for an answer; zero for none
}

// operConvergeFunc picks the live adversarial series of the declared sprint and judges it. series is its name, ""
// when none is live. The Result is that of round.ConvHookState, except that a sprint with no live series is answered
// here:
//   - Exit 0 with outcome round.ConvOutcomeNoSeries is a sprint with nothing to judge: no pass yet, or no directory
//     before its first artifact;
//   - Exit 1 with the picker's own scope word as the outcome is a sprint that did not resolve, or whose directory is
//     missing while others stand;
//   - Exit 2 is a rule that could not run; the first finding says why, as it does beside a stop found with something
//     unread.
type operConvergeFunc func(w base.World, ask operConvergeAsk) (series string, res base.Result)

// operConverge is the one way to the convergence rule. A test puts its own in its place.
var operConverge operConvergeFunc = operConvergeLive

// operConvergeReserve is what this check keeps of its time for its own answer after the rule's.
const operConvergeReserve = 2 * time.Second

// operConvergeLive asks package round. The rule prints for a person at a terminal, and this program's output is one
// answer to the harness, so nothing it prints goes out; operConvergeWhy takes from its standard error the reason it
// could not run, or found a stop with something unread. The rule takes no deadline: the commands it starts get the time that is left, and an
// answer that is no stop is not relied on when one of them was cut off.
func operConvergeLive(w base.World, ask operConvergeAsk) (string, base.Result) {
	var said bytes.Buffer
	w.Stdout, w.Stderr = io.Discard, &said
	late := false
	if run := w.Run; !ask.Deadline.IsZero() {
		if !w.Now().Before(ask.Deadline) {
			return "", operConvergeCouldNot("no time was left to ask it")
		}
		w.Run = func(c base.Cmd) base.Out {
			left := ask.Deadline.Sub(w.Now())
			if left <= 0 {
				late = true
				return base.Out{Exit: -1, Err: base.ErrTimeout}
			}
			if c.Timeout <= 0 || c.Timeout > left {
				c.Timeout = left
			}
			out := run(c)
			late = late || errors.Is(out.Err, base.ErrTimeout)
			return out
		}
	}
	live := round.ConvLiveSeries(w, ask.Planning)
	if live.Scope != round.ConvLiveScopeSeries {
		return "", operConvergeNoSeries(live)
	}
	args := []string{"--series", live.Series}
	if ask.Transcript != "" {
		args = append(args, "--transcript", ask.Transcript)
	}
	if ask.TranscriptDir != "" {
		args = append(args, "--transcript-dir", ask.TranscriptDir)
	}
	res := round.ConvHookState(w, args)
	if late {
		res = operConvergeCut(res)
	}
	if unread := operConvergeUnread(res); unread || res.Exit > 1 && len(res.Findings) == 0 {
		line := operConvergeWhy(said.String())
		if unread && late {
			line = operConvergeCutText + "; " + line
		}
		res.Findings = []base.Finding{{Text: line}}
	}
	return live.Series, res
}

// operConvergeRun asks the rule. A rule that panics could not run.
func operConvergeRun(w base.World, p Payload, seen operSessionSeen) (got operConvergeSeen) {
	defer func() {
		if v := recover(); v != nil {
			got = operConvergeSeen{Exit: 2, Why: "the convergence rule stopped: " + fmt.Sprint(v)}
		}
	}()
	ask := operConvergeAsk{Planning: operConvergePlanning(w)}
	if !p.Deadline.IsZero() {
		ask.Deadline = p.Deadline.Add(-operConvergeReserve)
	}
	if p.TranscriptPath != "" {
		if seen.Read {
			ask.Transcript = p.TranscriptPath
		}
		dir := "."
		if i := strings.LastIndexByte(p.TranscriptPath, '/'); i >= 0 {
			dir = p.TranscriptPath[:i+1]
		}
		if st, err := w.FS.Stat(dir); err == nil && st.IsDir {
			ask.TranscriptDir = dir
		}
	}
	return operConvergeOf(operConverge(w, ask))
}

func operConvergePlanning(w base.World) string { return record.OutputPath(w, "planning-artifacts") }
