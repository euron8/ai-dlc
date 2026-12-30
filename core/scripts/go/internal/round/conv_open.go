package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The resolution kinds a record may name, in the order they are listed to a caller.
var convKinds = []string{"CUT_SCOPE", "REVERT_REPAIR", "CHANGE_APPROACH", "RESTART_CYCLE", "REOPEN_AFTER_MET"}

// convKindsUnread is the kinds verb's answer for a series that could not be read: every kind refused, Exit 0.
func convKindsUnread(w base.World) base.Result {
	var lines []string
	for _, k := range convKinds {
		why := "the series could not be read; run `" + base.Command(ConvergeStateVerb, "--series", "<prefix>") + "` on it and repair what it names"
		fmt.Fprintf(w.Stdout, "KIND %s REFUSED SERIES: %s\n", k, why)
		lines = append(lines, k+"\tREFUSED\tSERIES\t"+why)
	}
	return base.Result{Values: map[string]string{ConvValueKinds: strings.Join(lines, "\n")}}
}

// convTell prints one line on standard error. It goes through base.ShownName whole, as every line this unit prints
// does, so that a file name in it opens no line of its own.
func convTell(w base.World, format string, a ...any) {
	fmt.Fprintln(w.Stderr, base.ShownName(fmt.Sprintf(format, a...)))
}

// convCouldNotRun is the answer when the rule could not run: Exit 2 with the reason on standard error; the
// kinds verb refuses every kind instead.
func convCouldNotRun(w base.World, mode convMode, format string, a ...any) base.Result {
	convTell(w, format, a...)
	if mode == convModeKinds {
		return convKindsUnread(w)
	}
	return convNoRun()
}

// convNoRun is Exit 2, whichever verb asked.
func convNoRun() base.Result {
	return base.Result{Exit: 2, Values: map[string]string{ConvValueOutcome: ConvOutcomeCouldNotRun}}
}

// convUnadjudicable is the answer for a series nothing can be said about: the gate's verdict fails on the
// findings; the state verb answers Exit 1 with the outcome and no state; the kinds verb refuses every kind.
func (r *convRun) convUnadjudicable() base.Result {
	if r.mode == convModeKinds {
		res := convKindsUnread(r.w)
		res.Findings = r.findings
		return res
	}
	r.set(ConvValueOutcome, ConvOutcomeUnadjudicable)
	if r.full() {
		r.say("FAIL: %d convergence violation(s).", len(r.findings))
	}
	return r.result(1)
}

// convReleaseCeiling reads the number of releasing records a series may carry. ok is false when the
// environment names something that is no number.
func convReleaseCeiling(w base.World) (n string, ok bool) {
	v := w.Env(ConvReleaseCeilingEnv)
	if v == "" {
		return convItoa(ConvReleaseCeilingDefault), true
	}
	for i := 0; i < len(v); i++ {
		if !base.IsDigitC(v[i]) {
			return "", false
		}
	}
	return v, true
}

// convOpen reads the arguments, finds and orders the series and reads its passes. It answers a run ready to
// be judged, or the verb's final answer when there is nothing to judge: an argument fault, no series, a
// series that cannot be ordered, a pass that cannot be read. A ceiling that is no number and a series directory
// that cannot be listed are Exit 2 from every verb. A path whose two readings name two directories is refused.
func convOpen(w base.World, verb string, mode convMode, args []string) (*convRun, *base.Result) {
	r, res, _ := convOpenRead(w, verb, mode, args, convReadOne)
	return r, res
}

// convOpenRead opens a run under one reading of a directory named through `..` after a link; two reports that
// the run was refused because the readings name two directories.
func convOpenRead(w base.World, verb string, mode convMode, args []string, reading convReading) (run *convRun, out *base.Result, two bool) {
	done := func(res base.Result) (*convRun, *base.Result, bool) { return nil, &res, false }
	a, fault := convArgsParse(args)
	if fault != "" {
		convTell(w, "%s: %s", verb, fault)
		return done(base.Usage(w, verb))
	}
	if _, ok := convReleaseCeiling(w); !ok && !convBlind(w) {
		convTell(w, "%s: %s is %q, which is no number; unset it or give a count of releasing records", verb, ConvReleaseCeilingEnv, w.Env(ConvReleaseCeilingEnv))
		return done(convNoRun())
	}
	r := &convRun{w: w, mode: mode, args: a, reading: reading}
	if convBlind(w) {
		r.unjudge("READ", convWhyUnreadable, "what the rule could not read, as said above, is taken as not there")
	}
	files := append([]string(nil), a.Files...)
	if a.Series != "" {
		found, err := convSeriesFiles(w, a.Series)
		if err != nil {
			convTell(w, "%s: %v", verb, err)
			return done(convNoRun())
		}
		files = append(files, found...)
	}
	for _, f := range files {
		if err := convParentStep(w, f); err != nil && reading == convReadOne {
			res := convCouldNotRun(w, mode, "%s: %v", verb, err)
			return nil, &res, true
		}
	}
	if len(files) == 0 {
		switch mode {
		case convModeState:
			return done(base.Result{Status: "SKIP", Reason: "empty", Values: map[string]string{ConvValueOutcome: ConvOutcomeNoSeries}})
		case convModeKinds:
			return done(convKindsUnread(w))
		}
		what, fix := "", "pass --series <path-prefix> or list the pass files"
		if a.Series != "" {
			what = " (--series " + a.Series + " matched nothing)"
			fix = "pass the path prefix the pass files share, ending before the pass number, or list the pass files themselves"
		}
		r.fail("ORDER", a.Series, "no adversarial pass artifact was found"+what+", and a cycle that wrote no artifact did not run. Fix: "+fix+".")
		r.set(ConvValueOutcome, ConvOutcomeNoSeries)
		return done(r.result(1))
	}
	r.ord = convOrder(files)
	if r.full() {
		r.say("adversarial convergence -- %d pass artifact(s)", len(r.ord.Files))
		r.say("")
	}
	for _, f := range r.ord.Unorderable {
		r.unadjudicable = true
		r.fail("ORDER", f, "the file name carries no pass number (`pass<N>` or `p<N>`), so the file cannot be placed in the series. Fix: give the pass file its number.")
	}
	for i, k := range r.ord.Keys {
		if convNumHuge(k) {
			r.fail("ORDER", r.ord.Files[i], "the pass number is larger than any this check can count by, so the pass cannot be set against its shards. Fix: give the pass file the number after the pass before it.")
		}
	}
	if len(r.ord.Dupes) > 0 {
		r.unadjudicable = true
		r.fail("ORDER", "", "two or more artifacts claim the same pass number ("+strings.Join(r.ord.Dupes, " ")+"); any order between them is a guess. Fix: give each pass a distinct number.")
	}
	if len(r.ord.Files) == 0 {
		return done(r.convUnadjudicable())
	}
	if err := r.readPasses(); err != nil {
		return done(convCouldNotRun(w, mode, "%s: a pass cannot be read: %v", verb, err))
	}
	return r, nil, false
}
